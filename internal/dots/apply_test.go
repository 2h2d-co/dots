package dots

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestApplyAdoptsMatchingDestinationWithoutTouchingFile(t *testing.T) {
	t.Parallel()

	rt := newStatusTestRuntime(t)
	record := writeRepoTrackedFile(t, rt, ".ignore", "ignore\n")
	writeDestinationFile(t, rt, ".ignore", "ignore\n")
	destination := destinationPath(rt, ".ignore")
	originalTime := time.Date(2020, time.January, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(destination, originalTime, originalTime); err != nil {
		t.Fatalf("set destination timestamp: %v", err)
	}
	before, err := os.Stat(destination)
	if err != nil {
		t.Fatalf("stat destination before apply: %v", err)
	}
	populateStatusDatabases(t, rt, []FileRecord{record}, nil)

	var out bytes.Buffer
	if err := applyProfile(rt, applyOptions{}, &out); err != nil {
		t.Fatalf("applyProfile() error = %v", err)
	}

	after, err := os.Stat(destination)
	if err != nil {
		t.Fatalf("stat destination after apply: %v", err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("destination modtime = %s, want unchanged %s", after.ModTime(), before.ModTime())
	}
	if after.Mode().Perm() != before.Mode().Perm() || after.Size() != before.Size() {
		t.Fatalf("destination metadata = mode %o size %d, want mode %o size %d", after.Mode().Perm(), after.Size(), before.Mode().Perm(), before.Size())
	}
	if !strings.Contains(out.String(), "copied 0 file(s), left 1 matching file(s) untouched") {
		t.Fatalf("apply output = %q, want matching-file skip summary", out.String())
	}

	stateDB, err := openStateDB(rt.StateDir, rt.Profile)
	if err != nil {
		t.Fatalf("openStateDB() error = %v", err)
	}
	stateRecords, err := listStateRecords(stateDB)
	if err != nil {
		t.Fatalf("listStateRecords() error = %v", errors.Join(err, stateDB.Close()))
	}
	if err := stateDB.Close(); err != nil {
		t.Fatalf("close state database: %v", err)
	}
	assertStateRecords(t, stateRecords, []StateRecord{{
		Path:    record.Path,
		Kind:    entryKindFile,
		SHA256:  record.SHA256,
		RepoSHA: record.SHA256,
		Mode:    record.Mode,
		Size:    record.Size,
	}})
}

func TestApplyUsesRecordedModeWhenRepoPermissionsDifferAcrossClone(t *testing.T) {
	t.Parallel()

	rt := newStatusTestRuntime(t)
	secretRecord := testFileRecordWithMode(".config/npm/npmrc", "registry=https://registry.npmjs.org/\n", 0o600)
	regularRecord := testFileRecordWithMode(".zshrc", "shell\n", 0o644)
	writeUnitFile(t, repoFilePath(rt, secretRecord.Path), "registry=https://registry.npmjs.org/\n", 0o664)
	writeUnitFile(t, repoFilePath(rt, regularRecord.Path), "shell\n", 0o664)
	populateStatusDatabases(t, rt, []FileRecord{secretRecord, regularRecord}, nil)

	var out bytes.Buffer
	if err := applyProfile(rt, applyOptions{}, &out); err != nil {
		t.Fatalf("applyProfile() error = %v, output = %q", err, out.String())
	}

	secretInfo, err := os.Stat(destinationPath(rt, secretRecord.Path))
	if err != nil {
		t.Fatalf("stat applied secret file: %v", err)
	}
	if secretInfo.Mode().Perm() != 0o600 {
		t.Fatalf("applied secret mode = %o, want 600", secretInfo.Mode().Perm())
	}
	regularInfo, err := os.Stat(destinationPath(rt, regularRecord.Path))
	if err != nil {
		t.Fatalf("stat applied regular file: %v", err)
	}
	if regularInfo.Mode().Perm() != 0o644 {
		t.Fatalf("applied regular mode = %o, want 644", regularInfo.Mode().Perm())
	}

	report, _, err := analyzeStatus(rt)
	if err != nil {
		t.Fatalf("analyzeStatus() after apply error = %v", err)
	}
	if report.dirty() {
		t.Fatalf("status after apply should be clean: %+v", report)
	}

	// Destination permission drift is still detected, repaired by apply --force,
	// and syncable via sync.
	chmodUnitFile(t, destinationPath(rt, secretRecord.Path), 0o644)
	report, _, err = analyzeStatus(rt)
	if err != nil {
		t.Fatalf("analyzeStatus() after destination chmod error = %v", err)
	}
	assertStatusItem(t, report.Home, kindHomeChanged, secretRecord.Path)

	out.Reset()
	if err := applyProfile(rt, applyOptions{Force: true}, &out); err != nil {
		t.Fatalf("applyProfile(--force) error = %v, output = %q", err, out.String())
	}
	repairedInfo, err := os.Stat(destinationPath(rt, secretRecord.Path))
	if err != nil {
		t.Fatalf("stat repaired destination file: %v", err)
	}
	if repairedInfo.Mode().Perm() != 0o600 {
		t.Fatalf("repaired destination mode = %o, want 600", repairedInfo.Mode().Perm())
	}

	// Changing destination mode again and running sync records the new destination mode.
	chmodUnitFile(t, destinationPath(rt, secretRecord.Path), 0o644)
	out.Reset()
	if err := syncProfile(rt, syncOptions{}, &out); err != nil {
		t.Fatalf("syncProfile() error = %v, output = %q", err, out.String())
	}
	report, _, err = analyzeStatus(rt)
	if err != nil {
		t.Fatalf("analyzeStatus() after sync error = %v", err)
	}
	if report.dirty() {
		t.Fatalf("status after sync should be clean: %+v", report)
	}
}

func TestApplyHandlesSymlinksAndTypeTransitionsWithBackup(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("symlink setup is not portable on Windows")
	}

	rt := newStatusTestRuntime(t)
	linkRecord := writeRepoTrackedSymlink(t, rt, ".pi/agent/AGENTS.md", "../../.agents/AGENTS.md")
	fileRecordEntry := writeRepoTrackedFile(t, rt, ".pi/agent/config", "regular content\n")

	// Start with type conflicts at destination (regular file where symlink belongs, symlink where regular file belongs).
	writeDestinationFile(t, rt, linkRecord.Path, "local file\n")
	createUnitSymlink(t, "/local/target", destinationPath(rt, fileRecordEntry.Path))
	populateStatusDatabases(t, rt, []FileRecord{linkRecord, fileRecordEntry}, nil)

	var out bytes.Buffer
	err := applyProfile(rt, applyOptions{}, &out)
	var exitErr ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 1 || !exitErr.Silent {
		t.Fatalf("plain apply on type conflict error = %v, want silent exit 1", err)
	}

	out.Reset()
	if err := applyProfile(rt, applyOptions{Force: true}, &out); err != nil {
		t.Fatalf("applyProfile(--force) error = %v, output = %q", err, out.String())
	}
	if !strings.Contains(out.String(), "Backups written to:") {
		t.Fatalf("apply --force output missing backup line: %q", out.String())
	}

	gotTarget, err := os.Readlink(destinationPath(rt, linkRecord.Path))
	if err != nil {
		t.Fatalf("readlink applied symlink: %v", err)
	}
	if gotTarget != "../../.agents/AGENTS.md" {
		t.Fatalf("applied symlink target = %q, want ../../.agents/AGENTS.md", gotTarget)
	}
	assertFileContent(t, destinationPath(rt, fileRecordEntry.Path), "regular content\n")

	// Verify both displaced destination entries (regular file AND symlink) were backed up safely.
	sets, err := os.ReadDir(filepath.Join(rt.StateDir, "backups", rt.Profile))
	if err != nil || len(sets) != 1 {
		t.Fatalf("read backup sets: entries=%v err=%v", sets, err)
	}
	setRoot := filepath.Join(rt.StateDir, "backups", rt.Profile, sets[0].Name(), backupOriginHome)
	fileBackup := filepath.Join(setRoot, base64.RawURLEncoding.EncodeToString([]byte(linkRecord.Path)), backupPayload)
	assertFileContent(t, fileBackup, "local file\n")
	symlinkBackup := filepath.Join(setRoot, base64.RawURLEncoding.EncodeToString([]byte(fileRecordEntry.Path)), backupPayload)
	backedTarget, err := os.Readlink(symlinkBackup)
	if err != nil {
		t.Fatalf("readlink backed up symlink: %v", err)
	}
	if backedTarget != "/local/target" {
		t.Fatalf("backed up symlink target = %q, want /local/target", backedTarget)
	}

	report, _, err := analyzeStatus(rt)
	if err != nil {
		t.Fatalf("analyzeStatus() after forced apply error = %v", err)
	}
	if report.dirty() {
		t.Fatalf("status after forced apply should be clean: %+v", report)
	}
}
