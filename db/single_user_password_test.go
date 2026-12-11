package db

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func initSingleUserPasswordDatabase(t *testing.T, password, multiUser string) {
	t.Helper()
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "single-user.db"))
	t.Setenv("APP_PASSWORD", password)
	t.Setenv("MULTI_USER", multiUser)
	Init()
	t.Cleanup(Close)
}

func TestFreshDatabaseHasNoSingleUserCredentialWithoutLegacyPassword(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	configured, err := SingleUserPasswordConfigured()
	if err != nil {
		t.Fatal(err)
	}
	if configured {
		t.Fatal("fresh database unexpectedly has a shared password")
	}
	if err := AuthenticateSingleUserPassword("anything"); !errors.Is(err, ErrSingleUserPasswordNotConfigured) {
		t.Fatalf("authentication error = %v, want not configured", err)
	}
}

func TestLegacyAPPPasswordIsMigratedOnceAndSurvivesReinitialization(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	t.Setenv("DB_PATH", path)
	t.Setenv("MULTI_USER", "false")
	t.Setenv("APP_PASSWORD", "legacy password")
	Init()
	if err := AuthenticateSingleUserPassword("legacy password"); err != nil {
		t.Fatalf("legacy password did not authenticate: %v", err)
	}
	var stored string
	if err := DB.QueryRow(`SELECT password_hash FROM single_user_credentials WHERE id = 1`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == "legacy password" || !strings.HasPrefix(stored, "$2") {
		t.Fatalf("stored credential is not a bcrypt hash: %q", stored)
	}
	t.Setenv("APP_PASSWORD", "new environment password")
	if err := migrateSingleUserPassword("new environment password", false); err != nil {
		t.Fatal(err)
	}
	if err := AuthenticateSingleUserPassword("legacy password"); err != nil {
		t.Fatal("environment change replaced the migrated password:", err)
	}
	if err := AuthenticateSingleUserPassword("new environment password"); err == nil {
		t.Fatal("new environment password unexpectedly authenticated")
	}
	Close()
	Init()
	defer Close()
	if err := AuthenticateSingleUserPassword("legacy password"); err != nil {
		t.Fatal("legacy password did not survive database restart:", err)
	}
}

func TestLegacyAPPPasswordLongerThanBcryptLimitRemainsUsable(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	legacyPassword := strings.Repeat("legacy-", 20) // 140 bytes
	if err := migrateSingleUserPassword(legacyPassword, false); err != nil {
		t.Fatalf("long legacy password migration failed: %v", err)
	}
	if err := AuthenticateSingleUserPassword(legacyPassword); err != nil {
		t.Fatalf("long legacy password did not authenticate: %v", err)
	}
	if err := AuthenticateSingleUserPassword(legacyPassword + "-different"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("different long password error = %v, want invalid credentials", err)
	}
	var stored string
	if err := DB.QueryRow(`SELECT password_hash FROM single_user_credentials WHERE id = 1`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, legacyArgon2IDHashPrefix) || strings.Contains(stored, legacyPassword) {
		t.Fatal("long legacy password was not stored as a marked Argon2id hash")
	}
}

func TestMultiUserBootstrapPasswordDoesNotCreateSharedCredential(t *testing.T) {
	initSingleUserPasswordDatabase(t, "admin bootstrap password", "true")
	configured, err := SingleUserPasswordConfigured()
	if err != nil {
		t.Fatal(err)
	}
	if configured {
		t.Fatal("multi-user APP_PASSWORD was copied into the single-user credential")
	}
	// Switching back to single-user mode must not reinterpret the multi-user
	// bootstrap password as a shared password.
	if err := migrateSingleUserPassword("admin bootstrap password", false); err != nil {
		t.Fatal(err)
	}
	if err := AuthenticateSingleUserPassword("admin bootstrap password"); !errors.Is(err, ErrSingleUserPasswordNotConfigured) {
		t.Fatalf("multi-user bootstrap password became a shared credential: %v", err)
	}
}

func TestSingleUserPasswordCreationAndChangeUseBcrypt(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	if err := CreateSingleUserPassword("a new shared password"); err != nil {
		t.Fatal(err)
	}
	if err := AuthenticateSingleUserPassword("a new shared password"); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := DB.QueryRow(`SELECT password_hash FROM single_user_credentials WHERE id = 1`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == "a new shared password" || !strings.HasPrefix(stored, "$2") {
		t.Fatalf("stored credential is not a bcrypt hash: %q", stored)
	}

	if err := SetSingleUserPassword("a new shared password", "replacement password"); err != nil {
		t.Fatal(err)
	}
	if err := AuthenticateSingleUserPassword("a new shared password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password error = %v, want invalid credentials", err)
	}
	if err := AuthenticateSingleUserPassword("replacement password"); err != nil {
		t.Fatalf("new password did not authenticate: %v", err)
	}
}


func TestPasswordChangeRejectsIncorrectCurrentPassword(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	if err := CreateSingleUserPassword("current password"); err != nil {
		t.Fatal(err)
	}
	if err := SetSingleUserPassword("wrong password", "replacement password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("change with wrong current password error = %v, want invalid credentials", err)
	}
	if err := AuthenticateSingleUserPassword("current password"); err != nil {
		t.Fatal("incorrect current password changed the credential:", err)
	}
}

func TestConcurrentPasswordChangesCannotBothUseSameCurrentPassword(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	if err := CreateSingleUserPassword("current password"); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	for _, password := range []string{"replacement one", "replacement two"} {
		go func(next string) {
			<-start
			results <- SetSingleUserPassword("current password", next)
		}(password)
	}
	close(start)

	succeeded := 0
	for i := 0; i < 2; i++ {
		if err := <-results; err == nil {
			succeeded++
		} else if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("unexpected concurrent password change error: %v", err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("successful concurrent password changes = %d, want exactly one", succeeded)
	}
	accepted := 0
	for _, password := range []string{"replacement one", "replacement two"} {
		if err := AuthenticateSingleUserPassword(password); err == nil {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("accepted %d replacement passwords, want exactly one", accepted)
	}
}

func TestSingleUserPasswordRejectsEmptyAndOverlongNewPasswords(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	if err := CreateSingleUserPassword("valid current password"); err != nil {
		t.Fatal(err)
	}
	for _, password := range []string{"", strings.Repeat("x", MaxPasswordBytes+1)} {
		want := ErrSingleUserPasswordEmpty
		if password != "" {
			want = ErrPasswordTooLong
		}
		if err := CreateSingleUserPassword(password); !errors.Is(err, want) {
			t.Fatalf("create invalid password error = %v, want %v", err, want)
		}
		if err := SetSingleUserPassword("valid current password", password); !errors.Is(err, want) {
			t.Fatalf("set invalid password error = %v, want %v", err, want)
		}
	}
	if err := AuthenticateSingleUserPassword("valid current password"); err != nil {
		t.Fatalf("invalid password attempt changed the existing credential: %v", err)
	}
	if err := AuthenticateSingleUserPassword("replacement password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("rejected replacement password error = %v, want invalid credentials", err)
	}
}

func TestSetSingleUserPasswordRequiresExistingCredential(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	if err := SetSingleUserPassword("current password", "replacement password"); !errors.Is(err, ErrSingleUserPasswordNotConfigured) {
		t.Fatalf("set without existing credential error = %v, want not configured", err)
	}
}

func TestCreateSingleUserPasswordCannotOverwriteExistingCredential(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	if err := CreateSingleUserPassword("first password"); err != nil {
		t.Fatal(err)
	}
	if err := CreateSingleUserPassword("second password"); !errors.Is(err, ErrSingleUserPasswordAlreadyConfigured) {
		t.Fatalf("second create error = %v, want already configured", err)
	}
	if err := AuthenticateSingleUserPassword("first password"); err != nil {
		t.Fatal("first password was overwritten:", err)
	}
}

func TestConcurrentFirstRunCreationKeepsExactlyOnePassword(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	DB.SetMaxOpenConns(8)

	const attempts = 8
	var wg sync.WaitGroup
	errs := make(chan error, attempts)
	passwords := make([]string, attempts)
	for i := range passwords {
		passwords[i] = strings.Repeat(string(rune('a'+i)), 12)
		wg.Add(1)
		go func(password string) {
			defer wg.Done()
			errs <- CreateSingleUserPassword(password)
		}(passwords[i])
	}
	wg.Wait()
	close(errs)

	created := 0
	for err := range errs {
		if err == nil {
			created++
		} else if !errors.Is(err, ErrSingleUserPasswordAlreadyConfigured) {
			t.Fatalf("unexpected concurrent creation error: %v", err)
		}
	}
	if created != 1 {
		t.Fatalf("successful concurrent creations = %d, want exactly one", created)
	}

	accepted := 0
	for _, password := range passwords {
		if err := AuthenticateSingleUserPassword(password); err == nil {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("accepted %d concurrent setup passwords, want exactly one", accepted)
	}
}

func TestConcurrentLegacyPasswordMigrationKeepsOneCredential(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	DB.SetMaxOpenConns(8)

	const attempts = 8
	var wg sync.WaitGroup
	errs := make(chan error, attempts)
	passwords := make([]string, attempts)
	for i := range passwords {
		passwords[i] = strings.Repeat(string(rune('a'+i)), 12)
		wg.Add(1)
		go func(password string) {
			defer wg.Done()
			errs <- migrateSingleUserPassword(password, false)
		}(passwords[i])
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent migration failed: %v", err)
		}
	}

	accepted := 0
	for _, password := range passwords {
		if err := AuthenticateSingleUserPassword(password); err == nil {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("accepted %d concurrent migration passwords, want exactly one", accepted)
	}
}


func TestEmptySingleUserInstallCanMigratePasswordSuppliedLater(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	if err := migrateSingleUserPassword("added later", false); err != nil {
		t.Fatal(err)
	}
	if err := AuthenticateSingleUserPassword("added later"); err != nil {
		t.Fatalf("password supplied after an initially empty startup did not migrate: %v", err)
	}
}

func TestMalformedStoredPasswordHashesFailClosed(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	if err := CreateSingleUserPassword("valid password"); err != nil {
		t.Fatal(err)
	}
	if _, err := DB.Exec(`UPDATE single_user_credentials SET password_hash = 'not-a-valid-hash' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := AuthenticateSingleUserPassword("valid password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("malformed hash authentication error = %v, want invalid credentials", err)
	}
	if _, err := DB.Exec(`UPDATE single_user_credentials SET password_hash = ? WHERE id = 1`, legacyArgon2IDHashPrefix+"malformed"); err != nil {
		t.Fatal(err)
	}
	if err := AuthenticateSingleUserPassword("valid password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("malformed Argon2id hash authentication error = %v, want invalid credentials", err)
	}
}

func TestSingleUserPasswordMigrationReturnsDatabaseErrors(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	Close()
	if err := migrateSingleUserPassword("legacy password", false); err == nil {
		t.Fatal("migration unexpectedly succeeded with a closed database")
	}
}
