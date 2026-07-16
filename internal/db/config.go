package db

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"
)

// Config keys used to store config structs in the config table.
const (
	ConfigKeyAIConfig     = "ai_config"
	ConfigKeyScannerConfig = "scanner_config"
	ConfigKeyRiskConfig    = "risk_config"
	ConfigKeyNetworkConfig = "network_config"
)

// machineFingerprintSalt is used with os.Hostname() to derive the AES encryption key.
// This is NOT a secure key management solution; it provides basic at-rest obfuscation
// for the API key so it is not stored in plaintext in the SQLite database.
const machineFingerprintSalt = "hyperliquid-agent-v1-key-derivation-salt"

// deriveEncryptionKey creates a 32-byte AES-256 key from the machine fingerprint.
func deriveEncryptionKey() ([]byte, error) {
	hostname, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("get hostname: %w", err)
	}
	material := hostname + ":" + machineFingerprintSalt
	hash := sha256.Sum256([]byte(material))
	return hash[:], nil
}

// encryptAPIKey encrypts a plaintext API key using AES-256-GCM.
// Returns a base64-encoded string containing nonce + ciphertext.
func encryptAPIKey(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}

	key, err := deriveEncryptionKey()
	if err != nil {
		return "", fmt.Errorf("derive key: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create GCM: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// decryptAPIKey decrypts a base64-encoded AES-256-GCM ciphertext.
func decryptAPIKey(ciphertextB64 string) (string, error) {
	if ciphertextB64 == "" {
		return "", nil
	}

	key, err := deriveEncryptionKey()
	if err != nil {
		return "", fmt.Errorf("derive key: %w", err)
	}

	ciphertext, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil {
		return "", fmt.Errorf("decode base64: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create GCM: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt: %w", err)
	}

	return string(plaintext), nil
}

// SaveConfig stores a configuration struct as JSON in the config table.
func SaveConfig(db *sql.DB, key string, value interface{}) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal config %s: %w", key, err)
	}

	now := time.Now().Unix()
	query := `INSERT INTO config (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`

	_, err = db.Exec(query, key, string(data), now)
	if err != nil {
		return fmt.Errorf("save config %s: %w", key, err)
	}
	return nil
}

// LoadConfig loads a configuration struct from JSON stored in the config table.
func LoadConfig(db *sql.DB, key string, target interface{}) error {
	var value string
	err := db.QueryRow(`SELECT value FROM config WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return nil // Not found; target remains at its zero value
	}
	if err != nil {
		return fmt.Errorf("load config %s: %w", key, err)
	}

	if err := json.Unmarshal([]byte(value), target); err != nil {
		return fmt.Errorf("unmarshal config %s: %w", key, err)
	}
	return nil
}

// DeleteConfig removes a configuration entry from the config table.
func DeleteConfig(db *sql.DB, key string) error {
	_, err := db.Exec(`DELETE FROM config WHERE key = ?`, key)
	if err != nil {
		return fmt.Errorf("delete config %s: %w", key, err)
	}
	return nil
}

// EncryptAndSaveAPIKey encrypts an API key and returns the encrypted string.
// Use this before saving an AIConfig that contains a plaintext API key.
func EncryptAndSaveAPIKey(plaintext string) (string, error) {
	return encryptAPIKey(plaintext)
}

// DecryptAPIKey decrypts an encrypted API key back to plaintext.
func DecryptAPIKey(ciphertext string) (string, error) {
	return decryptAPIKey(ciphertext)
}

// RecordCoinListing records the first time a coin was seen, if not already recorded.
func RecordCoinListing(db *sql.DB, coin string, firstSeenAt int64) error {
	query := `INSERT OR IGNORE INTO coin_listing_history (coin, first_seen_at) VALUES (?, ?)`
	_, err := db.Exec(query, coin, firstSeenAt)
	return err
}

// GetCoinFirstSeenAt returns the first_seen_at timestamp for a coin.
// Returns (0, false, nil) if the coin has never been seen.
func GetCoinFirstSeenAt(db *sql.DB, coin string) (int64, bool, error) {
	var ts int64
	err := db.QueryRow(
		`SELECT first_seen_at FROM coin_listing_history WHERE coin = ?`, coin,
	).Scan(&ts)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("get coin first seen %s: %w", coin, err)
	}
	return ts, true, nil
}
