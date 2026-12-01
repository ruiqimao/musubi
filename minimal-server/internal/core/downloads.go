package core

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"google.golang.org/protobuf/proto"
)

const downloadsPrefix = "/downloads/"

func (s *Service) CreateChapterDownloads(ctx context.Context, chapterIDs []string) ([]*musubiv1.ChapterDownload, error) {
	for _, id := range chapterIDs {
		if _, _, err := s.resolveChapter(ctx, id); err != nil {
			return nil, err
		}
	}
	expires := time.Now().Add(s.cfg.DownloadTTL).Unix()
	downloads := make([]*musubiv1.ChapterDownload, 0, len(chapterIDs))
	err := s.db.Tx(ctx, func(tx *db.Tx) error {
		for _, id := range chapterIDs {
			token := rand.Text()
			if err := tx.CreateDownloadToken(ctx, dbgen.CreateDownloadTokenParams{
				TokenHash: hashToken(token),
				ChapterID: id,
				ExpiresAt: expires,
			}); err != nil {
				return err
			}
			downloads = append(downloads, &musubiv1.ChapterDownload{
				ChapterId:    proto.String(id),
				DownloadPath: proto.String(downloadsPrefix + token),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return downloads, nil
}

// OpenDownload validates a /downloads/<token> path, builds the chapter ZIP if
// needed, and returns an open file handle with its modification time.
func (s *Service) OpenDownload(ctx context.Context, path string) (*os.File, time.Time, error) {
	token, ok := strings.CutPrefix(path, downloadsPrefix)
	if !ok || token == "" {
		return nil, time.Time{}, ErrNotFound
	}
	row, err := s.db.Queries().GetDownloadToken(ctx, dbgen.GetDownloadTokenParams{
		TokenHash: hashToken(token),
		ExpiresAt: time.Now().Unix(),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, time.Time{}, ErrNotFound
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	if _, _, err := s.resolveChapter(ctx, row.ChapterID); err != nil {
		return nil, time.Time{}, err
	}
	archivePath, err := s.chapterArchive(ctx, row.ChapterID)
	if err != nil {
		return nil, time.Time{}, err
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return nil, time.Time{}, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, time.Time{}, err
	}
	return f, info.ModTime(), nil
}

func (s *Service) chapterArchive(ctx context.Context, chapterID string) (string, error) {
	path := filepath.Join(s.cfg.DownloadsDir, chapterID+".zip")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	ch := s.downloadBuilds.DoChan(chapterID, func() (any, error) {
		if _, err := os.Stat(path); err == nil {
			return nil, nil
		}
		buildCtx, cancel := context.WithTimeout(context.Background(), s.cfg.DownloadBuildTimeout)
		defer cancel()
		return nil, s.writeArchive(buildCtx, chapterID, path)
	})
	select {
	case res := <-ch:
		return path, res.Err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (s *Service) writeArchive(ctx context.Context, chapterID, path string) error {
	src, upstream, local, err := s.fetchChapterPages(ctx, chapterID)
	if err != nil {
		return err
	}
	manifest, err := proto.Marshal(&musubiv1.ListPagesResponse{Pages: local})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.cfg.DownloadsDir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.cfg.DownloadsDir, "chapter-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()

	zw := zip.NewWriter(f)
	now := time.Now()
	if err := storeZipEntry(zw, "pages.pb", now, func(w io.Writer) error {
		_, err := w.Write(manifest)
		return err
	}); err != nil {
		return err
	}
	for i, p := range upstream {
		img, err := src.FetchImage(ctx, p.GetImage().GetPath())
		if err != nil {
			return mapSourceError(err)
		}
		err = storeZipEntry(zw, "pages/"+strconv.Itoa(i), now, func(w io.Writer) error {
			_, err := io.Copy(w, img.Body)
			return err
		})
		img.Body.Close()
		if err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func storeZipEntry(zw *zip.Writer, name string, modified time.Time, write func(io.Writer) error) error {
	w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: modified})
	if err != nil {
		return err
	}
	return write(w)
}

// RunDownloadCleanup deletes expired download tokens, stale temp files, and
// archives that no active token refers to or that are older than DownloadTTL.
func (s *Service) RunDownloadCleanup(ctx context.Context) {
	ticker := time.NewTicker(s.cfg.DownloadTTL)
	defer ticker.Stop()
	for {
		if err := s.cleanupDownloads(ctx); err != nil && ctx.Err() == nil {
			slog.Error("Failed to clean up downloads", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) cleanupDownloads(ctx context.Context) error {
	q := s.db.Queries()
	now := time.Now()
	if err := q.DeleteExpiredDownloadTokens(ctx, now.Unix()); err != nil {
		return err
	}
	ids, err := q.ListDownloadChapterIDs(ctx)
	if err != nil {
		return err
	}
	live := make(map[string]bool, len(ids))
	for _, id := range ids {
		live[id+".zip"] = true
	}
	entries, err := os.ReadDir(s.cfg.DownloadsDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		age := now.Sub(info.ModTime())
		stale := strings.HasSuffix(e.Name(), ".tmp") && age > s.cfg.DownloadBuildTimeout
		expired := strings.HasSuffix(e.Name(), ".zip") && (!live[e.Name()] || age > s.cfg.DownloadTTL)
		if stale || expired {
			if err := os.Remove(filepath.Join(s.cfg.DownloadsDir, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				slog.Warn("Failed to remove download file", "error", err)
			}
		}
	}
	return nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
