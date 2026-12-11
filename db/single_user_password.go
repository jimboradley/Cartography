package db

import (
	"database/sql"
	"errors"

	"golang.org/x/crypto/bcrypt"
)

var ErrSingleUserPasswordNotConfigured = errors.New("single-user password is not configured")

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
	if len(legacyPassword) > MaxPasswordBytes {
		return ErrPasswordTooLong
	}
	var exists int
	if err := DB.QueryRow(`SELECT 1 FROM single_user_credentials WHERE id = 1`).Scan(&exists); err == nil {
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(legacyPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	// A single INSERT OR IGNORE is atomic across competing startup processes.
	_, err = DB.Exec(`
		INSERT OR IGNORE INTO single_user_credentials (id, password_hash)
		VALUES (1, ?)
	`, string(hash))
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
	if len(password) > MaxPasswordBytes {
		return ErrInvalidCredentials
	}
	var hash string
	if err := DB.QueryRow(`SELECT password_hash FROM single_user_credentials WHERE id = 1`).Scan(&hash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSingleUserPasswordNotConfigured
		}
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return ErrInvalidCredentials
	}
	return nil
}

// SetSingleUserPassword is the persistence primitive for first-run setup and
// password changes. Plaintext is never written to the database.
func SetSingleUserPassword(password string) error {
	if len(password) > MaxPasswordBytes {
		return ErrPasswordTooLong
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = DB.Exec(`
		INSERT INTO single_user_credentials (id, password_hash, updated_at)
		VALUES (1, ?, strftime('%s', 'now'))
		ON CONFLICT(id) DO UPDATE SET
			password_hash = excluded.password_hash,
			updated_at = excluded.updated_at
	`, string(hash))
	return err
}
