package wallet

import (
	"database/sql"
	"fmt"
	"sync"
	"time"
)

// WalletSession represents a WalletConnect session stored server-side.
type WalletSession struct {
	Topic       string `json:"topic"`
	Address     string `json:"address"`
	ChainID     string `json:"chain_id"`
	Expiry      int64  `json:"expiry"`
	IsConnected bool   `json:"is_connected"`
}

// SessionManager manages the wallet session's persistence to SQLite.
type SessionManager struct {
	mu      sync.RWMutex
	db      *sql.DB
	session *WalletSession
}

// NewSessionManager creates a new session manager backed by the given database.
func NewSessionManager(db *sql.DB) *SessionManager {
	return &SessionManager{
		db: db,
	}
}

// SaveSession persists the wallet session to SQLite and updates the in-memory state.
func (s *SessionManager) SaveSession(session *WalletSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	session.Expiry = time.Now().Add(24 * time.Hour).Unix()
	session.IsConnected = true

	_, err := s.db.Exec(`
		INSERT INTO wallet_session (id, topic, address, chain_id, expiry, is_connected)
		VALUES (1, ?, ?, ?, ?, 1)
		ON CONFLICT(id) DO UPDATE SET
			topic = excluded.topic,
			address = excluded.address,
			chain_id = excluded.chain_id,
			expiry = excluded.expiry,
			is_connected = 1
	`, session.Topic, session.Address, session.ChainID, session.Expiry)
	if err != nil {
		return fmt.Errorf("save session to db: %w", err)
	}

	if session.Address == "" || session.Topic == "" {
		return fmt.Errorf("save session: address and topic are required")
	}

	s.session = &WalletSession{
		Topic:       session.Topic,
		Address:     session.Address,
		ChainID:     session.ChainID,
		Expiry:      session.Expiry,
		IsConnected: true,
	}

	return nil
}

// LoadSession restores the wallet session from SQLite.
func (s *SessionManager) LoadSession() (*WalletSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var topic, address, chainID sql.NullString
	var expiry sql.NullInt64
	var isConnected sql.NullInt64

	err := s.db.QueryRow(`
		SELECT topic, address, chain_id, expiry, is_connected
		FROM wallet_session WHERE id = 1
	`).Scan(&topic, &address, &chainID, &expiry, &isConnected)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load session from db: %w", err)
	}

	session := &WalletSession{}

	if topic.Valid {
		session.Topic = topic.String
	}
	if address.Valid {
		session.Address = address.String
	}
	if chainID.Valid {
		session.ChainID = chainID.String
	}
	if expiry.Valid {
		session.Expiry = expiry.Int64
	}
	if isConnected.Valid && isConnected.Int64 == 1 {
		session.IsConnected = true
	}

	// Check expiry
	if session.Expiry > 0 && session.Expiry < time.Now().Unix() {
		session.IsConnected = false
	}

	s.session = session
	return session, nil
}

// DeleteSession removes the wallet session from SQLite and memory.
func (s *SessionManager) DeleteSession() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`UPDATE wallet_session SET is_connected = 0, topic = NULL WHERE id = 1`)
	if err != nil {
		return fmt.Errorf("delete session from db: %w", err)
	}

	s.session = nil
	return nil
}

// IsConnected reports whether a valid wallet session is active.
func (s *SessionManager) IsConnected() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.session == nil {
		return false
	}
	if !s.session.IsConnected {
		return false
	}
	if s.session.Expiry > 0 && s.session.Expiry < time.Now().Unix() {
		return false
	}
	return true
}

// GetAddress returns the connected wallet address, or empty string.
func (s *SessionManager) GetAddress() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.session == nil {
		return ""
	}
	return s.session.Address
}

// GetSession returns a copy of the current session, or nil.
func (s *SessionManager) GetSession() *WalletSession {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.session == nil {
		return nil
	}
	cp := *s.session
	return &cp
}

// SaveSessionByAddress persists a wallet address without requiring a WalletConnect topic.
// This is used for manual address entry or direct MetaMask extension connections.
func (s *SessionManager) SaveSessionByAddress(address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	expiry := time.Now().Add(24 * time.Hour).Unix()

	_, err := s.db.Exec(`
		INSERT INTO wallet_session (id, topic, address, chain_id, expiry, is_connected)
		VALUES (1, '', ?, '', ?, 1)
		ON CONFLICT(id) DO UPDATE SET
			address = excluded.address,
			expiry = excluded.expiry,
			is_connected = 1
	`, address, expiry)
	if err != nil {
		return fmt.Errorf("save session by address: %w", err)
	}

	s.session = &WalletSession{
		Address:     address,
		Expiry:      expiry,
		IsConnected: true,
	}

	return nil
}
