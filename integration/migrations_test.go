//go:build integration

// Package integration contains end-to-end tests for dots.
package integration

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestDatabaseMigrationsFromScratchAndAlreadyCurrent(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	env.requireRun("init", env.repo, "--profile", "personal")

	repoDB := filepath.Join(env.repo, "personal.db")
	stateDB := filepath.Join(env.state, "dots", "personal.db")
	assertSQLiteMigrationVersion(t, repoDB, 3)
	assertSQLiteMigrationVersion(t, stateDB, 2)

	env.requireRun("status")
	assertSQLiteMigrationVersion(t, repoDB, 3)
	assertSQLiteMigrationVersion(t, stateDB, 2)
}

func TestDatabaseMigrationsFromLegacyRepoV1(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	writePersonalConfig(t, env)
	if err := os.MkdirAll(filepath.Join(env.repo, "personal"), 0o750); err != nil {
		t.Fatalf("create profile directory: %v", err)
	}
	createLegacyPersonalRepoDB(t, filepath.Join(env.repo, "personal.db"), 1, nil)
	createLegacyPersonalStateDB(t, filepath.Join(env.state, "dots", "personal.db"))

	env.requireRun("status")
	assertSQLiteMigrationVersion(t, filepath.Join(env.repo, "personal.db"), 3)
	assertSQLiteMigrationVersion(t, filepath.Join(env.state, "dots", "personal.db"), 2)
}

func TestDatabaseMigrationsStampLegacyRepoV2WithoutGooseTracking(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	writePersonalConfig(t, env)
	if err := os.MkdirAll(filepath.Join(env.repo, "personal"), 0o750); err != nil {
		t.Fatalf("create profile directory: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(env.home, ".config", "legacy"), 0o750); err != nil {
		t.Fatalf("create tracked destination directory: %v", err)
	}

	repoDB := filepath.Join(env.repo, "personal.db")
	stateDB := filepath.Join(env.state, "dots", "personal.db")
	createLegacyPersonalRepoDB(t, repoDB, 2, []string{".config/legacy"})
	createLegacyPersonalStateDB(t, stateDB)

	env.requireRun("status")
	assertSQLiteMigrationVersion(t, repoDB, 3)
	assertSQLiteMigrationVersion(t, stateDB, 2)
	withSQLiteDatabase(t, repoDB, func(db *sql.DB) {
		var trackedDir string
		if err := db.QueryRow(`SELECT path FROM tracked_dirs WHERE path = '.config/legacy'`).Scan(&trackedDir); err != nil {
			t.Fatalf("read tracked directory: %v", err)
		}
		if trackedDir != ".config/legacy" {
			t.Fatalf("tracked directory = %q, want .config/legacy", trackedDir)
		}
	})
}

func TestDatabaseMigrationsUpgradeGooseRepoV2AndStateV1WithTrackedFiles(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	writePersonalConfig(t, env)
	writeFile(t, filepath.Join(env.home, ".zshrc"), "hello\n", 0o644)
	writeFile(t, filepath.Join(env.repo, "personal", ".zshrc"), "hello\n", 0o644)

	const helloSHA = "5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03"
	repoDB := filepath.Join(env.repo, "personal.db")
	stateDB := filepath.Join(env.state, "dots", "personal.db")

	withSQLiteDatabase(t, repoDB, func(db *sql.DB) {
		for _, stmt := range []string{
			`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
			`INSERT INTO meta (key, value) VALUES ('profile', 'personal')`,
			`CREATE TABLE files (path TEXT PRIMARY KEY, sha256 TEXT NOT NULL, mode INTEGER NOT NULL, size INTEGER NOT NULL, updated_at TEXT NOT NULL)`,
			`CREATE TABLE tracked_dirs (path TEXT PRIMARY KEY, updated_at TEXT NOT NULL)`,
			`CREATE TABLE dots_schema_migrations (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')))`,
			`INSERT INTO dots_schema_migrations (version_id, is_applied) VALUES (0, 1), (1, 1), (2, 1)`,
			`INSERT INTO files (path, sha256, mode, size, updated_at) VALUES ('.zshrc', '` + helloSHA + `', 420, 6, '2026-07-05T00:00:00Z')`,
		} {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatalf("seed repo db: %v", err)
			}
		}
	})
	withSQLiteDatabase(t, stateDB, func(db *sql.DB) {
		for _, stmt := range []string{
			`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
			`INSERT INTO meta (key, value) VALUES ('profile', 'personal')`,
			`CREATE TABLE files (path TEXT PRIMARY KEY, sha256 TEXT NOT NULL, repo_sha256 TEXT NOT NULL, mode INTEGER NOT NULL, size INTEGER NOT NULL, applied_at TEXT NOT NULL)`,
			`CREATE TABLE dots_schema_migrations (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')))`,
			`INSERT INTO dots_schema_migrations (version_id, is_applied) VALUES (0, 1), (1, 1)`,
			`INSERT INTO files (path, sha256, repo_sha256, mode, size, applied_at) VALUES ('.zshrc', '` + helloSHA + `', '` + helloSHA + `', 420, 6, '2026-07-05T00:00:00Z')`,
		} {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatalf("seed state db: %v", err)
			}
		}
	})

	result := env.requireRun("status")
	assertContains(t, result.stdout, "Status: clean")
	assertSQLiteMigrationVersion(t, repoDB, 3)
	assertSQLiteMigrationVersion(t, stateDB, 2)

	withSQLiteDatabase(t, repoDB, func(db *sql.DB) {
		var kind, target string
		if err := db.QueryRow(`SELECT kind, link_target FROM files WHERE path = '.zshrc'`).Scan(&kind, &target); err != nil {
			t.Fatalf("read upgraded repo record: %v", err)
		}
		if kind != "file" || target != "" {
			t.Fatalf("upgraded repo record kind/target = %q/%q, want file/empty", kind, target)
		}
	})
	withSQLiteDatabase(t, stateDB, func(db *sql.DB) {
		var kind, target string
		if err := db.QueryRow(`SELECT kind, link_target FROM files WHERE path = '.zshrc'`).Scan(&kind, &target); err != nil {
			t.Fatalf("read upgraded state record: %v", err)
		}
		if kind != "file" || target != "" {
			t.Fatalf("upgraded state record kind/target = %q/%q, want file/empty", kind, target)
		}
	})
}
