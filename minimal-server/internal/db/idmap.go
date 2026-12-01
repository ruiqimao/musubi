package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"

	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
)

// Kinds of upstream objects in id_map.
const (
	KindCatalog = "catalog"
	KindListing = "listing"
	KindSeries  = "series"
	KindChapter = "chapter"
	KindImage   = "image"
)

// LocalID returns the local ID for an upstream object, creating one the first
// time the object is seen.
func (tx *Tx) LocalID(ctx context.Context, sourceID, kind, upstreamID string) (string, error) {
	id, err := tx.LookupLocalID(ctx, dbgen.LookupLocalIDParams{SourceID: sourceID, Kind: kind, UpstreamID: upstreamID})
	if errors.Is(err, sql.ErrNoRows) {
		id = rand.Text()
		err = tx.InsertIDMap(ctx, dbgen.InsertIDMapParams{SourceID: sourceID, Kind: kind, UpstreamID: upstreamID, LocalID: id})
	}
	return id, err
}
