package workspace

import (
	"errors"
	"fmt"
	"sync"

	"github.com/nicksenap/grove/internal/console"
	"github.com/nicksenap/grove/internal/gitops"
	"github.com/nicksenap/grove/internal/logging"
	"github.com/nicksenap/grove/internal/models"
)

var errRebaseFailed = errors.New("rebase failed")

// A zero result means the worktree is up to date or was rebased successfully.
type repoSyncResult struct {
	skipped bool
	err     error
}

// syncOneRepo uses local refs. Sync can fall back to them after a failed fetch,
// while Reset needs a successful fetch to report a repo as ready.
func (s *Service) syncOneRepo(r models.RepoWorktree) repoSyncResult {
	status, err := gitops.RepoStatus(r.WorktreePath)
	if err != nil {
		return repoSyncResult{err: fmt.Errorf("status check failed: %w", err)}
	}
	if status != "" {
		console.Warningf("%s: skipping (dirty working tree)", r.RepoName)
		return repoSyncResult{skipped: true}
	}

	upstream, err := gitops.ResolveBaseBranch(r.SourceRepo)
	if err != nil {
		return repoSyncResult{err: fmt.Errorf("could not determine base branch: %w", err)}
	}

	_, behind, err := gitops.CommitsAheadBehind(r.WorktreePath, upstream)
	if err != nil {
		return repoSyncResult{err: fmt.Errorf("cannot determine ahead/behind: %w", err)}
	}

	if behind == 0 {
		console.Infof("%s: ✓ up to date", r.RepoName)
		return repoSyncResult{}
	}

	groveCfg, _ := gitops.ReadGroveConfig(r.SourceRepo)
	if groveCfg != nil && groveCfg.PreSync != "" {
		s.RunCmdSilent(r.WorktreePath, groveCfg.PreSync)
	}

	if err := gitops.RebaseOnto(r.WorktreePath, upstream); err != nil {
		gitops.RebaseAbort(r.WorktreePath)
		return repoSyncResult{err: fmt.Errorf("%w: %w", errRebaseFailed, err)}
	}

	console.Successf("%s: rebased (%d commits)", r.RepoName, behind)

	if groveCfg != nil && groveCfg.PostSync != "" {
		s.RunCmdSilent(r.WorktreePath, groveCfg.PostSync)
	}
	return repoSyncResult{}
}

// Sync rebases workspace repos onto their base branches.
func (s *Service) Sync(wsName string) error {
	ws, err := s.State.GetWorkspace(wsName)
	if err != nil {
		return err
	}
	if ws == nil {
		return fmt.Errorf("workspace %s not found", wsName)
	}

	logging.Info("syncing workspace %q", wsName)

	var wg sync.WaitGroup
	for _, repo := range ws.Repos {
		wg.Go(func() {
			if err := gitops.Fetch(repo.SourceRepo); err != nil {
				console.Warningf("%s: fetch failed, using local state: %s", repo.RepoName, err)
			}
			result := s.syncOneRepo(repo)
			if errors.Is(result.err, errRebaseFailed) {
				console.Errorf("%s: %s", repo.RepoName, result.err)
			} else if result.err != nil {
				console.Warningf("%s: %s", repo.RepoName, result.err)
			}
		})
	}
	wg.Wait()

	return nil
}
