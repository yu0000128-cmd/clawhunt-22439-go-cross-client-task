package main

import (
	"fmt"
	"sync"
	"time"
)

// Order is the canonical in-memory order record.
type Order struct {
	Seq        int64     `json:"-"`
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	Item       string    `json:"item"`
	Quantity   int       `json:"quantity"`
	TotalCents int64     `json:"total_cents"`
	Status     string    `json:"status"`
	Note       string    `json:"note,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// CreateInput is the normalized create-order request.
type CreateInput struct {
	UserID     string `json:"user_id"`
	Item       string `json:"item"`
	Quantity   int    `json:"quantity"`
	TotalCents int64  `json:"total_cents"`
	Note       string `json:"note,omitempty"`
}

type idemRecord struct {
	fingerprint string
	orderID     string
}

// Store is a concurrency-safe in-memory store. A single mutex guards
// orders and the idempotency index so check-and-create is atomic.
type Store struct {
	mu     sync.Mutex
	seq    int64
	orders []*Order
	byID   map[string]*Order
	idem   map[string]idemRecord
	base   time.Time
}

func NewStore() *Store {
	s := &Store{
		byID: make(map[string]*Order),
		idem: make(map[string]idemRecord),
		base: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	seed := []CreateInput{
		{UserID: "alice", Item: "keyboard", Quantity: 1, TotalCents: 12900, Note: "seed"},
		{UserID: "alice", Item: "mouse", Quantity: 2, TotalCents: 5800, Note: "seed"},
		{UserID: "bob", Item: "monitor", Quantity: 1, TotalCents: 89900, Note: "seed"},
		{UserID: "bob", Item: "cable", Quantity: 3, TotalCents: 2700, Note: "seed"},
		{UserID: "carol", Item: "headset", Quantity: 1, TotalCents: 34900, Note: "seed"},
	}
	for _, in := range seed {
		s.createLocked(in)
	}
	return s
}

// createLocked appends a new order. Caller must hold s.mu
// (NewStore is single-threaded during seeding).
func (s *Store) createLocked(in CreateInput) *Order {
	s.seq++
	ts := s.base.Add(time.Duration(s.seq) * time.Minute)
	o := &Order{
		Seq:        s.seq,
		ID:         fmt.Sprintf("ord-%04d", s.seq),
		UserID:     in.UserID,
		Item:       in.Item,
		Quantity:   in.Quantity,
		TotalCents: in.TotalCents,
		Status:     "created",
		Note:       in.Note,
		CreatedAt:  ts,
		UpdatedAt:  ts,
	}
	s.orders = append(s.orders, o)
	s.byID[o.ID] = o
	return o
}

func (s *Store) Create(in CreateInput) *Order {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createLocked(in)
}

func (s *Store) Get(id string) (*Order, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.byID[id]
	return o, ok
}

// CreateIdempotent atomically checks the (user_id, key) index and
// creates the order if absent. Holding s.mu across check-and-create
// makes concurrent duplicate submissions collapse to one order.
// Returns (order, replayed, conflict).
func (s *Store) CreateIdempotent(in CreateInput, key, fingerprint string) (*Order, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	scope := in.UserID + "\x00" + key
	if rec, ok := s.idem[scope]; ok {
		if rec.fingerprint != fingerprint {
			return nil, false, true
		}
		return s.byID[rec.orderID], true, false
	}
	o := s.createLocked(in)
	s.idem[scope] = idemRecord{fingerprint: fingerprint, orderID: o.ID}
	return o, false, false
}

// Snapshot returns orders in stable insertion (seq) order.
func (s *Store) Snapshot() []*Order {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Order, len(s.orders))
	copy(out, s.orders)
	return out
}
