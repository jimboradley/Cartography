package db

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrSingleUserPasswordNotConfigured     = errors.New("single-user password is not configured")
	ErrSingleUserPasswordAlreadyConfigured = errors.New("single-user password is already configured")
	ErrSingleUserPasswordEmpty              = errors.New("single-user password cannot be empty")
)

// Legacy passwords longer than bcrypt's 72-byte input limit are stored as
// bcrypt(SHA-256(password)). The marker lets authentication preserve the exact
// legacy password during upgrade without storing plaintext or weakening the
// bcrypt protection. New passwords always use bcrypt directly and retain the
// normal 72-byte limit.
const legacySHA256HashPrefix = "legacy-sha256:"

func hashLegacySingleUserPassword(password string) (string, error) {
	digest := sha256.Sum256([]byte(password))
	hash, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(digest[:])), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return legacySHA256HashPrefix + string(hash), nil
}

func migrateSingleUserPassword(legacyPassword string, multiUser bool) error {
	if _, err := DB.Exec(`
		CREATE TABLE IF NOT EXISTS single_user_credentials (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			password_hash TEXT NOT NULL,
			updated_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now'))
		)
	`); err != nil {
		return err
	}
	if multiUser || legacyPassword == "" {
		return nil
	}

	var exists int
	if err := DB.QueryRow(`SELECT 1 FROM single_user_credentials WHERE id = 1`).Scan(&exists); err == nil {
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	var hash string
	var err error
	if len(legacyPassword) > MaxPasswordBytes {
		// Existing APP_PASSWORD values were not subject to bcrypt's input
		// limit. Preserve those installations instead of making startup fail.
		hash, err = hashLegacySingleUserPassword(legacyPassword)
	} else {
		var encoded []byte
		encoded, err = bcrypt.GenerateFromPassword([]byte(legacyPassword), bcrypt.DefaultCost)
		hash = string(encoded)
	}
	if err != nil {
		return fmt.Errorf("hash legacy single-user password: %w", err)
	}

	// A single INSERT OR IGNORE is atomic across competing startup processes.
	_, err = DB.Exec(`
		INSERT OR IGNORE INTO single_user_credentials (id, password_hash)
		VALUES (1, ?)
	`, hash)
	return err
}

func SingleUserPasswordConfigured() (bool, error) {
	var exists bool
	err := DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM single_user_credentials WHERE id = 1)`).Scan(&exists)
	return exists, err
}

// APP_PASSWORD is deliberately not consulted here. It is only a one-time
// migration input for installations upgrading from the legacy shared password.
func AuthenticateSingleUserPassword(password string) error {
	var hash string
	if err := DB.QueryRow(`SELECT password_hash FROM single_user_credentials WHERE id = 1`).Scan(&hash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSingleUserPasswordNotConfigured
		}
		return err
	}

	if strings.HasPrefix(hash, legacySHA256HashPrefix) {
		digest := sha256.Sum256([]byte(password))
		if bcrypt.CompareHashAndPassword([]byte(strings.TrimPrefix(hash, legacySHA256HashPrefix)), []byte(hex.EncodeToString(digest[:]))) != nil {
			return ErrInvalidCredentials
		}
		return nil
	}
	if len(password) > MaxPasswordBytes {
		return ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return ErrInvalidCredentials
	}
	return nil
}

func hashSingleUserPassword(password string) (string, error) {
	if password == "" {
		return "", ErrSingleUserPasswordEmpty
	}
	if len(password) > MaxPasswordBytes {
		return "", ErrPasswordTooLong
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// CreateSingleUserPassword is the one-time first-run operation. The conditional
// insert is atomic: concurrent setup attempts cannot replace the winning hash.
func CreateSingleUserPassword(password string) error {
	hash, err := hashSingleUserPassword(password)
	if err != nil {
		return err
	}
	result, err := DB.Exec(`
		INSERT OR IGNORE INTO single_user_credentials (id, password_hash, updated_at)
		VALUES (1, ?, strftime('%s', 'now'))
	`, hash)
	if err != nil {
		return err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 0 {
		return ErrSingleUserPasswordAlreadyConfigured
	}
	return nil
}

// SetSingleUserPassword changes an existing credential. It deliberately does
// not create one; first-run setup must use CreateSingleUserPassword instead.
func SetSingleUserPassword(password string) error {
	hash, err := hashSingleUserPassword(password)
	if err != nil {
		return err
	}
	result, err := DB.Exec(`
		UPDATE single_user_credentials
		SET password_hash = ?, updated_at = strftime('%s', 'now')
		WHERE id = 1
	`, hash)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated == 0 {
		return ErrSingleUserPasswordNotConfigured
	}
	return nil
}
