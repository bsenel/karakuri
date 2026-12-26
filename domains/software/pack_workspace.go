package software

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/bsenel/karakuri/internal/platform/procenv"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/platform/git"
)

// packWorktreeBase is where, under the repository, the pack keeps its
// worktrees: inside the ignored worktrees/ directory, apart from the loop's
// own, which are keyed on an objective ID and never start with a dot.
const packWorktreeBase = "worktrees/.pack"

// packBranchPrefix names the branches of the pack's own worktrees, the ones a
// call naming no branch is given, apart from the karakuri/ branches a plan
// names, so a pass of the pack never resets a delivery branch it was not asked
// to work on, and the keeper deletes only branches under it.
const packBranchPrefix = "karakuri-pack"

// plannedBranchPrefix is the prefix a branch a plan names must have: the
// planned manager refuses any other name, main included.
const plannedBranchPrefix = "karakuri"

// plannedKeySep joins a pass's key and the short hash of a planned branch in a
// planned tree's key. The hash holds no dot, so the last separator in a
// directory's name splits it back into the pass's key.
const plannedKeySep = ".branch-"

// plannedCreateTimeout bounds making a planned tree, which fetches from origin,
// so a hung fetch does not hold w.mu for ever.
const plannedCreateTimeout = 2 * time.Minute

// workspaceEnv is the pack environment whose verifiers read params.workdir;
// a call to one of them with no workdir runs in the pass's worktree.
const workspaceEnv environment.EnvironmentID = "software.env.verify"

// Workspaces is the software pack's own keeper of worktrees (Phase 39 step 4).
// It keys a worktree on the identifiers every call carries, the objective, the
// loop run and the pass, and on the branch a write's plan names: one tree per
// pass and planned branch, checked out on that branch from origin's tip, and
// one karakuri-pack/ tree per pass for calls naming none. Two actions of one
// pass naming different branches do not share files, so an earlier action's
// uncommitted work never rides onto another pull request's branch. A call
// naming no branch runs in the tree the pass used last; the orchestrator never
// sees a path.
//
// The worktrees are made and removed through the platform's git worktree
// manager, one for the pass's own trees and one for planned branches. A
// worktree no signal released is removed once it has gone unused for longer
// than maxAge, and so is one an earlier process left under packWorktreeBase,
// found on disk at construction and aged by its directory's time. A call's
// expiry runs off the call's path, in its own goroutine.
type Workspaces struct {
	trees    *git.GoGitWorktreeManager // the pass's own, on karakuri-pack/ branches
	planned  *git.GoGitWorktreeManager // the pass's trees on the branches plans name
	repoRoot string
	maxAge   time.Duration
	now      func() time.Time

	mu       sync.Mutex
	known    map[string]packTree // keyed on worktreeKey, or plannedKey for a planned tree
	expiring map[string]bool     // keys whose removal is under way
	repoErr  error
}

// packTree is what the keeper knows of one worktree: its objective, the pass
// key it belongs to, which manager holds it, whether it is the one its pass
// used last, when it was last used and, for one an earlier process left, the
// path the manager does not know.
type packTree struct {
	objective string
	pass      string
	planned   bool
	last      bool
	used      time.Time
	leftover  string
	// branch is a planned tree's branch, and added the path of one the keeper
	// added itself, which neither manager knows: see addHeld.
	branch string
	added  string
	// review marks a detached tree a review reads branch in: see reviewTree.
	review bool
}

// packGitTimeout bounds one git call of the keeper's removal, so a hung git
// does not hold a signal or an expiry for ever.
const packGitTimeout = 30 * time.Second

// NewWorkspaces keeps worktrees of the repository at repoRoot, removing any
// older than maxAge by the clock now when no signal released it.
func NewWorkspaces(repoRoot string, maxAge time.Duration, now func() time.Time) *Workspaces {
	// HEAD is the base: the keeper has no branch of its own to start from, and
	// the repository's checkout is the one the server was started on.
	trees, err := git.NewGoGitWorktreeManager(config.GitConfig{
		RepoPath: repoRoot, WorktreeBase: packWorktreeBase, BaseBranch: "HEAD", BranchPrefix: packBranchPrefix,
	})
	var planned *git.GoGitWorktreeManager
	if err == nil {
		// The same repository and base; its prefix is the one a planned
		// branch must carry, which its Create checks.
		planned, err = git.NewGoGitWorktreeManager(config.GitConfig{
			RepoPath: repoRoot, WorktreeBase: packWorktreeBase, BaseBranch: "HEAD", BranchPrefix: plannedBranchPrefix,
		})
	}
	w := &Workspaces{trees: trees, planned: planned, maxAge: maxAge, now: now,
		known: map[string]packTree{}, expiring: map[string]bool{}, repoErr: err}
	if err == nil {
		w.repoRoot, w.repoErr = filepath.Abs(repoRoot)
	}
	if w.repoErr == nil {
		w.findLeftovers()
	}
	return w
}

// findLeftovers records every worktree directory under packWorktreeBase, which
// at construction only an earlier process can have made, aged by its
// directory's time. It reads the directory and runs no git.
func (w *Workspaces) findLeftovers() {
	base := filepath.Join(w.repoRoot, packWorktreeBase)
	objectives, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, obj := range objectives {
		if !obj.IsDir() {
			continue
		}
		keys, err := os.ReadDir(filepath.Join(base, obj.Name()))
		if err != nil {
			continue
		}
		for _, key := range keys {
			info, err := key.Info()
			if err != nil || !key.IsDir() {
				continue
			}
			w.known[key.Name()] = packTree{
				objective: obj.Name(), pass: passKeyOf(key.Name()), used: info.ModTime(),
				leftover: filepath.Join(base, obj.Name(), key.Name()),
			}
		}
	}
}

// worktreeKey is the manager's task ID for a call's objective, loop run and
// pass. It carries the whole objective ID because the manager keys its
// worktrees on the task ID alone, and the loop run because a standing
// objective's pass numbers restart at 0 on every run. The loop ID is hashed,
// so the key stays one path segment and part of a valid branch name whatever
// the ID holds.
func worktreeKey(call domain.CallContract) string {
	loop := sha256.Sum256([]byte(call.LoopID))
	return fmt.Sprintf("%s.loop-%s.pass-%d", call.ObjectiveID, hex.EncodeToString(loop[:8]), call.Pass)
}

// plannedKey is the key of a pass's tree on a planned branch: the pass's key
// and a short hash of the branch, so the key stays one path segment whatever
// the branch's name holds.
func plannedKey(pass, branch string) string {
	sum := sha256.Sum256([]byte(branch))
	return pass + plannedKeySep + hex.EncodeToString(sum[:6])
}

// passKeyOf is the pass key of a tree's key, read from a directory's name for
// a leftover: the part before the last plannedKeySep, or the whole key.
func passKeyOf(key string) string {
	if i := strings.LastIndex(key, plannedKeySep); i >= 0 {
		return key[:i]
	}
	return key
}

// For is the worktree of the call's objective, loop run and pass that a call
// naming no branch gets: the tree the pass used last, or the pass's own
// karakuri-pack/ tree, made from the base on first use. The path stays inside
// the pack.
func (w *Workspaces) For(ctx context.Context, call domain.CallContract) (string, error) {
	wt, err := w.worktree(ctx, call, "", false)
	return wt.Path, err
}

// worktree is the worktree a call of the pass runs in, its branch with it,
// which the acting tools that push or open a pull request read.
//
// A write naming planned gets the pass's tree on that branch, made on first
// use from origin's tip, or from the base when origin has no such branch; a
// branch the planned manager refuses fails here, before any agent runs. A
// call naming no branch gets the tree the pass used last, or the pass's own
// karakuri-pack/ tree when the pass has none. A verifier (mayPlan false)
// naming a branch the pass has a tree for runs there, and otherwise in the
// tree the pass used last; it never makes a planned tree.
func (w *Workspaces) worktree(ctx context.Context, call domain.CallContract, planned string, mayPlan bool) (git.Worktree, error) {
	if err := w.check(call); err != nil {
		return git.Worktree{}, err
	}
	pass := worktreeKey(call)
	w.mu.Lock()
	defer w.mu.Unlock()
	key, branch := w.pickLocked(pass, planned, mayPlan)
	if w.expiring[key] {
		return git.Worktree{}, fmt.Errorf("software: worktree of objective %s pass %d is being expired; call again", call.ObjectiveID, call.Pass)
	}
	if expired := w.takeExpiredLocked(key); len(expired) > 0 {
		go w.removeExpired(context.WithoutCancel(ctx), expired)
	}
	if tree, ok := w.known[key]; ok && tree.leftover != "" {
		// An earlier process's tree of this very key: its files are not this
		// process's to resume, so the pass starts again from the base.
		w.removeTree(ctx, key, tree)
	}
	if tree := w.known[key]; tree.review && tree.leftover == "" {
		if !mayPlan {
			// A verifier reads the reviewed tree and leaves it a review's.
			tree.used = w.now()
			w.known[key] = tree
			return w.planned.Get(ctx, key)
		}
		// A write cannot commit on a detached tree: it gets the branch's own.
		delete(w.known, key)
		w.removeTree(ctx, key, tree)
	}
	record := packTree{objective: call.ObjectiveID, pass: pass, planned: branch != "", branch: branch, last: true, used: w.now()}
	var wt git.Worktree
	var err error
	if added := w.known[key].added; branch != "" && added != "" {
		wt, record.added = git.Worktree{Path: added, Branch: branch}, added
	} else if branch != "" {
		if wt, err = w.planned.Get(ctx, key); err != nil {
			wt, record.added, err = w.createPlanned(ctx, call, key, branch)
		}
	} else if wt, err = w.trees.Get(ctx, key); err != nil {
		wt, err = w.trees.Create(ctx, git.WorktreeOptions{ObjectiveID: objective.ObjectiveID(call.ObjectiveID), TaskID: key})
		if err != nil {
			err = fmt.Errorf("software: worktree of objective %s pass %d: %w", call.ObjectiveID, call.Pass, err)
		}
	}
	if err != nil {
		return git.Worktree{}, err
	}
	for k, tree := range w.known {
		if tree.pass == pass && tree.last {
			tree.last = false
			w.known[k] = tree
		}
	}
	w.known[key] = record
	return wt, nil
}

// check refuses a call the keeper cannot key a worktree on.
func (w *Workspaces) check(call domain.CallContract) error {
	if w.repoErr != nil {
		return fmt.Errorf("software: the pack's repository: %w", w.repoErr)
	}
	if call.ObjectiveID == "" {
		return errors.New("software: a call with no objective has no worktree of the pack")
	}
	if call.LoopID == "" {
		return errors.New("software: a call with no loop run has no worktree of the pack")
	}
	return nil
}

// reviewTree is the path of the worktree a review of branch runs in: detached
// at origin's tip, made again on each review, so it is never behind a push and
// moves no local branch a delivery holds. A tree the pass already writes the
// branch in is used as it is; post_review refuses one not clean at the head.
// It is never the tree the pass used last, so no call naming no branch lands
// in it.
func (w *Workspaces) reviewTree(ctx context.Context, call domain.CallContract, branch string) (string, error) {
	if err := w.check(call); err != nil {
		return "", err
	}
	pass := worktreeKey(call)
	key := plannedKey(pass, branch)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.expiring[key] {
		return "", fmt.Errorf("software: worktree of objective %s pass %d is being expired; call again", call.ObjectiveID, call.Pass)
	}
	if expired := w.takeExpiredLocked(key); len(expired) > 0 {
		go w.removeExpired(context.WithoutCancel(ctx), expired)
	}
	if tree, ok := w.known[key]; ok {
		if !tree.review && tree.leftover == "" {
			tree.used = w.now()
			w.known[key] = tree
			if tree.added != "" {
				return tree.added, nil
			}
			wt, err := w.planned.Get(ctx, key)
			return wt.Path, err
		}
		delete(w.known, key)
		w.removeTree(ctx, key, tree)
	}
	cctx, cancel := context.WithTimeout(ctx, plannedCreateTimeout)
	defer cancel()
	wt, err := w.planned.CreateDetached(cctx, git.WorktreeOptions{
		ObjectiveID: objective.ObjectiveID(call.ObjectiveID), TaskID: key, BranchName: branch,
	})
	if err != nil {
		return "", fmt.Errorf("software: worktree of objective %s pass %d to review branch %s: %w", call.ObjectiveID, call.Pass, branch, err)
	}
	w.known[key] = packTree{objective: call.ObjectiveID, pass: pass, planned: true, branch: branch, review: true, used: w.now()}
	return wt.Path, nil
}

// pickLocked is the key of the tree a call of the pass runs in and, for a
// planned tree, its branch; the caller holds w.mu. A leftover is never the
// tree a pass used last, nor one a verifier may run in.
func (w *Workspaces) pickLocked(pass, planned string, mayPlan bool) (string, string) {
	if planned != "" {
		key := plannedKey(pass, planned)
		if tree, ok := w.known[key]; mayPlan || (ok && tree.leftover == "") {
			return key, planned
		}
	}
	for key, tree := range w.known {
		if tree.pass == pass && tree.last && tree.leftover == "" {
			return key, tree.branch
		}
	}
	return pass, ""
}

// createPlanned makes the pass's tree of key on the planned branch through the
// planned manager, whose Create validates the name, fetches from origin and is
// bounded by plannedCreateTimeout. It answers the path addHeld added the tree
// at when the manager could not.
func (w *Workspaces) createPlanned(ctx context.Context, call domain.CallContract, key, branch string) (git.Worktree, string, error) {
	cctx, cancel := context.WithTimeout(ctx, plannedCreateTimeout)
	defer cancel()
	wt, err := w.planned.Create(cctx, git.WorktreeOptions{
		ObjectiveID: objective.ObjectiveID(call.ObjectiveID), TaskID: key, BranchName: branch,
	})
	if err != nil {
		if path, ok := w.addHeld(cctx, call, key, branch, err); ok {
			return git.Worktree{Path: path, Branch: branch}, path, nil
		}
		return git.Worktree{}, "", fmt.Errorf("software: worktree of objective %s pass %d on branch %s: %w", call.ObjectiveID, call.Pass, branch, err)
	}
	return wt, "", nil
}

// addHeld adds the tree of key on a planned branch that another live tree of
// the keeper has checked out and origin does not have: the manager adds with
// --force only a branch it fetched from origin, and git refuses a second
// checkout of a branch without it. The tree starts at the local branch, so the
// work of the pass holding it is not lost. It runs only when the manager
// failed at its last step, "worktree add", so the name, the IDs and the path
// have passed the manager's checks; the path is the one the manager chose.
func (w *Workspaces) addHeld(ctx context.Context, call domain.CallContract, key, branch string, createErr error) (string, bool) {
	if !strings.HasPrefix(createErr.Error(), "worktree add:") {
		return "", false
	}
	held := false
	for k, tree := range w.known {
		held = held || (k != key && !tree.review && tree.branch == branch && tree.leftover == "")
	}
	if !held {
		return "", false
	}
	path := filepath.Join(w.repoRoot, packWorktreeBase, call.ObjectiveID, key)
	if err := w.git(ctx, "worktree", "add", "--force", path, branch); err != nil {
		return "", false
	}
	return path, true
}

// PassEnded removes every worktree of the call's objective, loop run and
// pass, its own and those on planned branches. A pass the pack never worked
// in, or one already removed, is no error.
func (w *Workspaces) PassEnded(ctx context.Context, call domain.CallContract) error {
	if w.repoErr != nil || call.LoopID == "" {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	pass := worktreeKey(call)
	for key, tree := range w.known {
		if tree.pass == pass {
			delete(w.known, key)
			w.removeTree(ctx, key, tree)
		}
	}
	return nil
}

// ObjectiveEnded removes every worktree of the call's objective, of every loop
// run and branch, this process's and those an earlier one left; repeating it
// finds nothing left and is no error.
func (w *Workspaces) ObjectiveEnded(ctx context.Context, call domain.CallContract) error {
	if w.repoErr != nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for key, tree := range w.known {
		if tree.objective == call.ObjectiveID {
			delete(w.known, key)
			w.removeTree(ctx, key, tree)
		}
	}
	id := objective.ObjectiveID(call.ObjectiveID)
	return errors.Join(w.trees.Prune(ctx, id), w.planned.Prune(ctx, id))
}

// Expire removes every worktree older than the age bound, and waits for it.
func (w *Workspaces) Expire(ctx context.Context) error {
	if w.repoErr != nil {
		return nil
	}
	w.mu.Lock()
	expired := w.takeExpiredLocked("")
	w.mu.Unlock()
	w.removeExpired(ctx, expired)
	return nil
}

// takeExpiredLocked takes out of the record every worktree unused for longer
// than maxAge, except the one keep names, which a call is using now, and marks
// them expiring until removeExpired is done; the caller holds w.mu.
func (w *Workspaces) takeExpiredLocked(keep string) map[string]packTree {
	now := w.now()
	expired := map[string]packTree{}
	for key, tree := range w.known {
		if key != keep && now.Sub(tree.used) > w.maxAge {
			delete(w.known, key)
			w.expiring[key] = true
			expired[key] = tree
		}
	}
	return expired
}

// removeExpired removes the worktrees takeExpiredLocked took, best effort, and
// clears their expiring mark.
func (w *Workspaces) removeExpired(ctx context.Context, expired map[string]packTree) {
	for key, tree := range expired {
		w.removeTree(ctx, key, tree)
	}
	w.mu.Lock()
	for key := range expired {
		delete(w.expiring, key)
	}
	w.mu.Unlock()
}

// removeTree removes one worktree and, for a pass's own tree, its
// karakuri-pack/ branch, so a tree made again on the same key starts at the
// base; a planned branch is never deleted. One this process made goes through
// the manager that holds it; one an earlier process left goes through git, as
// neither manager knows it, and so does one addHeld added. Best effort, as the
// manager's removal is.
func (w *Workspaces) removeTree(ctx context.Context, key string, tree packTree) {
	if tree.added != "" {
		_ = w.git(ctx, "worktree", "remove", "--force", tree.added)
		_ = os.RemoveAll(tree.added)
		_ = w.git(ctx, "worktree", "prune")
		return
	}
	if tree.leftover == "" {
		trees := w.trees
		if tree.planned {
			trees = w.planned
		}
		wt, err := trees.Get(ctx, key)
		_ = trees.Remove(ctx, key)
		if err == nil {
			w.dropBranch(ctx, wt.Branch)
		}
		return
	}
	_ = w.git(ctx, "worktree", "remove", "--force", tree.leftover)
	_ = os.RemoveAll(tree.leftover)
	_ = w.git(ctx, "worktree", "prune")
	if passKeyOf(key) == key {
		// A leftover on a planned branch has no karakuri-pack/ branch.
		w.dropBranch(ctx, packBranch(tree.objective, key))
	}
}

// dropBranch deletes a branch of the pack's own; any other name is left alone.
func (w *Workspaces) dropBranch(ctx context.Context, branch string) {
	if strings.HasPrefix(branch, packBranchPrefix+"/") {
		_ = w.git(ctx, "branch", "-D", branch)
	}
}

// packBranch is the branch the manager gave the tree of an objective and key
// when it made it: git.GoGitWorktreeManager.Create names an unnamed worktree's
// branch <prefix>/<first 8 bytes of the objective ID>/<task ID>. A leftover's
// branch is derived from its directory names rather than read from its git
// files, so it is the pack's own branch even when another branch is checked
// out in the tree, and no file's content reaches a git argument.
func packBranch(objectiveID, key string) string {
	if len(objectiveID) > 8 {
		objectiveID = objectiveID[:8]
	}
	return fmt.Sprintf("%s/%s/%s", packBranchPrefix, objectiveID, key)
}

// git runs one git command in the repository, bounded by packGitTimeout.
func (w *Workspaces) git(ctx context.Context, args ...string) error {
	gctx, cancel := context.WithTimeout(ctx, packGitTimeout)
	defer cancel()
	cmd := exec.CommandContext(gctx, "git", args...) // #nosec G204 -- fixed binary; worktree and branch subcommands built here
	cmd.Dir = w.repoRoot
	extra, cleanup, err := procenv.RunHome(gctx, gitExtras(nil))
	if err != nil {
		return err
	}
	defer cleanup()
	cmd.Env = childEnv(extra)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %s: %w", strings.Join(args, " "), out, err)
	}
	return nil
}

// WithWorkspaces gives the server the pack's worktree keeper, so a verifier
// and a tool that writes files run in the worktree of the call's objective
// and pass. The other tools it serves get none.
func (s *MCPServer) WithWorkspaces(w *Workspaces) *MCPServer {
	s.workspaces = w
	return s
}

// lifecycle answers the orchestrator's "pass ended" and "objective ended"
// signals. Both are safe to repeat; a server with no keeper has nothing to
// release and answers them all the same.
func (s *MCPServer) lifecycle(ctx context.Context, call domain.CallContract, tool string) (environment.ActionResult, error) {
	var err error
	if s.workspaces != nil {
		if tool == string(domain.ToolPassEnded) {
			err = s.workspaces.PassEnded(ctx, call)
		} else {
			err = s.workspaces.ObjectiveEnded(ctx, call)
		}
	}
	if err != nil {
		return environment.ActionResult{}, fmt.Errorf("software: %s: %w", tool, err)
	}
	return environment.ActionResult{
		Success: true, Trust: environment.TrustOperator,
		StateDelta: map[string]any{"action": tool, "status": "ok"},
	}, nil
}

// fileWritingTools are the acting capabilities that write files, the ones
// capabilities.go marks with writes, so the ones whose Writes is set: the
// server serves them in the worktree of the call's objective and pass. It
// decides only that; which tools the server serves is ListTools', read off
// the environments' Serves (Phase 39 step 6), and an acting tool not named
// here gets no worktree.
var fileWritingTools = map[capability.CapabilityID]bool{
	"software.act.create_pr":       true,
	"software.act.delegate_to_cli": true,
	"software.act.write_code":      true,
	"software.act.write_test":      true,
}

// inWorkspace runs act in a worktree of the call's objective and pass, and
// keeps the worktree's path out of what it returns.
//
// A verifier is handed it as params.workdir, when the call named none: the
// pass's tree on the branch its params.branch names when the pass has one,
// otherwise the tree the pass used last. A tool that writes files is handed
// its tree as inWritingWorktree says, and post_review and judge_diff as
// inReviewWorktree says.
func (s *MCPServer) inWorkspace(ctx context.Context, call domain.CallContract, tool capability.CapabilityID, envID environment.EnvironmentID, params map[string]any,
	act func(map[string]any) (environment.ActionResult, error)) (environment.ActionResult, error) {
	// Before the keeper is looked for: a review with none is refused.
	if tool == CapPostReview || tool == CapJudgeDiff {
		return s.inReviewWorktree(ctx, call, tool, params, act)
	}
	if s.workspaces == nil {
		return act(params)
	}
	if fileWritingTools[tool] {
		return s.inWritingWorktree(ctx, call, params, act)
	}
	if envID != workspaceEnv {
		return act(params)
	}
	if requested, _ := params["workdir"].(string); requested != "" {
		return act(params)
	}
	branch, _ := params["branch"].(string)
	wt, err := s.workspaces.worktree(ctx, call, branch, false)
	if err != nil {
		return environment.ActionResult{}, err
	}
	withDir := make(map[string]any, len(params)+1)
	for k, v := range params {
		withDir[k] = v
	}
	withDir["workdir"] = wt.Path
	res, err := act(withDir)
	return withoutWorkspace(res, wt.Path), err
}

// inWritingWorktree runs a tool that writes files in the pass's worktree on
// the branch its params.branch names, made from origin's tip on first use, or,
// naming none, in the tree the pass used last. A branch the keeper refuses
// fails the action before the tool runs. The tool is handed the tree as the
// loop's provisioning handed it: the path as params.worktree_path, the plan's
// params.branch kept and copied to params.planned_branch, the ref the
// pushed-refs check declares (Phase 40 step 3), and the tree's own branch as
// params.branch when the plan named none, the branch create_pr opens its pull
// request from. Neither the path nor planned_branch goes back.
func (s *MCPServer) inWritingWorktree(ctx context.Context, call domain.CallContract, params map[string]any,
	act func(map[string]any) (environment.ActionResult, error)) (environment.ActionResult, error) {
	planned, _ := params["branch"].(string)
	wt, err := s.workspaces.worktree(ctx, call, planned, true)
	if err != nil {
		return environment.ActionResult{}, err
	}
	inTree := maps.Clone(params)
	if inTree == nil {
		inTree = map[string]any{}
	}
	inTree["worktree_path"] = wt.Path
	if planned != "" {
		inTree["planned_branch"] = planned
	} else {
		inTree["branch"] = wt.Branch
	}
	res, err := act(inTree)
	return withoutWorkspace(res, wt.Path), err
}

// inReviewWorktree runs post_review or judge_diff in the keeper's tree of the
// branch its params.branch names. The tree replaces any params.workdir the call
// passed, so a plan cannot choose the code the review is about, and a call that
// can be given no such tree is refused before anything runs or is posted.
func (s *MCPServer) inReviewWorktree(ctx context.Context, call domain.CallContract, tool capability.CapabilityID, params map[string]any,
	act func(map[string]any) (environment.ActionResult, error)) (environment.ActionResult, error) {
	branch, _ := params["branch"].(string)
	if s.workspaces == nil {
		return environment.ActionResult{}, fmt.Errorf("software: %s: this server keeps no worktrees to run the branch in", tool)
	}
	if branch == "" {
		return environment.ActionResult{}, fmt.Errorf("software: %s needs the pull request's branch: pass params.branch", tool)
	}
	dir, err := s.workspaces.reviewTree(ctx, call, branch)
	if err != nil {
		return environment.ActionResult{}, err
	}
	inTree := maps.Clone(params)
	inTree["workdir"] = dir
	res, err := act(inTree)
	res = withoutWorkspace(res, dir)
	if err != nil {
		// The error's text names no path either; errors.Is and As still work.
		text := strings.ReplaceAll(err.Error(), dir+string(filepath.Separator), "")
		err = &scrubbedError{text: strings.ReplaceAll(text, dir, "."), cause: err}
	}
	return res, err
}

// withoutWorkspace drops the keys that name where the pack worked and writes
// the worktree's path as "." wherever a text carries it, so the orchestrator
// holds no reference to the pack's filesystem.
func withoutWorkspace(res environment.ActionResult, dir string) environment.ActionResult {
	clean := func(s string) string {
		s = strings.ReplaceAll(s, dir+string(filepath.Separator), "")
		return strings.ReplaceAll(s, dir, ".")
	}
	if res.StateDelta != nil {
		delta := make(map[string]any, len(res.StateDelta))
		for k, v := range res.StateDelta {
			if k == "workdir" || k == "worktree_path" {
				continue
			}
			if text, ok := v.(string); ok {
				v = clean(text)
			}
			delta[k] = v
		}
		res.StateDelta = delta
	}
	res.Error = clean(res.Error)
	if len(res.Measurements) > 0 {
		ms := make([]environment.Measurement, len(res.Measurements))
		for i, m := range res.Measurements {
			m.Source = clean(m.Source)
			ms[i] = m
		}
		res.Measurements = ms
	}
	return res
}
