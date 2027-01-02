package dots

import (
	"database/sql"
	"strings"
	"testing"
)

func TestRepoDBCataloging(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	if err := ensureRepoDB(repo, "personal"); err != nil {
		t.Fatalf("ensureRepoDB() error = %v", err)
	}
	db, err := openRepoDB(repo, "personal")
	if err != nil {
		t.Fatalf("openRepoDB() error = %v", err)
	}
	defer func() { _ = db.Close() }()

	var profile string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key = 'profile'`).Scan(&profile); err != nil {
		t.Fatalf("read profile metadata: %v", err)
	}
	if profile != "personal" {
		t.Fatalf("profile metadata = %q, want personal", profile)
	}
	assertGooseVersion(t, db, 3)

	if err := upsertTrackedDirs(db, []TrackedDirRecord{{Path: "dir/app"}, {Path: "dir"}}); err != nil {
		t.Fatalf("upsertTrackedDirs() error = %v", err)
	}
	dirs, err := listTrackedDirs(db)
	if err != nil {
		t.Fatalf("listTrackedDirs() error = %v", err)
	}
	assertTrackedDirs(t, dirs, []TrackedDirRecord{{Path: "dir"}, {Path: "dir/app"}})

	initial := []FileRecord{
		{Path: "b", Kind: entryKindFile, SHA256: "sha-b", Mode: 0o644, Size: 2},
		{Path: "a", Kind: entryKindFile, SHA256: "sha-a", Mode: 0o755, Size: 1},
	}
	if err := upsertRepoRecords(db, initial); err != nil {
		t.Fatalf("upsertRepoRecords(initial) error = %v", err)
	}

	records, err := listRepoRecords(db)
	if err != nil {
		t.Fatalf("listRepoRecords() error = %v", err)
	}
	assertFileRecords(t, records, []FileRecord{
		{Path: "a", Kind: entryKindFile, SHA256: "sha-a", Mode: 0o755, Size: 1},
		{Path: "b", Kind: entryKindFile, SHA256: "sha-b", Mode: 0o644, Size: 2},
	})

	if err := upsertRepoRecords(db, []FileRecord{{Path: "a", Kind: entryKindFile, SHA256: "sha-a2", Mode: 0o600, Size: 3}}); err != nil {
		t.Fatalf("upsertRepoRecords(update) error = %v", err)
	}
	records, err = listRepoRecords(db)
	if err != nil {
		t.Fatalf("listRepoRecords(updated) error = %v", err)
	}
	assertFileRecords(t, records, []FileRecord{
		{Path: "a", Kind: entryKindFile, SHA256: "sha-a2", Mode: 0o600, Size: 3},
		{Path: "b", Kind: entryKindFile, SHA256: "sha-b", Mode: 0o644, Size: 2},
	})

	if err := replaceRepoRecords(db, []FileRecord{{Path: "c", Kind: entryKindFile, SHA256: "sha-c", Mode: 0o700, Size: 4}}); err != nil {
		t.Fatalf("replaceRepoRecords() error = %v", err)
	}
	records, err = listRepoRecords(db)
	if err != nil {
		t.Fatalf("listRepoRecords(replaced) error = %v", err)
	}
	assertFileRecords(t, records, []FileRecord{{Path: "c", Kind: entryKindFile, SHA256: "sha-c", Mode: 0o700, Size: 4}})
	dirs, err = listTrackedDirs(db)
	if err != nil {
		t.Fatalf("listTrackedDirs(after replace records) error = %v", err)
	}
	assertTrackedDirs(t, dirs, []TrackedDirRecord{{Path: "dir"}, {Path: "dir/app"}})
}

func TestStateDBCatalogingAndForget(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	state := t.TempDir()
	repoDB, err := openRepoDB(repo, "personal")
	if err != nil {
		t.Fatalf("openRepoDB() error = %v", err)
	}
	defer func() { _ = repoDB.Close() }()
	stateDB, err := openStateDB(state, "personal")
	if err != nil {
		t.Fatalf("openStateDB() error = %v", err)
	}
	defer func() { _ = stateDB.Close() }()
	assertGooseVersion(t, stateDB, 2)

	records := []FileRecord{
		{Path: "dir/file", Kind: entryKindFile, SHA256: "sha-file", Mode: 0o644, Size: 4},
		{Path: "dir/child/file", Kind: entryKindFile, SHA256: "sha-child", Mode: 0o600, Size: 5},
		{Path: "keep", Kind: entryKindFile, SHA256: "sha-keep", Mode: 0o755, Size: 6},
	}
	if err := replaceRepoRecords(repoDB, records); err != nil {
		t.Fatalf("replaceRepoRecords() error = %v", err)
	}
	if err := replaceStateRecords(stateDB, records); err != nil {
		t.Fatalf("replaceStateRecords() error = %v", err)
	}
	if err := upsertTrackedDirs(repoDB, []TrackedDirRecord{{Path: "dir"}, {Path: "keepdir"}}); err != nil {
		t.Fatalf("upsertTrackedDirs() error = %v", err)
	}

	stateRecords, err := listStateRecords(stateDB)
	if err != nil {
		t.Fatalf("listStateRecords() error = %v", err)
	}
	assertStateRecords(t, stateRecords, []StateRecord{
		{Path: "dir/child/file", Kind: entryKindFile, SHA256: "sha-child", RepoSHA: "sha-child", Mode: 0o600, Size: 5},
		{Path: "dir/file", Kind: entryKindFile, SHA256: "sha-file", RepoSHA: "sha-file", Mode: 0o644, Size: 4},
		{Path: "keep", Kind: entryKindFile, SHA256: "sha-keep", RepoSHA: "sha-keep", Mode: 0o755, Size: 6},
	})

	if err := forgetRecords(repoDB, stateDB, []string{"dir"}); err != nil {
		t.Fatalf("forgetRecords() error = %v", err)
	}
	repoRecords, err := listRepoRecords(repoDB)
	if err != nil {
		t.Fatalf("listRepoRecords(after forget) error = %v", err)
	}
	assertFileRecords(t, repoRecords, []FileRecord{{Path: "keep", Kind: entryKindFile, SHA256: "sha-keep", Mode: 0o755, Size: 6}})
	stateRecords, err = listStateRecords(stateDB)
	if err != nil {
		t.Fatalf("listStateRecords(after forget) error = %v", err)
	}
	assertStateRecords(t, stateRecords, []StateRecord{{Path: "keep", Kind: entryKindFile, SHA256: "sha-keep", RepoSHA: "sha-keep", Mode: 0o755, Size: 6}})
	dirs, err := listTrackedDirs(repoDB)
	if err != nil {
		t.Fatalf("listTrackedDirs(after forget) error = %v", err)
	}
	assertTrackedDirs(t, dirs, []TrackedDirRecord{{Path: "keepdir"}})
}

func TestForgetRecordsMatchesPathsLiterally(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		forget string
		keep   string
	}{
		{name: "underscore", forget: ".config/a_b", keep: ".config/axb"},
		{name: "percent", forget: ".config/a%b", keep: ".config/a-long-b"},
		{name: "letter case", forget: ".config/Foo", keep: ".config/foo"},
		{name: "non-ASCII", forget: ".config/çağrı", keep: ".config/çağrı-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repoDB, err := openRepoDB(t.TempDir(), "personal")
			if err != nil {
				t.Fatalf("openRepoDB() error = %v", err)
			}
			defer func() { _ = repoDB.Close() }()
			stateDB, err := openStateDB(t.TempDir(), "personal")
			if err != nil {
				t.Fatalf("openStateDB() error = %v", err)
			}
			defer func() { _ = stateDB.Close() }()

			kept := FileRecord{Path: tt.keep + "/two", Kind: entryKindFile, SHA256: "sha-two", Mode: 0o644, Size: 2}
			records := []FileRecord{
				{Path: tt.forget + "/one", Kind: entryKindFile, SHA256: "sha-one", Mode: 0o644, Size: 1},
				kept,
			}
			if err := replaceRepoRecords(repoDB, records); err != nil {
				t.Fatalf("replaceRepoRecords() error = %v", err)
			}
			if err := replaceStateRecords(stateDB, records); err != nil {
				t.Fatalf("replaceStateRecords() error = %v", err)
			}
			if err := upsertTrackedDirs(repoDB, []TrackedDirRecord{{Path: tt.forget + "/sub"}, {Path: tt.keep + "/sub"}}); err != nil {
				t.Fatalf("upsertTrackedDirs() error = %v", err)
			}

			if err := forgetRecords(repoDB, stateDB, []string{tt.forget}); err != nil {
				t.Fatalf("forgetRecords() error = %v", err)
			}

			repoRecords, err := listRepoRecords(repoDB)
			if err != nil {
				t.Fatalf("listRepoRecords() error = %v", err)
			}
			assertFileRecords(t, repoRecords, []FileRecord{kept})
			stateRecords, err := listStateRecords(stateDB)
			if err != nil {
				t.Fatalf("listStateRecords() error = %v", err)
			}
			assertStateRecords(t, stateRecords, []StateRecord{{Path: kept.Path, Kind: entryKindFile, SHA256: "sha-two", RepoSHA: "sha-two", Mode: 0o644, Size: 2}})
			dirs, err := listTrackedDirs(repoDB)
			if err != nil {
				t.Fatalf("listTrackedDirs() error = %v", err)
			}
			assertTrackedDirs(t, dirs, []TrackedDirRecord{{Path: tt.keep + "/sub"}})
		})
	}
}

func TestUpsertStateRecordsRefreshesSelectedPaths(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	stateDB, err := openStateDB(state, "personal")
	if err != nil {
		t.Fatalf("openStateDB() error = %v", err)
	}
	defer func() { _ = stateDB.Close() }()

	initial := []FileRecord{
		{Path: "a", Kind: entryKindFile, SHA256: "sha-a", Mode: 0o644, Size: 1},
		{Path: "b", Kind: entryKindFile, SHA256: "sha-b", Mode: 0o755, Size: 2},
	}
	if err := replaceStateRecords(stateDB, initial); err != nil {
		t.Fatalf("replaceStateRecords() error = %v", err)
	}
	if err := upsertStateRecords(stateDB, []FileRecord{{Path: "a", Kind: entryKindFile, SHA256: "sha-a2", Mode: 0o600, Size: 3}}); err != nil {
		t.Fatalf("upsertStateRecords() error = %v", err)
	}

	stateRecords, err := listStateRecords(stateDB)
	if err != nil {
		t.Fatalf("listStateRecords() error = %v", err)
	}
	assertStateRecords(t, stateRecords, []StateRecord{
		{Path: "a", Kind: entryKindFile, SHA256: "sha-a2", RepoSHA: "sha-a2", Mode: 0o600, Size: 3},
		{Path: "b", Kind: entryKindFile, SHA256: "sha-b", RepoSHA: "sha-b", Mode: 0o755, Size: 2},
	})
}

func TestDBStoresSymlinkRecordsAndKindTransitions(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	state := t.TempDir()
	repoDB, err := openRepoDB(repo, "personal")
	if err != nil {
		t.Fatalf("openRepoDB() error = %v", err)
	}
	defer func() { _ = repoDB.Close() }()
	stateDB, err := openStateDB(state, "personal")
	if err != nil {
		t.Fatalf("openStateDB() error = %v", err)
	}
	defer func() { _ = stateDB.Close() }()

	link := symlinkRecord(".pi/agent/AGENTS.md", "../../.agents/AGENTS.md")
	file := testFileRecord(".zshrc", "shell\n")
	if err := upsertRepoRecords(repoDB, []FileRecord{link, file}); err != nil {
		t.Fatalf("upsertRepoRecords() error = %v", err)
	}
	if err := upsertStateRecords(stateDB, []FileRecord{link, file}); err != nil {
		t.Fatalf("upsertStateRecords() error = %v", err)
	}

	gotRepo, err := listRepoRecords(repoDB)
	if err != nil {
		t.Fatalf("listRepoRecords() error = %v", err)
	}
	assertFileRecords(t, gotRepo, []FileRecord{link, file})

	gotState, err := listStateRecords(stateDB)
	if err != nil {
		t.Fatalf("listStateRecords() error = %v", err)
	}
	assertStateRecords(t, gotState, []StateRecord{
		{
			Path:       link.Path,
			Kind:       entryKindSymlink,
			LinkTarget: link.LinkTarget,
			SHA256:     link.SHA256,
			RepoSHA:    link.SHA256,
			Mode:       0,
			Size:       link.Size,
		},
		{
			Path:    file.Path,
			Kind:    entryKindFile,
			SHA256:  file.SHA256,
			RepoSHA: file.SHA256,
			Mode:    file.Mode,
			Size:    file.Size,
		},
	})

	// Transition symlink -> regular file and regular file -> symlink via upsert.
	convertedFile := testFileRecord(link.Path, "regular now\n")
	convertedLink := symlinkRecord(file.Path, ".zshrc.target")
	if err := upsertRepoRecords(repoDB, []FileRecord{convertedFile, convertedLink}); err != nil {
		t.Fatalf("upsertRepoRecords(transition) error = %v", err)
	}
	if err := upsertStateRecords(stateDB, []FileRecord{convertedFile, convertedLink}); err != nil {
		t.Fatalf("upsertStateRecords(transition) error = %v", err)
	}

	gotRepo, err = listRepoRecords(repoDB)
	if err != nil {
		t.Fatalf("listRepoRecords(after transition) error = %v", err)
	}
	assertFileRecords(t, gotRepo, []FileRecord{convertedFile, convertedLink})
}

func TestOpenDBUpgradesPreviousSchemaVersionsWithExistingRows(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	state := t.TempDir()

	// Seed a repo DB at goose version 2 (before kind/link_target columns).
	seedRepoDB, err := openSQLite(repoDBPath(repo, "personal"))
	if err != nil {
		t.Fatalf("open seed repo db: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO meta (key, value) VALUES ('profile', 'personal')`,
		`CREATE TABLE files (path TEXT PRIMARY KEY, sha256 TEXT NOT NULL, mode INTEGER NOT NULL, size INTEGER NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE tracked_dirs (path TEXT PRIMARY KEY, updated_at TEXT NOT NULL)`,
		`CREATE TABLE dots_schema_migrations (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')))`,
		`INSERT INTO dots_schema_migrations (version_id, is_applied) VALUES (0, 1), (1, 1), (2, 1)`,
		`INSERT INTO files (path, sha256, mode, size, updated_at) VALUES ('.zshrc', 'sha-old', 420, 6, '2026-07-05T00:00:00Z')`,
	} {
		if _, err := seedRepoDB.Exec(stmt); err != nil {
			_ = seedRepoDB.Close()
			t.Fatalf("seed repo db %q: %v", stmt, err)
		}
	}
	if err := seedRepoDB.Close(); err != nil {
		t.Fatalf("close seed repo db: %v", err)
	}

	// Seed a state DB at goose version 1 (before kind/link_target columns).
	seedStateDB, err := openSQLite(stateDBPath(state, "personal"))
	if err != nil {
		t.Fatalf("open seed state db: %v", err)
	}
	for _, stmt := range []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO meta (key, value) VALUES ('profile', 'personal')`,
		`CREATE TABLE files (path TEXT PRIMARY KEY, sha256 TEXT NOT NULL, repo_sha256 TEXT NOT NULL, mode INTEGER NOT NULL, size INTEGER NOT NULL, applied_at TEXT NOT NULL)`,
		`CREATE TABLE dots_schema_migrations (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')))`,
		`INSERT INTO dots_schema_migrations (version_id, is_applied) VALUES (0, 1), (1, 1)`,
		`INSERT INTO files (path, sha256, repo_sha256, mode, size, applied_at) VALUES ('.zshrc', 'sha-old', 'sha-old', 420, 6, '2026-07-05T00:00:00Z')`,
	} {
		if _, err := seedStateDB.Exec(stmt); err != nil {
			_ = seedStateDB.Close()
			t.Fatalf("seed state db %q: %v", stmt, err)
		}
	}
	if err := seedStateDB.Close(); err != nil {
		t.Fatalf("close seed state db: %v", err)
	}

	repoDB, err := openRepoDB(repo, "personal")
	if err != nil {
		t.Fatalf("openRepoDB(upgrade) error = %v", err)
	}
	defer func() { _ = repoDB.Close() }()
	assertGooseVersion(t, repoDB, 3)

	repoRecords, err := listRepoRecords(repoDB)
	if err != nil {
		t.Fatalf("listRepoRecords(upgrade) error = %v", err)
	}
	assertFileRecords(t, repoRecords, []FileRecord{
		{Path: ".zshrc", Kind: entryKindFile, LinkTarget: "", SHA256: "sha-old", Mode: 0o644, Size: 6},
	})

	stateDB, err := openStateDB(state, "personal")
	if err != nil {
		t.Fatalf("openStateDB(upgrade) error = %v", err)
	}
	defer func() { _ = stateDB.Close() }()
	assertGooseVersion(t, stateDB, 2)

	stateRecords, err := listStateRecords(stateDB)
	if err != nil {
		t.Fatalf("listStateRecords(upgrade) error = %v", err)
	}
	assertStateRecords(t, stateRecords, []StateRecord{
		{Path: ".zshrc", Kind: entryKindFile, LinkTarget: "", SHA256: "sha-old", RepoSHA: "sha-old", Mode: 0o644, Size: 6},
	})
}

func TestOpenDBRejectsMismatchedProfileMetadata(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	if err := ensureRepoDB(repo, "personal"); err != nil {
		t.Fatalf("ensureRepoDB() error = %v", err)
	}
	setProfileMetadata(t, repoDBPath(repo, "personal"), "work")
	if db, err := openRepoDB(repo, "personal"); err == nil {
		_ = db.Close()
		t.Fatal("openRepoDB() error = nil, want profile mismatch")
	} else if !strings.Contains(err.Error(), `database belongs to profile "work", not "personal"`) {
		t.Fatalf("openRepoDB() error = %v, want profile mismatch", err)
	}

	state := t.TempDir()
	if err := ensureStateDB(state, "personal"); err != nil {
		t.Fatalf("ensureStateDB() error = %v", err)
	}
	setProfileMetadata(t, stateDBPath(state, "personal"), "work")
	if db, err := openStateDB(state, "personal"); err == nil {
		_ = db.Close()
		t.Fatal("openStateDB() error = nil, want profile mismatch")
	} else if !strings.Contains(err.Error(), `database belongs to profile "work", not "personal"`) {
		t.Fatalf("openStateDB() error = %v, want profile mismatch", err)
	}
}

func assertGooseVersion(t *testing.T, db *sql.DB, want int64) {
	t.Helper()

	var got int64
	if err := db.QueryRow(`SELECT MAX(version_id) FROM dots_schema_migrations`).Scan(&got); err != nil {
		t.Fatalf("read goose migration version: %v", err)
	}
	if got != want {
		t.Fatalf("goose migration version = %d, want %d", got, want)
	}
}

func setProfileMetadata(t *testing.T, path, profile string) {
	t.Helper()

	db, err := openSQLite(path)
	if err != nil {
		t.Fatalf("open sqlite database: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Fatalf("close sqlite database: %v", err)
		}
	}()

	if _, err := db.Exec(`UPDATE meta SET value = ? WHERE key = 'profile'`, profile); err != nil {
		t.Fatalf("update profile metadata: %v", err)
	}
}

func assertFileRecords(t *testing.T, got []FileRecord, want []FileRecord) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("record count = %d, want %d; records = %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("record[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func assertTrackedDirs(t *testing.T, got []TrackedDirRecord, want []TrackedDirRecord) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("tracked directory count = %d, want %d; dirs = %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tracked dir[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func assertStateRecords(t *testing.T, got []StateRecord, want []StateRecord) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("state record count = %d, want %d; records = %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("state record[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}
