package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := &Server{store: NewStore()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", srv.health)
	mux.HandleFunc("GET /api/orders/{id}", srv.getOrder)
	mux.HandleFunc("POST /api/orders", srv.legacyCreate)
	mux.HandleFunc("GET /api/orders", srv.legacyList)
	mux.HandleFunc("GET /api/v2/orders", srv.v2List)
	mux.HandleFunc("POST /api/v2/orders", srv.v2Create)
	addr := "127.0.0.1:" + port
	log.Printf("ordersvc listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

type Server struct {
	store *Store
}
