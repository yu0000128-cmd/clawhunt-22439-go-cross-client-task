package main

import "net/http"

// ---- Existing behaviour (must keep working; regression surface) ----

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request) {
	o, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "order not found")
		return
	}
	writeJSON(w, http.StatusOK, shapeOrder(o, "desktop"))
}

// legacyCreate is the original non-idempotent create endpoint.
// Old clients depend on it; do not change its contract.
func (s *Server) legacyCreate(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeCreate(w, r)
	if !ok {
		return
	}
	o := s.store.Create(in)
	writeJSON(w, http.StatusCreated, shapeOrder(o, "desktop"))
}

// legacyList returns every order, unpaginated, as old clients expect.
func (s *Server) legacyList(w http.ResponseWriter, r *http.Request) {
	orders := s.store.Snapshot()
	items := make([]map[string]any, 0, len(orders))
	for _, o := range orders {
		items = append(items, shapeOrder(o, "desktop"))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}
