package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nicksenap/grove/internal/gitops"
)

func TestResetNotFound(t *testing.T) {
	env := setupTestEnv(t)

	_, err := env.svc.Reset("nonexistent", false)
	if err == nil {
		t.Error("expected error")
	}
}

func TestResetAlreadyOnBranch(t *testing.T) {
	env := setupTestEnv(t)
	env.createRepoWithRemote("api")
	env.createWorkspace("reset-home", "feat/reset-home", []string{"api"})

	if _, err := env.svc.Reset("reset-home", false); err != nil {
		t.Fatalf("reset: %v", err)
	}

	wt := filepath.Join(env.wsDir, "reset-home", "api")
	branch, err := gitops.CurrentBranch(wt)
	if err != nil {
		t.Fatalf("current branch: %v", err)
	}
	if branch != "feat/reset-home" {
		t.Errorf("branch: got %q, want feat/reset-home", branch)
	}
}

func TestResetSwitchesAndSyncs(t *testing.T) {
	env := setupTestEnv(t)
	repo := env.createRepoWithRemote("api")
	env.createWorkspace("reset-ws", "feat/reset", []string{"api"})
	wt := filepath.Join(env.wsDir, "reset-ws", "api")

	env.run(wt, "git", "switch", "-q", "-c", "feat/wander")

	os.WriteFile(filepath.Join(repo, "upstream.txt"), []byte("new"), 0o644)
	env.run(repo, "git", "add", ".")
	env.run(repo, "git", "commit", "-q", "-m", "upstream change")
	env.run(repo, "git", "push", "-q", "origin", "HEAD")

	result, err := env.svc.Reset("reset-ws", false)
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if !slices.Equal(result.Ready, []string{"api"}) {
		t.Errorf("expected api to be ready after rebase, got %+v", result)
	}

	branch, err := gitops.CurrentBranch(wt)
	if err != nil {
		t.Fatalf("current branch: %v", err)
	}
	if branch != "feat/reset" {
		t.Errorf("branch: got %q, want feat/reset", branch)
	}
	if _, err := os.Stat(filepath.Join(wt, "upstream.txt")); os.IsNotExist(err) {
		t.Error("upstream change should be rebased into worktree")
	}
}

func TestResetSkipsDirtyWanderer(t *testing.T) {
	env := setupTestEnv(t)
	env.createRepoWithRemote("api")
	env.createWorkspace("reset-dirty", "feat/reset-dirty", []string{"api"})
	wt := filepath.Join(env.wsDir, "reset-dirty", "api")

	env.run(wt, "git", "switch", "-q", "-c", "feat/wander")
	os.WriteFile(filepath.Join(wt, "dirt.txt"), []byte("uncommitted"), 0o644)

	result, err := env.svc.Reset("reset-dirty", false)
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if !slices.Equal(result.Skipped, []string{"api"}) || len(result.Ready)+len(result.Failed) != 0 {
		t.Errorf("expected only a dirty skip, got %+v", result)
	}

	branch, err := gitops.CurrentBranch(wt)
	if err != nil {
		t.Fatalf("current branch: %v", err)
	}
	if branch != "feat/wander" {
		t.Errorf("branch: got %q, want feat/wander (dirty skip)", branch)
	}
}

func TestResetDiscardSwitchesDirtyWanderer(t *testing.T) {
	env := setupTestEnv(t)
	env.createRepoWithRemote("api")
	env.createWorkspace("reset-discard", "feat/reset-discard", []string{"api"})
	wt := filepath.Join(env.wsDir, "reset-discard", "api")

	env.run(wt, "git", "switch", "-q", "-c", "feat/wander")
	os.WriteFile(filepath.Join(wt, "README.md"), []byte("dirty"), 0o644)

	if _, err := env.svc.Reset("reset-discard", true); err != nil {
		t.Fatalf("reset: %v", err)
	}

	branch, err := gitops.CurrentBranch(wt)
	if err != nil {
		t.Fatalf("current branch: %v", err)
	}
	if branch != "feat/reset-discard" {
		t.Errorf("branch: got %q, want feat/reset-discard", branch)
	}
	data, err := os.ReadFile(filepath.Join(wt, "README.md"))
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	if string(data) == "dirty" {
		t.Error("tracked changes should be discarded")
	}
}

func TestResetMixedRepos(t *testing.T) {
	env := setupTestEnv(t)
	env.createRepoWithRemote("api")
	env.createRepoWithRemote("web")
	env.createWorkspace("reset-mixed", "feat/reset-mixed", []string{"api", "web"})

	api := filepath.Join(env.wsDir, "reset-mixed", "api")
	web := filepath.Join(env.wsDir, "reset-mixed", "web")
	env.run(api, "git", "switch", "-q", "-c", "feat/wander")

	result, err := env.svc.Reset("reset-mixed", false)
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if !slices.Equal(result.Ready, []string{"api", "web"}) {
		t.Errorf("expected both repos in workspace order, got %+v", result)
	}

	for _, wt := range []string{api, web} {
		branch, err := gitops.CurrentBranch(wt)
		if err != nil {
			t.Fatalf("current branch %s: %v", wt, err)
		}
		if branch != "feat/reset-mixed" {
			t.Errorf("%s branch: got %q, want feat/reset-mixed", wt, branch)
		}
	}
}

func TestResetDetachedHead(t *testing.T) {
	env := setupTestEnv(t)
	env.createRepoWithRemote("api")
	env.createWorkspace("reset-detach", "feat/reset-detach", []string{"api"})
	wt := filepath.Join(env.wsDir, "reset-detach", "api")

	env.run(wt, "git", "switch", "-q", "--detach")

	if _, err := env.svc.Reset("reset-detach", false); err != nil {
		t.Fatalf("reset: %v", err)
	}

	branch, err := gitops.CurrentBranch(wt)
	if err != nil {
		t.Fatalf("current branch: %v", err)
	}
	if branch != "feat/reset-detach" {
		t.Errorf("branch: got %q, want feat/reset-detach", branch)
	}
}

func TestResetMissingBranch(t *testing.T) {
	env := setupTestEnv(t)
	env.createRepoWithRemote("api")
	if err := env.createWorkspace("reset-missing", "feat/reset-missing", []string{"api"}); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(env.wsDir, "reset-missing", "api")
	env.run(wt, "git", "switch", "-q", "-c", "feat/wander")
	env.run(wt, "git", "branch", "-d", "feat/reset-missing")

	result, err := env.svc.Reset("reset-missing", false)
	if err == nil || !strings.Contains(err.Error(), "api: switch to feat/reset-missing failed") {
		t.Fatalf("expected a switch error for api, got %v", err)
	}
	if !slices.Equal(result.Failed, []string{"api"}) || len(result.Ready)+len(result.Skipped) != 0 {
		t.Errorf("expected only a failed repo, got %+v", result)
	}
}

func TestResetPartialFailure(t *testing.T) {
	env := setupTestEnv(t)
	repos := []string{"web", "docs", "api", "worker"}
	for _, name := range repos {
		env.createRepoWithRemote(name)
	}
	if err := env.createWorkspace("partial", "feat/partial", repos); err != nil {
		t.Fatal(err)
	}

	ws := filepath.Join(env.wsDir, "partial")
	env.run(env.repoMap["web"], "git", "remote", "set-url", "origin", filepath.Join(env.dir, "missing.git"))
	if err := os.WriteFile(filepath.Join(ws, "docs", "README.md"), []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(ws, "api"), filepath.Join(ws, "moved")); err != nil {
		t.Fatal(err)
	}

	result, err := env.svc.Reset("partial", false)
	if err == nil || !strings.Contains(err.Error(), "web: fetch failed") || !strings.Contains(err.Error(), "api: cannot determine current branch") {
		t.Fatalf("expected both repo errors, got %v", err)
	}
	if !slices.Equal(result.Ready, []string{"worker"}) ||
		!slices.Equal(result.Skipped, []string{"docs"}) ||
		!slices.Equal(result.Failed, []string{"web", "api"}) {
		t.Errorf("unexpected reset result: %+v", result)
	}
}

func TestResetRebaseConflict(t *testing.T) {
	env := setupTestEnv(t)
	repo := env.createRepoWithRemote("api")
	if err := env.createWorkspace("conflict", "feat/conflict", []string{"api"}); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(env.wsDir, "conflict", "api")
	for _, dir := range []string{wt, repo} {
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(dir), 0o644); err != nil {
			t.Fatal(err)
		}
		env.run(dir, "git", "commit", "-qam", "edit README")
	}
	env.run(repo, "git", "push", "-q", "origin", "HEAD")
	head := env.run(wt, "git", "rev-parse", "HEAD")

	result, err := env.svc.Reset("conflict", false)
	if err == nil || !strings.Contains(err.Error(), "api: rebase failed") || !slices.Equal(result.Failed, []string{"api"}) {
		t.Fatalf("expected a failed rebase, got %+v, %v", result, err)
	}
	if env.run(wt, "git", "rev-parse", "HEAD") != head || env.run(wt, "git", "status", "--porcelain") != "" {
		t.Error("failed rebase did not restore the original clean worktree")
	}
}
