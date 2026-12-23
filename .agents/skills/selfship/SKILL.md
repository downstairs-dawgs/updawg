---
name: selfship
description: Ship the current work through commit, push, pull request and merge when the user asks to selfship or complete that workflow.
---

# Selfship

1. Reread `AGENTS.md`. Check `git status -sb`, `git remote -v`, `gh auth status` and `gh repo view --json defaultBranchRef`. Verify the account and target. Stop if there are no changes or commits to ship.
2. Use the task branch. On the default branch, create a short descriptive branch with `git switch -c <branch>`.
3. Stage only the requested files. Inspect `git diff --cached --stat` and the staged diff. Run all applicable checks in `AGENTS.md`. Fix failures.
4. Commit new changes using the repository’s writing rules. Never amend. Push with `git push -u origin "$(git branch --show-current)"`.
5. Check `gh pr view --json url,state,baseRefName`. Reuse the open PR or run `gh pr create` against the default branch. Use a short title and follow `AGENTS.md` for the body.
6. Inspect `gh pr view --json number,url,state,mergeable,mergeStateStatus,reviewDecision`. If behind, fetch and merge the default branch, rerun checks and push. Never rebase.
7. Wait for configured checks with `gh pr checks --watch`. Report conflicts, failing checks or missing reviews. Never bypass protections. Once mergeable, run `gh pr merge --merge --delete-branch`. Squash only if required.
8. Verify `MERGED` with `gh pr view <number> --json state,mergedAt,url`. Switch to the default branch, pull with `--ff-only`, check `git status -sb` and report the PR URL.
