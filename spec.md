# updawg 0.2 · Speak, Rex

One Go binary for macOS and Linux. [whatsmeow](https://github.com/tulir/whatsmeow) connects a linked device to WhatsApp. The CLI and bots share a local daemon.

**First acceptance test.** Ask “What’s updawg?” Expect “Nothing much. What’s up with you?” from the scripted bot. With Codex, name the release “Nothing much”, restart the daemon and ask for the name in the same chat.

WhatsApp may [restrict unofficial clients](https://faq.whatsapp.com/1848531392146538/). Disclose the risk before pairing. Test with a dedicated number and consenting participants.

## CLI

Follow [clacks](https://github.com/downstairs-dawgs/clacks/blob/835598caafb01cc758b06b753fdfd7dcb8d05a6e/src/slack_clacks/cli.py). Keep messaging verbs at the root. Group account, directory and bot commands by noun.

```text
updawg
  auth      login | status | logout
  config    init | contexts | switch | info | purge
  rolodex   sync | lookup | add | list | remove
  send | read | recent | search | react | listen
  chats | serve | status
  daemon    start | stop | restart | status | install | uninstall
  bot       bind | run | status | unbind
  skill | version
```

Proposed setup with a fictional sender ID. Pair the bot account by terminal QR. Send it a greeting from your phone, verify the sender locally, then enable replies.

```sh
# Terminal 1
updawg auth login -c dawg
updawg serve -C dawg

# Terminal 2
updawg recent -C dawg
updawg rolodex add me -C dawg -T user -t '12025550123@s.whatsapp.net'
updawg bot bind codex -C dawg -u @me
updawg bot run codex -C dawg
```

Build a fresh [Cobra](https://github.com/spf13/cobra) tree in `internal/cli`. Register commands by feature. Validate flags before connecting. Call services from `RunE`. Format errors once in `cmd/updawg`.

| Command | Contract |
| --- | --- |
| `auth`, `config` | First login selects the active context. `config switch -C NAME` changes it. Elsewhere `-C/--context` overrides it once. Login accepts `-c NAME`. `-D/--config-dir` selects the configuration directory. |
| `serve`, `status` | One foreground daemon per context. Report connectivity, backlog and last sync separately from pairing. Logout unlinks but retains history. After shutdown and logout, `config purge -C NAME` previews local deletion. Require `--confirm` to delete. |
| `daemon` | Manage one user service per context and config root via launchd or systemd. Start and stop preserve login startup. Install starts and enables. Uninstall stops and disables. Leave foreground servers, pairing and history intact. |
| `chats --groups` | Fetch joined group chats through the daemon. Return `chat_id`, `name` and available community metadata. Exclude parent containers and participants. Match `-q` against names, communities and IDs before `-l`. Default to all groups in alphabetical order. Fail if offline. |
| `chats -q TEXT`, `rolodex` | Filter archived IDs before limiting results. Sync preserves pinned aliases. Bind aliases to verified IDs. Never merge by name or silently retarget a binding. |
| `send TARGET -m TEXT` | Preserve WhatsApp formatting. Disable link previews. `--reply-to ID` quotes one message in this chat. `--watch` returns the pre-send `cursor` and `reaction_cursor` with the accepted message ID. Acceptance does not imply delivery. |
| `read TARGET [-m ID]`, `recent` | Read one chat or message. Recent returns the latest visible message per chat. |
| `search -q TEXT [TARGET]` | Rank local SQLite FTS5 matches. Filter by `--from`, `--after` and `--before` using RFC 3339 timestamps for time bounds. |
| `react TARGET -m ID` | Use `-e EMOJI` or `--remove`. Resolve the original sender in groups. |
| `listen CHAT` | Wait for one inbound message or use `--reactions` for incoming reaction events. Support `--continuous`, `--timeout SECONDS`, `--from`, `--reply-to` and `--after CURSOR`. Emit a resume cursor per match. |
| `version` | Print the release version. Accept `--version` too. |
| `bot bind BOT TARGET` | Require a prior inbound text from a peer. Choose `scripted` or `codex`. Allow one binding per chat. Use `bot unbind BOT TARGET` to cancel pending and running work. |
| `skill` | Print the embedded skill. `--check` reports installed versions against the embedded bundle without writing. Warn about stale installs on stderr. Install with `-m/--mode` ([destinations](README.md#agent-skill)) or `-o/--outdir DIR`. Return the path and content hash. Require `-f/--force` to replace bundle files. Preserve unrelated files. |

**Reactions.** Attach current `reactions` to each archived message in `read`, `recent` and `search`. Track one emoji per sender per message. Ignore duplicate and older events. An empty emoji removes the reaction. Revoking the target deletes its reaction history. Never dispatch reactions to bots.

`listen --reactions` has its own cursor. Filter by target with `--reply-to ID`. Emit `target_id`, `sender_id`, `emoji`, `removed`, event ID, chat, timestamp and cursor. Resume with `--after` using a reaction event cursor or the `reaction_cursor` from `send --watch`.

**Names.** `rolodex sync [TARGET]` refreshes names for archived senders and reactors from the device contact store. Match phone and linked IDs. Store names separately from pinned aliases. `rolodex lookup ID` reads a cached name and source. Include known `sender_name` values in message and reaction results.

**Mentions.** Repeat `send -c GROUP --mention MEMBER` to tag current participants by pinned alias, unique name or exact ID. Resolve aliases first. Reject duplicates, ambiguity and nonmembers. Replace explicit handles or append missing tags. Preserve quotes. Verify live membership for previews and sends. Return resolved `mentions`.

**Targets.** Choose one known DM (`-u/--user @maya`) or group (`-c/--channel '#ride'`). Accept exact WhatsApp IDs and verified international numbers for DMs. `listen` takes the chat positionally. Reject ambiguous targets and missing, deleted or cross-chat quotes. Support offline `--dry-run` for untagged sends and reactions.

**Reads.** Work offline without sending receipts. Return `source.coverage` and `source.last_sync_at`. Never assume complete history. Default to 20 results, maximum 100 (`-l/--limit`). Sort each page by time with `--order asc|desc`, newest first by default. Bind read and search cursors to context and query. Reject stale cursors.

**Output.** Write JSON to stdout. Messaging commands may redirect it with `-o/--outfile`. Stream newline-delimited JSON. Send errors and diagnostics to stderr. Help, version and printed skills use plain text.

```json
{"v":1,"context":"dawg","data":{"chat_id":"C1","id":"M1","state":"accepted"}}
```

Errors include `error.code`, `error.message` and `error.retryable`. Exit codes are `0` success, `1` failure, `2` usage, `3` timeout, `4` session unavailable, `5` invalid target, `6` invalid cursor, `7` unknown send outcome and `75` temporary failure before submission.

## Live conversations

1. **Receive.** Deduplicate by context, canonical chat and message ID. Preserve the verified sender. Commit the message and eligible job together. Archive imports without dispatch. After reconnect, process verified missed messages newer than the binding. Ignore echoes, edits and receipts for bot routing.
2. **Route.** Queue new inbound DM text. In groups, require a participant and a direct address (“Rex”, “Hey Rex”), a native mention of the linked phone or LID, or a quote of that account’s signed `[rex]` post in the same group. Accept addressed messages from the linked phone. Skip forwards, signed echoes and recognized bots. Limit each participant to five turns per group in 30 seconds.
3. **Converse.** Start [Codex App Server](https://learn.chatgpt.com/docs/app-server) over stdio. Resume one thread per binding after restart. Serialize turns per chat. Use group-specific speaker labels and mask numeric mentions. Only addressed turns enter group memory. Quote each answer’s prompt and sign group replies with `[rex]`.
4. **Control.** `/stop` cancels queued and running work. `/new` also clears the thread. In groups, require an addressed command from the linked account. Ignore other members’ commands. Binding changes require local CLI access.
5. **Send.** The worker submits the job ID, chat, quote and answer over the private daemon socket. Check the running job, chat, sender, binding and quoted message before sending. Record the outbound ID before submission. Report uncertain sends in `bot status`. Never replay blindly.

In a demo context, use `demo receive --chat pack@g.us` with `--from ID` or `--from-me`. Simulate native mentions with `--mention-self` and quotes with `--reply-to ID`.

Isolate workers from session keys, control sockets, credentials and unrelated projects. Disable tools by default. Grant access locally. Block startup if isolation fails. Disclose which messages reach the model provider.

Keep separate session and application databases per context. Restrict files and sockets to the owner. Version migrations. Exclude keys, pairing codes and messages from logs. Skip view-once content, honor expiry and remove revoked content from search. Local purge cannot erase provider copies.

## Release checks

Use semantic tags (`vX.Y.Z`). Publish macOS and Linux tarballs for amd64 and arm64 with SHA-256 checksums. Include the binary, license and README.

Test with synthetic events in CI. Verify restart continuity, sender isolation, cancellation, duplicate suppression, immediate replies, ambiguous aliases and offline reads. Simulate lost acknowledgement and assert one attempt with exit 7. Run live smoke tests with consenting participants.

Defer self-chat, `files upload`, `files download`, scheduling and remote deletion.
