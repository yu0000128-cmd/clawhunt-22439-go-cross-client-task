package main

import "net/http"

// TODO(task): implement the v2 cross-client endpoints described in
// ../README.md:
//
//   GET  /api/v2/orders   cursor pagination + per-client field shaping
//   POST /api/v2/orders   idempotent create (Idempotency-Key)
//
// Existing endpoints in handlers.go must keep working unchanged.

func (s *Server) v2List(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotImplemented, "not_implemented", "v2 list not implemented yet")
}

func (s *Server) v2Create(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotImplemented, "not_implemented", "v2 create not implemented yet")
}
