// Package fsm keeps the per-user conversation state (which question the bot waits for).
package fsm

import (
	"context"
	"strconv"
	"time"

	"taskbot/internal/platform/clock"
)

// Session is the conversation state of one user. Data holds small string values.
type Session struct {
	UserID   int64             `bson:"_id"`
	State    string            `bson:"state"`
	Data     map[string]string `bson:"data"`
	ExpireAt time.Time         `bson:"expireAt"`
}

// Get returns a data value.
func (s *Session) Get(k string) string { return s.Data[k] }

// Int returns a data value as int (0 when missing).
func (s *Session) Int(k string) int { n, _ := strconv.Atoi(s.Data[k]); return n }

// Set stores a data value.
func (s *Session) Set(k, v string) {
	if s.Data == nil {
		s.Data = map[string]string{}
	}
	s.Data[k] = v
}

// Store persists sessions (Mongo with TTL on expireAt).
type Store interface {
	GetSession(ctx context.Context, userID int64) (*Session, error) // nil when none
	SaveSession(ctx context.Context, s *Session) error
	DeleteSession(ctx context.Context, userID int64) error
}

// Manager wraps a store with TTL handling.
type Manager struct {
	store Store
	clock clock.Clock
	ttl   time.Duration
}

// NewManager creates a manager.
func NewManager(store Store, c clock.Clock, ttl time.Duration) *Manager {
	return &Manager{store: store, clock: c, ttl: ttl}
}

// Load returns the session of a user; an expired or missing one becomes an empty session.
func (m *Manager) Load(ctx context.Context, userID int64) (*Session, error) {
	s, err := m.store.GetSession(ctx, userID)
	if err != nil {
		return nil, err
	}
	if s == nil || (!s.ExpireAt.IsZero() && s.ExpireAt.Before(m.clock.Now())) {
		return &Session{UserID: userID, Data: map[string]string{}}, nil
	}
	if s.Data == nil {
		s.Data = map[string]string{}
	}
	return s, nil
}

// Enter switches to state, keeping data.
func (m *Manager) Enter(ctx context.Context, s *Session, state string) error {
	s.State = state
	s.ExpireAt = m.clock.Now().Add(m.ttl)
	return m.store.SaveSession(ctx, s)
}

// Save persists data without changing state.
func (m *Manager) Save(ctx context.Context, s *Session) error {
	s.ExpireAt = m.clock.Now().Add(m.ttl)
	return m.store.SaveSession(ctx, s)
}

// Reset clears state and data.
func (m *Manager) Reset(ctx context.Context, s *Session) error {
	s.State = ""
	s.Data = map[string]string{}
	return m.store.DeleteSession(ctx, s.UserID)
}
