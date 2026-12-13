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

// ResetResult groups repo names in workspace order. Ready repos are on their
// recorded branch and synced. Skipped repos still have local changes.
type ResetResult struct {
	Ready   []string
	Skipped []string
	Failed  []string
}

// Reset switches each worktree back to its recorded branch, then syncs.
// It returns the full result even when one or more repos fail.
func (s *Service) Reset(wsName string, discard bool) (ResetResult, error) {
	ws, err := s.State.GetWorkspace(wsName)
	if err != nil {
		return ResetResult{}, err
	}
	if ws == nil {
		return ResetResult{}, fmt.Errorf("workspace %s not found", wsName)
	}

	logging.Info("resetting workspace %q", wsName)

	outcomes := make([]repoSyncResult, len(ws.Repos))
	var wg sync.WaitGroup
	for i, repo := range ws.Repos {
		wg.Go(func() {
			outcomes[i] = s.resetOneRepo(repo, discard)
		})
	}
	wg.Wait()

	var result ResetResult
	var errs []error
	for i, outcome := range outcomes {
		name := ws.Repos[i].RepoName
		switch {
		case outcome.err != nil:
			result.Failed = append(result.Failed, name)
			errs = append(errs, fmt.Errorf("%s: %w", name, outcome.err))
		case outcome.skipped:
			result.Skipped = append(result.Skipped, name)
		default:
			result.Ready = append(result.Ready, name)
		}
	}
	return result, errors.Join(errs...)
}

func (s *Service) resetOneRepo(r models.RepoWorktree, discard bool) repoSyncResult {
	live, err := gitops.CurrentBranch(r.WorktreePath)
	if err != nil {
		return repoSyncResult{err: fmt.Errorf("cannot determine current branch: %w", err)}
	}
	if live != r.Branch {
		if live == "" {
			live = "detached HEAD"
		}
		if !discard {
			status, err := gitops.RepoStatus(r.WorktreePath)
			if err != nil {
				return repoSyncResult{err: fmt.Errorf("status check failed: %w", err)}
			}
			if status != "" {
				console.Warningf("%s: skipping (dirty working tree, on %s)", r.RepoName, live)
				return repoSyncResult{skipped: true}
			}
		}
		if err := gitops.Switch(r.WorktreePath, r.Branch, discard); err != nil {
			return repoSyncResult{err: fmt.Errorf("switch to %s failed: %w", r.Branch, err)}
		}
		console.Infof("%s: switched %s → %s", r.RepoName, live, r.Branch)
	}

	if err := gitops.Fetch(r.SourceRepo); err != nil {
		return repoSyncResult{err: fmt.Errorf("fetch failed: %w", err)}
	}
	return s.syncOneRepo(r)
}
