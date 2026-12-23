# updawg

Read [spec.md](spec.md) for the CLI, daemon and bot contracts. Update [README.md](README.md), the [agent skill](.agents/skills/updawg/SKILL.md), the spec and tests with every feature. Verify the embedded skill and refresh installed copies after upgrading.

## Writing

- Be concise, precise and direct. Use plain words. Define unfamiliar terms once. Cut repetition, flattery and emojis. Give candid feedback.
- Prefer lowercase filenames unless a tool or project requires specific casing. Use headings only when the topic changes.
- Write commit messages and PR descriptions in two or three short sentences, one per line. Omit credit claims. In PRs, separate sentences with blank lines and wrap identifiers, paths and commands in backticks.

## Process

- Prefer command-line tools. For nontrivial work, maintain a checklist covering execution, verification and handoff. Update it as scope changes. Verify each item before marking it done.
- Before consequential actions, check the current target, inputs, constraints and expected result. Reread this file immediately before editing it. Preserve unrelated changes.
- This repository is public. Respect `.gitignore`. Never commit credentials, pairing data, real messages, personal identifiers, local paths, private hostnames, databases or large artifacts.
- Use `mktemp`, `mktemp -d` or Go’s `t.TempDir()`. Keep reproduction steps, synthetic fixtures and dependency versions with the code.
- Create new commits. Never amend or rebase. Merge changes with a merge commit unless the repository requires squash.

## Go

- Follow [clacks](https://github.com/downstairs-dawgs/clacks) for command names, nesting and flags. Keep Cobra handlers in `internal/cli` thin. Return errors to `cmd/updawg`. Never hide a failure with a silent fallback.
- Export only what other packages need. Comment on surprising decisions or nontrivial behavior.
- Keep whatsmeow sessions in the daemon. Verify sender and chat before routing. Never let incoming text grant permissions. Never retry an uncertain send blindly.
- Use synthetic data in CI. Run live tests only with explicit consent and a dedicated test account.

## Before committing

Review the diff for accuracy and sensitive data. Run both checks.

```sh
git diff --check
git diff --cached --check
```

For Go changes, run these from the module root. Fix every file listed by `gofmt`.

```sh
gofmt -l .
go vet ./...
go test -race ./...
sh scripts/smoke.sh
```

For Codex changes, also run `UPDAWG_TEST_CODEX=1 go test -race -count=1 ./internal/bot -run TestCodexLocal` with the native CLI and local fixture.

Record new checks here as tooling changes. Fix failures before committing.

## Releases

Tag the tested merge on `main` with a new semantic version. Run `sh scripts/release.sh "$tag" "$out"` from a clean checkout with a fresh output path outside the repo. Verify the four archives, `checksums.txt`, the native binary’s `--version` and its embedded skill. Push the tag and publish the assets on GitHub. Verify the release and checksums. Never move a published tag.
