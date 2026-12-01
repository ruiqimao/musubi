package core

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	musubiv1 "github.com/ruiqimao/musubi/minimal-server/gen/musubi/v1"
	"github.com/ruiqimao/musubi/minimal-server/internal/db"
	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	defaultHistoryPageSize = 50
	maxHistoryPageSize     = 200
)

func (s *Service) ListHistory(ctx context.Context, pageSize uint32, pageToken string) (*musubiv1.ListHistoryResponse, error) {
	size := int64(pageSize)
	if size <= 0 {
		size = defaultHistoryPageSize
	}
	size = min(size, maxHistoryPageSize)

	params := dbgen.ListHistoryParams{BeforeReadAt: math.MaxInt64, Limit: size + 1}
	if pageToken != "" {
		at, id, ok := strings.Cut(pageToken, ":")
		n, err := strconv.ParseInt(at, 10, 64)
		if !ok || err != nil {
			return nil, ErrInvalidArgument
		}
		params.BeforeReadAt, params.BeforeChapterID = n, id
	}

	rows, err := s.db.Queries().ListHistory(ctx, params)
	if err != nil {
		return nil, err
	}
	res := &musubiv1.ListHistoryResponse{}
	for i, r := range rows {
		if int64(i) == size {
			last := rows[i-1]
			res.NextPageToken = proto.String(strconv.FormatInt(last.ReadAt, 10) + ":" + last.ChapterID)
			break
		}
		var c musubiv1.Chapter
		var ser musubiv1.Series
		if err := errors.Join(proto.Unmarshal(r.ChapterData, &c), proto.Unmarshal(r.SeriesData, &ser)); err != nil {
			return nil, err
		}
		res.Entries = append(res.Entries, &musubiv1.HistoryEntry{
			ChapterId:    proto.String(r.ChapterID),
			SeriesId:     proto.String(ser.GetId()),
			ChapterTitle: proto.String(c.GetTitle()),
			SeriesTitle:  proto.String(ser.GetTitle()),
			Cover:        ser.GetCover(),
			ReadAt:       timestamppb.New(time.Unix(r.ReadAt, 0)),
		})
	}
	return res, nil
}

func (s *Service) DeleteHistoryEntries(ctx context.Context, chapterIDs []string) error {
	return s.db.Tx(ctx, func(tx *db.Tx) error {
		for _, id := range chapterIDs {
			if err := tx.DeleteHistoryEntry(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) ClearHistory(ctx context.Context) error {
	return s.db.Queries().ClearHistory(ctx)
}
