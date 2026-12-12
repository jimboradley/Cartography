package db

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrSingleUserPasswordNotConfigured     = errors.New("single-user password is not configured")
	ErrSingleUserPasswordAlreadyConfigured = errors.New("single-user password is already configured")
	ErrSingleUserPasswordEmpty             = errors.New("single-user password cannot be empty")
)

const (
	legacyArgon2IDHashPrefix = "legacy-argon2id$"
	legacyArgon2Time         = 2
	legacyArgon2Memory       = 19 * 1024
	legacyArgon2Threads      = 1
	legacyArgon2KeyLength    = 32
	legacyArgon2SaltLength   = 16
)

// hashLegacyLongPassword uses Argon2id because bcrypt silently ignores bytes
// after byte 72. This format is only for passwords imported from the old
// APP_PASSWORD setting; newly chosen passwords retain the bcrypt 72-byte cap.
func hashLegacyLongPassword(password string) (string, error) {
	salt := make([]byte, legacyArgon2SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, legacyArgon2Time, legacyArgon2Memory, legacyArgon2Threads, legacyArgon2KeyLength)
	return fmt.Sprintf("%sv=19$m=%d,t=%d,p=%d$%s$%s",
		legacyArgon2IDHashPrefix,
		legacyArgon2Memory, legacyArgon2Time, legacyArgon2Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash)), nil
}

func verifyLegacyLongPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != "legacy-argon2id" || parts[1] != "v=19" ||
		parts[2] != fmt.Sprintf("m=%d,t=%d,p=%d", legacyArgon2Memory, legacyArgon2Time, legacyArgon2Threads) {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(salt) != legacyArgon2SaltLength {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(expected) != legacyArgon2KeyLength {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, legacyArgon2Time, legacyArgon2Memory, legacyArgon2Threads, legacyArgon2KeyLength)
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func migrateSingleUserPassword(legacyPassword string, multiUser bool) error {
	if _, err := DB.Exec(`
		CREATE TABLE IF NOT EXISTS single_user_credentials (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			password_hash TEXT,
			legacy_migration_complete BOOLEAN NOT NULL DEFAULT FALSE,
			updated_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now'))
		)
	`); err != nil {
		return err
	}
	// Keep a singleton row even before setup. Its migration flag records that
	// APP_PASSWORD must never be imported later after a multi-user install is
	// switched back to single-user mode.
	if _, err := DB.Exec(`
		INSERT OR IGNORE INTO single_user_credentials (id) VALUES (1)
	`); err != nil {
		return err
	}

	// A password created or migrated previously always wins over environment
	// changes. Mark it complete so a later mode switch cannot import a value.
	if _, err := DB.Exec(`
		UPDATE single_user_credentials SET legacy_migration_complete = TRUE
		WHERE id = 1 AND password_hash IS NOT NULL AND legacy_migration_complete = FALSE
	`); err != nil {
		return err
	}
	if multiUser {
		_, err := DB.Exec(`
			UPDATE single_user_credentials SET legacy_migration_complete = TRUE WHERE id = 1
		`)
		return err
	}
	if legacyPassword == "" {
		// Leave migration eligible: a single-user operator may still supply the
		// legacy setting on a later startup before completing first-run setup.
		return nil
	}

	var hash string
	var err error
	if len(legacyPassword) > MaxPasswordBytes {
		hash, err = hashLegacyLongPassword(legacyPassword)
	} else {
		var encoded []byte
		encoded, err = bcrypt.GenerateFromPassword([]byte(legacyPassword), bcrypt.DefaultCost)
		hash = string(encoded)
	}
	if err != nil {
		return fmt.Errorf("hash legacy single-user password: %w", err)
	}

	// The conditional update is the migration's atomic claim. If another
	// startup or first-run setup wins first, this process cannot replace it.
	_, err = DB.Exec(`
		UPDATE single_user_credentials
		SET password_hash = ?, legacy_migration_complete = TRUE,
		    updated_at = strftime('%s', 'now')
		WHERE id = 1 AND password_hash IS NULL AND legacy_migration_complete = FALSE
	`, hash)
	return err
}

func SingleUserPasswordConfigured() (bool, error) {
	var exists bool
	err := DB.QueryRow(`SELECT EXISTS (
		SELECT 1 FROM single_user_credentials WHERE id = 1 AND password_hash IS NOT NULL
	)`).Scan(&exists)
	return exists, err
}

func verifySingleUserPasswordHash(hash, password string) error {
	if strings.HasPrefix(hash, legacyArgon2IDHashPrefix) {
		if !verifyLegacyLongPassword(hash, password) {
			return ErrInvalidCredentials
		}
		return nil
	}
	if len(password) > MaxPasswordBytes || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return ErrInvalidCredentials
	}
	return nil
}

// APP_PASSWORD is deliberately not consulted here. It is only a one-time
// migration input for installations upgrading from the legacy shared password.
func AuthenticateSingleUserPassword(password string) error {
	var hash string
	if err := DB.QueryRow(`
		SELECT password_hash FROM single_user_credentials
		WHERE id = 1 AND password_hash IS NOT NULL
	`).Scan(&hash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSingleUserPasswordNotConfigured
		}
		return err
	}
	return verifySingleUserPasswordHash(hash, password)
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
// upsert is atomic: concurrent setup attempts cannot replace the winning hash.
func CreateSingleUserPassword(password string) error {
	hash, err := hashSingleUserPassword(password)
	if err != nil {
		return err
	}
	result, err := DB.Exec(`
		INSERT INTO single_user_credentials (id, password_hash, legacy_migration_complete, updated_at)
		VALUES (1, ?, TRUE, strftime('%s', 'now'))
		ON CONFLICT(id) DO UPDATE SET
			password_hash = excluded.password_hash,
			legacy_migration_complete = TRUE,
			updated_at = excluded.updated_at
		WHERE single_user_credentials.password_hash IS NULL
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

// SetSingleUserPassword verifies and replaces the shared credential. It is
// retained for callers that do not manage browser sessions.
func SetSingleUserPassword(currentPassword, newPassword string) error {
	return setSingleUserPassword(currentPassword, newPassword, "", false)
}

// ChangeSingleUserPassword atomically replaces the shared credential and
// invalidates every other single-user session. The submitting session remains
// valid. Multi-user account sessions are not touched.
func ChangeSingleUserPassword(currentPassword, newPassword, keepSessionID string) error {
	if keepSessionID == "" {
		return errors.New("current session is required for a password change")
	}
	return setSingleUserPassword(currentPassword, newPassword, keepSessionID, true)
}

var singleUserPasswordChangeMu sync.Mutex

func setSingleUserPassword(currentPassword, newPassword, keepSessionID string, invalidateOtherSessions bool) error {
	// Serialize password updates in this process so concurrent requests do not
	// race their read/verify/write sequence. The SQL compare-and-swap also
	// protects against changes made by another process sharing the database.
	singleUserPasswordChangeMu.Lock()
	defer singleUserPasswordChangeMu.Unlock()

	var currentHash string
	if err := DB.QueryRow(`
		SELECT password_hash FROM single_user_credentials
		WHERE id = 1 AND password_hash IS NOT NULL
	`).Scan(&currentHash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSingleUserPasswordNotConfigured
		}
		return err
	}
	if err := verifySingleUserPasswordHash(currentHash, currentPassword); err != nil {
		return err
	}

	newHash, err := hashSingleUserPassword(newPassword)
	if err != nil {
		return err
	}

	// Keep the credential update and session revocation in one transaction.
	// The compare-and-swap protects against two concurrent password changes
	// that both verified the same old hash before either began writing.
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.Exec(`
		UPDATE single_user_credentials
		SET password_hash = ?, legacy_migration_complete = TRUE,
		    updated_at = strftime('%s', 'now')
		WHERE id = 1 AND password_hash = ?
	`, newHash, currentHash)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated == 0 {
		return ErrInvalidCredentials
	}
	if invalidateOtherSessions {
		if _, err := tx.Exec(`
			DELETE FROM sessions
			WHERE COALESCE(user_id, 0) = 0 AND id <> ?
		`, keepSessionID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
