# updawg

Whatsapp dawg?

*The cat speaks WhatsApp. The dog knows who to wake up.*

A Go CLI for WhatsApp, inspired by [clacks](https://github.com/downstairs-dawgs/clacks). Link a device, search local text and route selected DMs to Codex.

[Read the spec for 0.1, **Nothing much**.](spec.md)

## Install

Download the [latest release](https://github.com/downstairs-dawgs/updawg/releases/latest) for macOS (`darwin`) or Linux and your CPU (`arm64` or `amd64`). Verify the archive against `checksums.txt`, unpack it and put `updawg` on your PATH. Run `updawg --version` to check the installed version.

With Go 1.26 or newer, install a specific release from source.

```sh
go install github.com/downstairs-dawgs/updawg/cmd/updawg@v0.1.0
```

After upgrading, restart each managed daemon and run `updawg skill --check`.

## Offline demo

With Go 1.26 or newer, run `sh scripts/smoke.sh`. It builds the binary, starts a daemon and scripted bot, verifies a conversation across a restart and removes the test context. No phone or credentials required.

For a persistent demo, use a separate context.

```sh
go build -o updawg ./cmd/updawg
./updawg config init lab --demo
./updawg demo receive -C lab -m "What's updawg?"
./updawg recent -C lab
./updawg search -C lab -q updawg
```

## Live text

Use a dedicated test account. This unofficial client may trigger account restrictions. Pair only with consent. The archive contains readable text.

```sh
./updawg auth login -c dawg
./updawg serve -C dawg
```

Send a greeting to that number from another phone. In another terminal, run `./updawg recent -C dawg`. Verify the sender before substituting the chat ID below.

```sh
./updawg rolodex add me -C dawg -T user -t "$CHAT_ID"
./updawg send -C dawg -u @me -m "Hello" --dry-run
./updawg listen -C dawg @me --timeout 60
```

Remove `--dry-run` to send. Stop the daemon before `auth logout -C dawg`. Logout retains local history. This prototype captures new text while connected. It skips history imports, disappearing messages and view-once content. Use a short `-D` path if the system rejects the Unix socket path.

## Reactions

`read`, `recent` and `search` show the current `reactions` on each archived message. The daemon records new reactions, changes and removals while connected. It cannot recover earlier reactions. Reactions never start bot turns.

```sh
updawg read -c '#team' -m "$ID"
updawg listen '#team' --reactions --reply-to "$ID" --timeout 60
```

Use `--continuous` to keep listening or `--after 0` to replay incoming reactions. Resume with the last reaction cursor. For `send --watch`, use `data.reaction_cursor` for reactions and `data.cursor` for messages.

Try `updawg demo react -C lab -m "$ID" -e "$EMOJI"` in the offline demo. Use the ID of an archived demo message. Replace `-e "$EMOJI"` with `--remove` to clear it.

## Group chats

With the linked daemon connected, run `updawg chats --groups -C dawg`. Add `-q TEXT` to filter by group name, community or ID. Results include joined groups with no local messages. Use `chat_id` to distinguish duplicate names.

Plain `updawg chats` lists archived chat IDs offline. Group discovery does not import messages or authorize sends. After upgrading the binary, restart the service with `updawg daemon restart -C dawg`.

## Contacts and mentions

Sync sender and reactor names from the linked device. Omit the target to sync all archived chats. Saved names take priority over business and profile names. Unknown contacts keep their IDs.

```sh
updawg rolodex sync -c '#team'
updawg read -c '#team' -m "$ID"
updawg rolodex lookup "$SENDER_ID"
updawg rolodex add maya -T user -t "$SENDER_ID"
updawg send -c '#team' --mention @maya -m 'Thanks @maya!' --dry-run
```

Verify `mentions` in the preview before sending. Repeat `--mention` for multiple people. Use a pinned alias, unique full name or exact member ID. An omitted handle is appended. Mention previews and sends check live group membership. Quotes work with `--reply-to`.

## Agent skill

Install the skill for your client. Start a new session and ask “Use updawg to check my WhatsApp connection.” Installing the skill leaves automatic replies off.

```sh
updawg skill -m antigravity
updawg skill -m universal     # Shared by Codex, Gemini CLI and GitHub Copilot
updawg skill -m claude
```

`updawg skill` prints the instructions. Choose one install mode per client. Append `-project` to install under the current directory or `-global` to install under your home directory. Only `github` defaults to project scope.

| Mode | Global | Project |
| --- | --- | --- |
| `antigravity` | `~/.gemini/config/skills` | `.agents/skills` |
| `universal` | `~/.agents/skills` | `.agents/skills` |
| `gemini` | `~/.gemini/skills` | `.gemini/skills` |
| `claude` | `~/.claude/skills` | `.claude/skills` |
| `codex` | `~/.codex/skills` | `.codex/skills` |
| `github` | `~/.copilot/skills` | `.github/skills` |

`updawg skill --check` compares project and global bundles with the running binary. Select one with `-m MODE` or `-o DIR`. Each result includes the expected hash, `current` and any mismatch. Commands warn on stderr when installed skills differ. Review local edits before refreshing with `updawg skill -m MODE --force`.

Modes create an `updawg` subdirectory. Use `-o DIR` for an exact destination. Add `--force` to upgrade an existing bundle.

## Background service

Install a stable binary with `go install ./cmd/updawg`. If `updawg serve` is running in a terminal, stop it with Ctrl+C first. Pairing survives shutdown.

```sh
updawg daemon start -C dawg       # Start now
updawg daemon status -C dawg
updawg daemon restart -C dawg
updawg daemon install -C dawg     # Start now and at login
updawg daemon stop -C dawg        # Keep the login setting
updawg daemon uninstall -C dawg   # Stop and remove login startup
```

Each service uses the selected context and configuration directory. It runs under launchd on macOS or systemd’s user manager on Linux. No sudo required. Bot workers run separately.

`running` means the local socket responds. `managed` identifies a background service, `connected` reports WhatsApp connectivity and `installed` reports login startup. Uninstall keeps the linked device and archive.

## Scripted bot

After the demo greeting, start `./updawg serve -C lab` in one terminal. In a second terminal, run the following.

```sh
./updawg rolodex add me -C lab -T user -t alice@s.whatsapp.net
./updawg bot bind scripted -C lab -u @me
./updawg bot run scripted -C lab
```

In a third terminal, inject a new message and read the quoted reply.

```sh
./updawg demo receive -C lab -m "What's updawg?"
./updawg read -C lab -u @me
```

Only new DMs from the bound ID trigger replies. Send `/stop` to cancel or `/new` to reset. Run `bot status -C lab` to inspect the queue. Use `bot unbind scripted -C lab -u @me` to revoke access. Interrupted or uncertain sends require review.

Run `go test -race ./...` for the offline restart, replay and cancellation tests.

## Codex

Use the native Codex CLI (tested with 0.139.0) and a separate OpenAI API key. Linux requires Bubblewrap. macOS uses `sandbox-exec`. Each DM gets its own Codex home. The supervisor removes tools and forwards the conversation to OpenAI. API usage may incur charges. Get the sender’s consent first.

With the daemon running and the scripted bot unbound, set `UPDAWG_CODEX_API_KEY` in the worker environment only. Bind a verified contact.

```sh
./updawg bot bind codex -C dawg -u @me
./updawg bot run codex -C dawg
```

Test two turns through the installed Codex App Server with a local model fixture, without a key or a phone.

```sh
UPDAWG_TEST_CODEX=1 go test -race -count=1 ./internal/bot -run TestCodexLocal
```
