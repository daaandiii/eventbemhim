package service

import (
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// keysetCursor adalah cursor opaque (created_at, id) untuk daftar terurut
// terbaru dulu. created_at disimpan dalam mikrodetik (presisi timestamptz).
type keysetCursor struct {
	At time.Time
	ID string
}

func encodeCursor(at time.Time, id string) string {
	raw := strconv.FormatInt(at.UnixMicro(), 10) + "|" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(s string) (*keysetCursor, bool) {
	if s == "" {
		return nil, true
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	ts, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return nil, false
	}
	us, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return nil, false
	}
	id, ok = NormalizeUUID(id)
	if !ok {
		return nil, false
	}
	return &keysetCursor{At: time.UnixMicro(us).UTC(), ID: id}, true
}

// Pagination mengikuti skema Pagination di kontrak.
type Pagination struct {
	NextCursor *string `json:"next_cursor"`
	Limit      int     `json:"limit"`
	Total      *int    `json:"total"`
}
