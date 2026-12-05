// Package storetest opens a migrated throwaway database for tests.
package storetest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"git.juzo.io/juzo/hashi/internal/store"
)

var (
	templateOnce  sync.Once
	templateBytes []byte
	templateErr   error
)

// migratedTemplate runs all SQLite migrations once per test process and caches the resulting database file in memory.
// Under -race, modernc.org/sqlite takes ~3s per fresh migration; cloning the pre-migrated bytes drops per-test setup
// to ~1ms while keeping every test completely isolated on its own file.
func migratedTemplate() ([]byte, error) {
	templateOnce.Do(func() {
		dir, err := os.MkdirTemp("", "hashi-storetest-template-*")
		if err != nil {
			templateErr = fmt.Errorf("create template dir: %w", err)
			return
		}
		defer func() { _ = os.RemoveAll(dir) }()

		tmpPath := filepath.Join(dir, "template.db")
		ctx := context.Background()
		s, err := store.Open(ctx, tmpPath)
		if err != nil {
			templateErr = fmt.Errorf("open template store: %w", err)
			return
		}
		if err := s.Migrate(ctx, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
			_ = s.Close()
			templateErr = fmt.Errorf("migrate template store: %w", err)
			return
		}
		// Flush WAL into the single main DB file so copying template.db alone is a complete, consistent database.
		if _, err := s.Writer.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
			_ = s.Close()
			templateErr = fmt.Errorf("checkpoint template store: %w", err)
			return
		}
		if _, err := s.Writer.ExecContext(ctx, "PRAGMA journal_mode(DELETE)"); err != nil {
			_ = s.Close()
			templateErr = fmt.Errorf("switch template journal_mode: %w", err)
			return
		}
		if err := s.Close(); err != nil {
			templateErr = fmt.Errorf("close template store: %w", err)
			return
		}
		templateBytes, templateErr = os.ReadFile(tmpPath) //nolint:gosec // temp file created in this function
	})
	return templateBytes, templateErr
}

// Seed writes a freshly migrated database to path if no file exists there yet.
// Existing files are left untouched (e.g. restart tests).
func Seed(t testing.TB, path string) bool {
	t.Helper()
	if _, err := os.Stat(path); err == nil {
		return false
	} else if !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	data, err := migratedTemplate()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return true
}

// New returns a migrated store in t.TempDir(), closed when the test ends.
func New(t testing.TB) *store.Store {
	t.Helper()
	return Open(t, filepath.Join(t.TempDir(), "hashi.db"))
}

// Open opens and migrates the database at path (reopen the same path to simulate a restart).
func Open(t testing.TB, path string) *store.Store {
	t.Helper()
	seeded := Seed(t, path)
	ctx := context.Background()
	s, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if !seeded {
		if err := s.Migrate(ctx, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
			t.Fatal(err)
		}
	}
	return s
}
