package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// ---- v2 cross-client endpoints (reference implementation) ----

const (
	defaultLimit = 20
	maxLimit     = 100
)

// Cursor is opaque to clients: base64url of the last returned seq.
func encodeCursor(seq int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(seq, 10)))
}

func decodeCursor(c string) (int64, error) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(string(b), 10, 64)
}

// GET /api/v2/orders?cursor=&limit=&client=mobile|desktop|legacy
//
//	&user_id=&status=
//
// Stable insertion-order cursor pagination. Response:
// {"items":[...],"next_cursor":"...","has_more":true|false}
// next_cursor is "" when has_more is false. items is [] (never null)
// for an empty page.
func (s *Server) v2List(w http.ResponseWriter, r *http.Request) {
	client, err := clientKind(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "unknown_client", err.Error())
		return
	}
	q := r.URL.Query()

	limit := defaultLimit
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid_limit", "limit must be a positive integer")
			return
		}
		limit = n
		if limit > maxLimit {
			limit = maxLimit
		}
	}

	var afterSeq int64
	if raw := q.Get("cursor"); raw != "" {
		seq, err := decodeCursor(raw)
		if err != nil || seq < 0 {
			writeError(w, http.StatusBadRequest, "invalid_cursor", "cursor is not valid")
			return
		}
		afterSeq = seq
	}

	userFilter := q.Get("user_id")
	statusFilter := q.Get("status")

	matched := make([]*Order, 0)
	for _, o := range s.store.Snapshot() {
		if o.Seq <= afterSeq {
			continue
		}
		if userFilter != "" && o.UserID != userFilter {
			continue
		}
		if statusFilter != "" && o.Status != statusFilter {
			continue
		}
		matched = append(matched, o)
	}

	hasMore := len(matched) > limit
	page := matched
	if hasMore {
		page = matched[:limit]
	}
	items := make([]map[string]any, 0, len(page))
	for _, o := range page {
		items = append(items, shapeOrder(o, client))
	}
	nextCursor := ""
	if hasMore && len(page) > 0 {
		nextCursor = encodeCursor(page[len(page)-1].Seq)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nextCursor,
		"has_more":    hasMore,
	})
}

// POST /api/v2/orders   (header: Idempotency-Key, required)
//
// Same key + same normalized body replays the original order
// (200 + Idempotency-Replayed: true). Same key + different body is
// 409. Keys are scoped per user_id. A request that fails validation
// does not consume the key, so clients may fix the body and retry.
func (s *Server) v2Create(w http.ResponseWriter, r *http.Request) {
	client, err := clientKind(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "unknown_client", err.Error())
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		writeError(w, http.StatusBadRequest, "idempotency_key_required", "Idempotency-Key header is required")
		return
	}
	if len(key) > 128 {
		writeError(w, http.StatusBadRequest, "idempotency_key_too_long", "Idempotency-Key must be at most 128 characters")
		return
	}
	// Validate before touching the idempotency index: a bad request
	// must not burn the key.
	in, ok := decodeCreate(w, r)
	if !ok {
		return
	}
	fpBytes, _ := json.Marshal(in)
	fingerprint := string(fpBytes)

	order, replayed, conflict := s.store.CreateIdempotent(in, key, fingerprint)
	if conflict {
		writeError(w, http.StatusConflict, "idempotency_conflict",
			"Idempotency-Key was already used with a different request body")
		return
	}
	if replayed {
		w.Header().Set("Idempotency-Replayed", "true")
		writeJSON(w, http.StatusOK, shapeOrder(order, client))
		return
	}
	writeJSON(w, http.StatusCreated, shapeOrder(order, client))
}
