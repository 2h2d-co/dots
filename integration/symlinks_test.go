//go:build integration

// Package integration contains end-to-end tests for dots.
package integration

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSymlinkFullLifecycle(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("symlink lifecycle is only covered on Unix-like targets")
	}

	env := newTestEnv(t)
	env.requireRun("init", env.repo, "--profile", "personal")

	// Set up realistic ~/.agents + ~/.pi/agent symlinks (relative, absolute, dangling, directory symlink).
	agentsFile := filepath.Join(env.home, ".agents", "AGENTS.md")
	astGrepRef := filepath.Join(env.home, ".agents", "references", "ast-grep.md")
	skillFile := filepath.Join(env.home, ".agents", "skills", "nested", "SKILL.md")
	writeFile(t, agentsFile, "# Global Agents\n", 0o644)
	writeFile(t, astGrepRef, "# ast-grep\n", 0o644)
	writeFile(t, skillFile, "# skill\n", 0o644)

	piRoot := filepath.Join(env.home, ".pi", "agent")
	writeFile(t, filepath.Join(piRoot, ".dotsignore"), "ignored.link\n", 0o644)
	writeFile(t, filepath.Join(piRoot, "settings.json"), "{\"ok\":true}\n", 0o644)
	createSymlink(t, "../../.agents/AGENTS.md", filepath.Join(piRoot, "AGENTS.md"))
	createSymlink(t, astGrepRef, filepath.Join(piRoot, "references", "ast-grep.md"))
	createSymlink(t, "../../.agents/skills", filepath.Join(piRoot, "skills"))
	createSymlink(t, "../../.agents/ignored.md", filepath.Join(piRoot, "ignored.link"))

	// Standalone symlink (dangling target) added directly.
	danglingHome := filepath.Join(env.home, ".dangling-link")
	createSymlink(t, "/nonexistent/target/path", danglingHome)

	// 1. add --dry-run (individual symlink and directory root containing symlinks).
	drySingle := env.requireRun("add", "--dry-run", danglingHome)
	assertContains(t, drySingle.stdout, ".dangling-link -> /nonexistent/target/path")
	assertFileMissing(t, filepath.Join(env.repo, "personal", ".dangling-link"))

	dryDir := env.requireRun("add", "--dry-run", piRoot)
	assertContains(t, dryDir.stdout, ".pi/agent/AGENTS.md -> ../../.agents/AGENTS.md")
	assertContains(t, dryDir.stdout, ".pi/agent/skills -> ../../.agents/skills")
	assertNotContains(t, dryDir.stdout, "SKILL.md")
	assertNotContains(t, dryDir.stdout, "ignored.link")

	// 2. add (individual + directory root).
	env.requireRun("add", danglingHome)
	env.requireRun("add", piRoot)

	assertSymlinkTarget(t, filepath.Join(env.repo, "personal", ".dangling-link"), "/nonexistent/target/path")
	assertSymlinkTarget(t, filepath.Join(env.repo, "personal", ".pi", "agent", "AGENTS.md"), "../../.agents/AGENTS.md")
	assertSymlinkTarget(t, filepath.Join(env.repo, "personal", ".pi", "agent", "references", "ast-grep.md"), astGrepRef)
	assertSymlinkTarget(t, filepath.Join(env.repo, "personal", ".pi", "agent", "skills"), "../../.agents/skills")
	assertFileMissing(t, filepath.Join(env.repo, "personal", ".pi", "agent", "ignored.link"))
	assertFileMissing(t, filepath.Join(env.repo, "personal", ".pi", "agent", "skills", "nested", "SKILL.md"))

	// 3. list, status, doctor.
	listResult := env.requireRun("list")
	assertContains(t, listResult.stdout, ".dangling-link")
	assertContains(t, listResult.stdout, ".pi/agent/AGENTS.md")
	assertContains(t, listResult.stdout, ".pi/agent/references/ast-grep.md")
	assertContains(t, listResult.stdout, ".pi/agent/skills")
	assertNotContains(t, listResult.stdout, "SKILL.md")

	statusResult := env.requireRun("status")
	assertContains(t, statusResult.stdout, "Status: clean")
	doctorResult := env.requireRun("doctor")
	assertContains(t, doctorResult.stdout, "Doctor: all checked profiles are clean")

	// 4. apply --dry-run and clean apply after deleting symlinks in $HOME.
	for _, p := range []string{
		danglingHome,
		filepath.Join(piRoot, "AGENTS.md"),
		filepath.Join(piRoot, "references", "ast-grep.md"),
		filepath.Join(piRoot, "skills"),
	} {
		if err := os.Remove(p); err != nil {
			t.Fatalf("remove home symlink %s: %v", p, err)
		}
	}

	diffCreate := env.run("diff")
	assertExitCode(t, diffCreate, 1)
	assertContains(t, diffCreate.stdout, "diff --git a/.pi/agent/AGENTS.md b/.pi/agent/AGENTS.md")
	assertContains(t, diffCreate.stdout, "new file mode 120000")
	assertContains(t, diffCreate.stdout, "+../../.agents/AGENTS.md")

	applyDry := env.requireRun("apply", "--dry-run")
	assertContains(t, applyDry.stdout, "will create: .pi/agent/AGENTS.md")
	assertFileMissing(t, filepath.Join(piRoot, "AGENTS.md"))

	env.requireRun("apply")
	assertSymlinkTarget(t, danglingHome, "/nonexistent/target/path")
	assertSymlinkTarget(t, filepath.Join(piRoot, "AGENTS.md"), "../../.agents/AGENTS.md")
	assertSymlinkTarget(t, filepath.Join(piRoot, "references", "ast-grep.md"), astGrepRef)
	assertSymlinkTarget(t, filepath.Join(piRoot, "skills"), "../../.agents/skills")
	assertFileContent(t, agentsFile, "# Global Agents\n")

	statusResult = env.requireRun("status")
	assertContains(t, statusResult.stdout, "Status: clean")

	// 5. Home symlink target edit + new symlink under tracked root -> diff --sync, sync --dry-run, sync.
	if err := os.Remove(filepath.Join(piRoot, "AGENTS.md")); err != nil {
		t.Fatalf("remove home AGENTS.md symlink: %v", err)
	}
	createSymlink(t, "../../.agents/AGENTS-v2.md", filepath.Join(piRoot, "AGENTS.md"))
	createSymlink(t, "../../.agents/references/web-research.md", filepath.Join(piRoot, "references", "web-research.md"))

	diffSync := env.run("diff", "--sync")
	assertExitCode(t, diffSync, 1)
	assertContains(t, diffSync.stdout, "diff --git a/.pi/agent/AGENTS.md b/.pi/agent/AGENTS.md")
	assertContains(t, diffSync.stdout, " 120000\n")
	assertContains(t, diffSync.stdout, "-../../.agents/AGENTS.md")
	assertContains(t, diffSync.stdout, "+../../.agents/AGENTS-v2.md")
	assertContains(t, diffSync.stdout, "diff --git a/.pi/agent/references/web-research.md b/.pi/agent/references/web-research.md")
	assertContains(t, diffSync.stdout, "new file mode 120000")

	syncDry := env.requireRun("sync", "--dry-run")
	assertContains(t, syncDry.stdout, "Files to update in repo:")
	assertContains(t, syncDry.stdout, "  .pi/agent/AGENTS.md")
	assertContains(t, syncDry.stdout, "Files to add to repo:")
	assertContains(t, syncDry.stdout, "  .pi/agent/references/web-research.md")

	env.requireRun("sync")
	assertSymlinkTarget(t, filepath.Join(env.repo, "personal", ".pi", "agent", "AGENTS.md"), "../../.agents/AGENTS-v2.md")
	assertSymlinkTarget(t, filepath.Join(env.repo, "personal", ".pi", "agent", "references", "web-research.md"), "../../.agents/references/web-research.md")
	statusResult = env.requireRun("status")
	assertContains(t, statusResult.stdout, "Status: clean")

	// 6. Repo symlink edit -> status detects repo drift -> reindex accepts it -> apply updates $HOME.
	repoAgentsLink := filepath.Join(env.repo, "personal", ".pi", "agent", "AGENTS.md")
	if err := os.Remove(repoAgentsLink); err != nil {
		t.Fatalf("remove repo AGENTS.md symlink: %v", err)
	}
	createSymlink(t, "../../.agents/AGENTS-v3.md", repoAgentsLink)

	repoDrift := env.run("status")
	assertExitCode(t, repoDrift, 1)
	assertContains(t, repoDrift.stdout, "profile file changed: .pi/agent/AGENTS.md")

	env.requireRun("reindex")
	env.requireRun("apply")
	assertSymlinkTarget(t, filepath.Join(piRoot, "AGENTS.md"), "../../.agents/AGENTS-v3.md")
	statusResult = env.requireRun("status")
	assertContains(t, statusResult.stdout, "Status: clean")

	// 7. forget by absolute path to a symlink forgets the symlink itself without dereferencing or deleting $HOME.
	env.requireRun("forget", filepath.Join(piRoot, "AGENTS.md"))
	listResult = env.requireRun("list")
	assertNotContains(t, listResult.stdout, ".pi/agent/AGENTS.md")
	assertFileMissing(t, repoAgentsLink)
	assertSymlinkTarget(t, filepath.Join(piRoot, "AGENTS.md"), "../../.agents/AGENTS-v3.md")
	assertFileContent(t, agentsFile, "# Global Agents\n")
}

func TestSymlinkTypeConflictsAndForceBackups(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("symlink conflict behavior is only covered on Unix-like targets")
	}

	env := newTestEnv(t)
	env.requireRun("init", env.repo, "--profile", "personal")

	// Track one regular file and one symlink.
	fileHome := filepath.Join(env.home, ".file-to-link")
	linkHome := filepath.Join(env.home, ".link-to-file")
	writeFile(t, fileHome, "regular v1\n", 0o644)
	createSymlink(t, "target-v1", linkHome)
	env.requireRun("add", fileHome)
	env.requireRun("add", linkHome)

	// Diverge both sides: update repo and reindex, then replace types in $HOME.
	writeFile(t, filepath.Join(env.repo, "personal", ".file-to-link"), "regular repo v2\n", 0o644)
	if err := os.Remove(filepath.Join(env.repo, "personal", ".link-to-file")); err != nil {
		t.Fatalf("remove repo symlink: %v", err)
	}
	createSymlink(t, "target-repo-v2", filepath.Join(env.repo, "personal", ".link-to-file"))
	env.requireRun("reindex")

	if err := os.Remove(fileHome); err != nil {
		t.Fatalf("remove home file: %v", err)
	}
	createSymlink(t, "home-symlink-v2", fileHome)
	if err := os.Remove(linkHome); err != nil {
		t.Fatalf("remove home symlink: %v", err)
	}
	writeFile(t, linkHome, "home regular v2\n", 0o644)

	// Diff shows explicit mode transitions (120000 <-> 100644).
	applyDiff := env.run("diff")
	assertExitCode(t, applyDiff, 1)
	assertContains(t, applyDiff.stdout, "diff --git a/.file-to-link b/.file-to-link\nold mode 120000\nnew mode 100644\n")
	assertContains(t, applyDiff.stdout, "diff --git a/.link-to-file b/.link-to-file\nold mode 100644\nnew mode 120000\n")

	syncDiff := env.run("diff", "--sync")
	assertExitCode(t, syncDiff, 1)
	assertContains(t, syncDiff.stdout, "diff --git a/.file-to-link b/.file-to-link\nold mode 100644\nnew mode 120000\n")
	assertContains(t, syncDiff.stdout, "diff --git a/.link-to-file b/.link-to-file\nold mode 120000\nnew mode 100644\n")

	// Plain apply refuses without modifying either destination.
	plainApply := env.run("apply")
	assertExitCode(t, plainApply, 1)
	assertContains(t, plainApply.stdout, "Apply aborted: destination conflicts found.")
	assertSymlinkTarget(t, fileHome, "home-symlink-v2")
	assertFileContent(t, linkHome, "home regular v2\n")

	// Plain sync refuses without modifying either repo entry.
	plainSync := env.run("sync")
	assertExitCode(t, plainSync, 1)
	assertContains(t, plainSync.stdout, "Sync aborted: destination conflicts found.")
	assertFileContent(t, filepath.Join(env.repo, "personal", ".file-to-link"), "regular repo v2\n")
	assertSymlinkTarget(t, filepath.Join(env.repo, "personal", ".link-to-file"), "target-repo-v2")

	// Forced apply on .file-to-link backs up the displaced symlink and installs the regular file.
	forceApply := env.requireRun("apply", "--force", ".file-to-link")
	assertContains(t, forceApply.stdout, "Backups written to:")
	assertFileContent(t, fileHome, "regular repo v2\n")
	assertBackupSymlinkOrigin(t, filepath.Join(env.state, "dots", "backups", "personal"), "home", ".file-to-link", "home-symlink-v2")

	// Forced sync on .link-to-file backs up the displaced repo symlink and takes the home regular file.
	forceSync := env.requireRun("sync", "--force", ".link-to-file")
	assertContains(t, forceSync.stdout, "Backups written to:")
	assertFileContent(t, filepath.Join(env.repo, "personal", ".link-to-file"), "home regular v2\n")
	assertBackupSymlinkOrigin(t, filepath.Join(env.state, "dots", "backups", "personal"), "repo", ".link-to-file", "target-repo-v2")

	statusResult := env.requireRun("status")
	assertContains(t, statusResult.stdout, "Status: clean")
}

func TestSymlinkSecretSafetyAndBoundaries(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("symlink safety checks are only covered on Unix-like targets")
	}

	env := newTestEnv(t)
	env.repo = filepath.Join(env.home, "dotfiles")
	env.requireRun("init", env.repo, "--profile", "personal")

	// 1. Symlink pointing to a file containing secrets must succeed without scanning the target file.
	genericSecret := strings.Join([]string{"a1b2c3d4", "e5f6g7h8", "i9j0klmn", "opqrstuv", "wx12"}, "")
	secretTarget := filepath.Join(env.home, ".private-secret")
	writeFile(t, secretTarget, "api"+"_key="+genericSecret+"\n", 0o600)
	linkToSecret := filepath.Join(env.home, ".link-to-secret")
	createSymlink(t, ".private-secret", linkToSecret)

	env.requireRun("add", linkToSecret)
	assertSymlinkTarget(t, filepath.Join(env.repo, "personal", ".link-to-secret"), ".private-secret")

	// 2. Symlink whose target string itself embeds a secret must be blocked without leaking.
	npmSecret := "npm_" + genericSecret
	badLink := filepath.Join(env.home, ".bad-secret-link")
	createSymlink(t, "/tmp/token="+npmSecret, badLink)

	blocked := env.run("add", badLink)
	assertExitCode(t, blocked, 1)
	assertContains(t, blocked.stderr, "secret scan blocked")
	assertNotContains(t, blocked.stdout, npmSecret)
	assertNotContains(t, blocked.stderr, npmSecret)
	assertFileMissing(t, filepath.Join(env.repo, "personal", ".bad-secret-link"))

	// 3. Symlink inside configured dots repo pointing to $HOME must be refused.
	repoLink := filepath.Join(env.repo, "personal", ".repo-link")
	createSymlink(t, secretTarget, repoLink)
	repoBlocked := env.run("add", repoLink)
	assertExitCode(t, repoBlocked, 1)
	assertContains(t, repoBlocked.stderr, "refusing to add paths from the dots repo")

	// 4. Symlink outside $HOME pointing into $HOME must be refused.
	outsideLink := filepath.Join(filepath.Dir(env.home), "outside-link")
	createSymlink(t, secretTarget, outsideLink)
	outsideBlocked := env.run("add", outsideLink)
	assertExitCode(t, outsideBlocked, 1)
	assertContains(t, outsideBlocked.stderr, "outside home directory")
}
