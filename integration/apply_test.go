//go:build integration

// Package integration contains end-to-end tests for dots.
package integration

import (
	"os"
	"path/filepath"
	"testing"
)

func TestApplyPreflightReportsDestinationTypeConflict(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	fileA := filepath.Join(env.home, ".config", "types", "a")
	fileB := filepath.Join(env.home, ".config", "types", "b")
	writeFile(t, fileA, "a old\n", 0o644)
	writeFile(t, fileB, "b old\n", 0o644)
	env.requireRun("init", env.repo, "--profile", "personal")
	env.requireRun("add", filepath.Join(env.home, ".config", "types"))
	env.requireRun("apply")

	writeFile(t, filepath.Join(env.repo, "personal", ".config", "types", "a"), "a new\n", 0o644)
	writeFile(t, filepath.Join(env.repo, "personal", ".config", "types", "b"), "b new\n", 0o644)
	env.requireRun("reindex")
	if err := os.Remove(fileB); err != nil {
		t.Fatalf("remove destination file: %v", err)
	}
	if err := os.MkdirAll(fileB, 0o750); err != nil {
		t.Fatalf("create destination type conflict: %v", err)
	}

	result := env.run("apply")
	assertExitCode(t, result, 1)
	assertContains(t, result.stdout, "destination is not a regular file or symlink: .config/types/b")
	assertContains(t, result.stdout, "Apply aborted: destination conflicts found.")
	assertFileContent(t, fileA, "a old\n")
}

func TestLifecycle(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	writeFile(t, filepath.Join(env.home, ".zshrc"), "hello\n", 0o644)
	writeFile(t, filepath.Join(env.home, ".config", "app", "keep"), "keep\n", 0o755)
	writeFile(t, filepath.Join(env.home, ".config", "app", "ignored"), "ignored\n", 0o644)
	writeFile(t, filepath.Join(env.home, ".config", "app", ".dotsignore"), "ignored\n", 0o644)

	result := env.runWithEnv(map[string]string{"DOTS_PROFILE": "personal"}, "init", env.repo)
	assertExitCode(t, result, 0)
	assertFileExists(t, filepath.Join(env.config, "dots", "config.toml"))
	assertFileExists(t, filepath.Join(env.repo, "personal.db"))
	assertFileExists(t, filepath.Join(env.state, "dots", "personal.db"))

	env.requireRun("add", filepath.Join(env.home, ".config", "app"))
	env.requireRun("add", filepath.Join(env.home, ".zshrc"))
	assertFileExists(t, filepath.Join(env.repo, "personal", ".config", "app", ".dotsignore"))
	assertFileExists(t, filepath.Join(env.repo, "personal", ".config", "app", "keep"))
	assertFileMissing(t, filepath.Join(env.repo, "personal", ".config", "app", "ignored"))

	result = env.requireRun("list")
	assertContains(t, result.stdout, ".config/app/.dotsignore")
	assertContains(t, result.stdout, ".config/app/keep")
	assertContains(t, result.stdout, ".zshrc")
	assertNotContains(t, result.stdout, "ignored")

	result = env.requireRun("status")
	assertContains(t, result.stdout, "Status: clean")
	assertContains(t, result.stdout, "Repo index: current")

	result = env.requireRun("apply", "--dry-run")
	assertContains(t, result.stdout, "Apply plan (dry run; no files changed):")
	assertContains(t, result.stdout, "Status: clean")

	env.requireRun("apply")
	result = env.requireRun("status")
	assertContains(t, result.stdout, "Status: clean")

	writeFile(t, filepath.Join(env.repo, "personal", ".zshrc"), "repo update\n", 0o644)
	result = env.run("status")
	assertExitCode(t, result, 1)
	assertContains(t, result.stdout, "Repo drift:")
	assertContains(t, result.stdout, "profile file changed: .zshrc")

	env.requireRun("reindex")
	result = env.run("status")
	assertExitCode(t, result, 1)
	assertContains(t, result.stdout, "will update: .zshrc")
	env.requireRun("apply")
	assertFileContent(t, filepath.Join(env.home, ".zshrc"), "repo update\n")

	writeFile(t, filepath.Join(env.repo, "personal", ".zshrc"), "forced repo update\n", 0o644)
	env.requireRun("reindex")
	writeFile(t, filepath.Join(env.home, ".zshrc"), "user edit\n", 0o644)
	result = env.run("apply")
	assertExitCode(t, result, 1)
	assertContains(t, result.stdout, "Conflicts:")
	assertContains(t, result.stdout, "destination and profile diverged since last apply: .zshrc")
	assertFileContent(t, filepath.Join(env.home, ".zshrc"), "user edit\n")

	result = env.requireRun("apply", "--force")
	assertContains(t, result.stdout, "Backups written to:")
	assertFileContent(t, filepath.Join(env.home, ".zshrc"), "forced repo update\n")
	assertBackupContains(t, filepath.Join(env.state, "dots", "backups", "personal"), filepath.Join(".zshrc"), "user edit\n")

	env.requireRun("forget", ".config/app/keep")
	result = env.requireRun("list")
	assertNotContains(t, result.stdout, ".config/app/keep")
	assertFileMissing(t, filepath.Join(env.repo, "personal", ".config", "app", "keep"))
	assertFileExists(t, filepath.Join(env.home, ".config", "app", "keep"))
}

func TestApplyPreflightPreventsPartialApply(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	writeFile(t, filepath.Join(env.home, ".config", "two", "a"), "a old\n", 0o644)
	writeFile(t, filepath.Join(env.home, ".config", "two", "b"), "b old\n", 0o644)
	env.requireRun("init", env.repo, "--profile", "personal")
	env.requireRun("add", filepath.Join(env.home, ".config", "two"))
	env.requireRun("apply")

	writeFile(t, filepath.Join(env.repo, "personal", ".config", "two", "a"), "a new\n", 0o644)
	writeFile(t, filepath.Join(env.repo, "personal", ".config", "two", "b"), "b new\n", 0o644)
	env.requireRun("reindex")
	writeFile(t, filepath.Join(env.home, ".config", "two", "b"), "b user\n", 0o644)

	result := env.run("apply")
	assertExitCode(t, result, 1)
	assertContains(t, result.stdout, "destination and profile diverged since last apply: .config/two/b")
	assertFileContent(t, filepath.Join(env.home, ".config", "two", "a"), "a old\n")
	assertFileContent(t, filepath.Join(env.home, ".config", "two", "b"), "b user\n")
}

func TestClonePermissionDriftDoesNotBlockApplyOrDoctor(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	secretHome := filepath.Join(env.home, ".config", "gh", "config.yml")
	regularHome := filepath.Join(env.home, ".zshrc")
	execHome := filepath.Join(env.home, ".local", "bin", "helper")
	writeFile(t, secretHome, "git_protocol: ssh\n", 0o600)
	writeFile(t, regularHome, "export EDITOR=nvim\n", 0o644)
	writeFile(t, execHome, "#!/bin/sh\necho ok\n", 0o755)

	env.requireRun("init", env.repo, "--profile", "personal")
	env.requireRun("add", secretHome)
	env.requireRun("add", regularHome)
	env.requireRun("add", execHome)

	// Simulate cloning the repository on a host with umask 0002 where Git only
	// preserves executable vs non-executable file modes.
	secretRepo := filepath.Join(env.repo, "personal", ".config", "gh", "config.yml")
	regularRepo := filepath.Join(env.repo, "personal", ".zshrc")
	execRepo := filepath.Join(env.repo, "personal", ".local", "bin", "helper")
	chmodFile(t, secretRepo, 0o664)
	chmodFile(t, regularRepo, 0o664)
	chmodFile(t, execRepo, 0o775)

	result := env.requireRun("status")
	assertContains(t, result.stdout, "Status: clean")
	result = env.requireRun("doctor")
	assertContains(t, result.stdout, "Doctor: all checked profiles are clean")

	// Simulate applying onto a fresh home directory.
	for _, dst := range []string{secretHome, regularHome, execHome} {
		if err := os.Remove(dst); err != nil {
			t.Fatalf("remove destination %s: %v", dst, err)
		}
	}
	if err := os.Remove(filepath.Join(env.state, "dots", "personal.db")); err != nil {
		t.Fatalf("remove state db: %v", err)
	}

	result = env.requireRun("apply", "--dry-run")
	assertNotContains(t, result.stdout, "Repo drift:")
	assertContains(t, result.stdout, "will create: .config/gh/config.yml")

	env.requireRun("apply")
	for path, wantMode := range map[string]os.FileMode{
		secretHome:  0o600,
		regularHome: 0o644,
		execHome:    0o755,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat applied destination %s: %v", path, err)
		}
		if info.Mode().Perm() != wantMode {
			t.Fatalf("applied mode for %s = %o, want %o", path, info.Mode().Perm(), wantMode)
		}
	}

	result = env.requireRun("doctor")
	assertContains(t, result.stdout, "Doctor: all checked profiles are clean")

	// Executable-bit change in the repo still triggers repo drift.
	chmodFile(t, regularRepo, 0o755)
	result = env.run("status")
	assertExitCode(t, result, 1)
	assertContains(t, result.stdout, "profile file changed: .zshrc")
}
