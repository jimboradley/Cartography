package handlers

import (
    "encoding/json"
    "io"
    "net/http"
    "net/http/httptest"
    "testing"
    "time"

    "github.com/gofiber/fiber/v2"
)

func TestGetVersionReturnsRunningBuildIdentity(t *testing.T) {
    oldVersion, oldCommit := AppVersion, GitCommit
    oldCachedVersion, oldCachedTime := cachedVersion, cachedVersionTime
    t.Cleanup(func() {
        AppVersion, GitCommit = oldVersion, oldCommit
        cachedVersion, cachedVersionTime = oldCachedVersion, oldCachedTime
    })

    AppVersion = "0.1.0"
    GitCommit = "5926d6e123456789abcdef0123456789abcdef01"
    cachedVersion = "0.1.1"
    cachedVersionTime = time.Now()

    app := fiber.New()
    app.Get("/api/version", GetVersion)

    response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/version", nil))
    if err != nil {
        t.Fatal(err)
    }
    defer response.Body.Close()

    body, err := io.ReadAll(response.Body)
    if err != nil {
        t.Fatal(err)
    }
    if response.StatusCode != http.StatusOK {
        t.Fatalf("got status %d, want %d: %s", response.StatusCode, http.StatusOK, body)
    }

    var got versionResponse
    if err := json.Unmarshal(body, &got); err != nil {
        t.Fatalf("decode response: %v", err)
    }
    if got.Current != AppVersion {
        t.Errorf("current = %q, want %q", got.Current, AppVersion)
    }
    if got.Commit != GitCommit {
        t.Errorf("commit = %q, want full commit %q", got.Commit, GitCommit)
    }
    if got.ShortCommit != "5926d6e" {
        t.Errorf("short_commit = %q, want %q", got.ShortCommit, "5926d6e")
    }
    if got.Latest != "0.1.1" || !got.UpdateAvailable {
        t.Errorf("update check changed: latest=%q update_available=%v", got.Latest, got.UpdateAvailable)
    }
    if got.ReleaseURL != "https://github.com/jimboradley/Cartography/releases/tag/0.1.1" {
        t.Errorf("release_url = %q", got.ReleaseURL)
    }
}

func TestShortGitCommitHandlesMissingMetadata(t *testing.T) {
    for _, value := range []string{"", "unknown", "abc123"} {
        if got := shortGitCommit(value); got != "unknown" {
            t.Errorf("shortGitCommit(%q) = %q, want unknown", value, got)
        }
    }
    if got := shortGitCommit("abcdef0123456789"); got != "abcdef0" {
        t.Errorf("shortGitCommit returned %q, want %q", got, "abcdef0")
    }
}
