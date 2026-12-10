---
name: ticket-cleanup
description: Remove the local files of merged issues and close their sources, or drop an issue.
argument-hint: "[<n>] | drop <n>"
---

# Clean up issues

Read `docs/dev-flow/flow.md`, sections 2 to 4.

Run the skill in the main checkout (`flow.md`, section 4).
Set `GHFLOW_AGENT` to your model name for each `tools/ghflow` call.

1. Run `ghflow cleanup [<n>]`: the issue from the arguments, or each `GH-` worktree
   and folder in `.ai/`. It updates `main`, removes the worktree, the branch and the folder
   of each merged issue, and closes its open sources. Show the operator its output.
2. If it stops on an issue with changes that are not in `main`, show them to the operator.
   After the operator confirms, run `ghflow cleanup --force <n>`.
3. For each line `parent: #<p>`, do the parent steps (`type-dev.md`).

## Drop

If the arguments are `drop <n>`, stop the issue with no merge:

1. Show the operator the issue, its PR, the commits of the branch that are not in `main`
   and the uncommitted changes. Continue only after the operator confirms.
2. Close the PR with `ghflow close <pr> not_planned` and the issue
   with `ghflow close <n> not_planned`.
   If `origin/GH-<n>-<slug>` exists, run `git push origin --delete GH-<n>-<slug>`.
3. Close each open source issue (`Source: #<s>`) as `not_planned`.
4. Run `git worktree remove --force .ai/worktrees/GH-<n>-<slug>` and `git branch -D GH-<n>-<slug>`.
5. Delete `.ai/issues/GH-<n>-<slug>/`.
6. For a block, do the parent steps (`type-dev.md`).
