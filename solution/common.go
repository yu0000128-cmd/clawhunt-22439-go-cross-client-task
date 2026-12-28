package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError emits the service-wide error envelope:
// {"error":{"code":"...","message":"..."}}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{"code": code, "message": message},
	})
}

// rawCreate accepts both current field names and legacy client aliases:
//
//	current: user_id, item, quantity, total_cents, note
//	legacy:  userId,  sku,  qty,      amount_cents
type rawCreate struct {
	UserID      *string `json:"user_id"`
	UserIDAlt   *string `json:"userId"`
	Item        *string `json:"item"`
	SKU         *string `json:"sku"`
	Quantity    *int    `json:"quantity"`
	Qty         *int    `json:"qty"`
	TotalCents  *int64  `json:"total_cents"`
	AmountCents *int64  `json:"amount_cents"`
	Note        *string `json:"note"`
}

func pickStr(a, b *string) string {
	if a != nil {
		return *a
	}
	if b != nil {
		return *b
	}
	return ""
}

func (r rawCreate) normalize() CreateInput {
	in := CreateInput{
		UserID: pickStr(r.UserID, r.UserIDAlt),
		Item:   pickStr(r.Item, r.SKU),
	}
	if r.Quantity != nil {
		in.Quantity = *r.Quantity
	} else if r.Qty != nil {
		in.Quantity = *r.Qty
	}
	if r.TotalCents != nil {
		in.TotalCents = *r.TotalCents
	} else if r.AmountCents != nil {
		in.TotalCents = *r.AmountCents
	}
	if r.Note != nil {
		in.Note = *r.Note
	}
	in.UserID = strings.TrimSpace(in.UserID)
	in.Item = strings.TrimSpace(in.Item)
	return in
}

func validateInput(in CreateInput) error {
	if in.UserID == "" {
		return errors.New("user_id is required")
	}
	if in.Item == "" {
		return errors.New("item is required")
	}
	if in.Quantity <= 0 {
		return errors.New("quantity must be > 0")
	}
	if in.TotalCents < 0 {
		return errors.New("total_cents must be >= 0")
	}
	return nil
}

func decodeCreate(w http.ResponseWriter, r *http.Request) (CreateInput, bool) {
	defer r.Body.Close()
	var raw rawCreate
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&raw); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be a JSON object")
		return CreateInput{}, false
	}
	in := raw.normalize()
	if err := validateInput(in); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", err.Error())
		return CreateInput{}, false
	}
	return in, true
}

// clientKind resolves the cross-client view: ?client= wins over the
// X-Client header; absent means desktop (full fields) for compatibility.
func clientKind(r *http.Request) (string, error) {
	c := r.URL.Query().Get("client")
	if c == "" {
		c = r.Header.Get("X-Client")
	}
	switch strings.ToLower(strings.TrimSpace(c)) {
	case "", "desktop":
		return "desktop", nil
	case "mobile":
		return "mobile", nil
	case "legacy":
		return "legacy", nil
	default:
		return "", fmt.Errorf("unknown client %q", c)
	}
}

// shapeOrder renders an order for a client kind:
//   - desktop: every field
//   - mobile:  slim field set for small screens / low bandwidth
//   - legacy:  old field names kept for pre-v2 clients
func shapeOrder(o *Order, client string) map[string]any {
	switch client {
	case "mobile":
		return map[string]any{
			"id":          o.ID,
			"item":        o.Item,
			"quantity":    o.Quantity,
			"total_cents": o.TotalCents,
			"status":      o.Status,
		}
	case "legacy":
		return map[string]any{
			"order_id":     o.ID,
			"userId":       o.UserID,
			"sku":          o.Item,
			"qty":          o.Quantity,
			"amount_cents": o.TotalCents,
			"state":        o.Status,
		}
	default: // desktop
		return map[string]any{
			"id":          o.ID,
			"user_id":     o.UserID,
			"item":        o.Item,
			"quantity":    o.Quantity,
			"total_cents": o.TotalCents,
			"status":      o.Status,
			"note":        o.Note,
			"created_at":  o.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			"updated_at":  o.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
	}
}
