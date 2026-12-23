# updawg

*The cat speaks WhatsApp. The dog knows who to wake up.*

A WhatsApp CLI and always-on messenger for people and bots. Build one Go binary around [whatsmeow](https://github.com/tulir/whatsmeow). Keep the familiar commands and agent skill from [clacks](https://github.com/downstairs-dawgs/clacks/tree/835598caafb01cc758b06b753fdfd7dcb8d05a6e). The daemon owns the connection, local history, and routing. Codex is the first bot. Neither wacli nor OpenClaw is required.

## 0.1 · Nothing much

The first milestone is a conversation from your phone that survives a restart. The release name comes from the first acceptance test.

> **You** — What’s updawg?
>
> **Codex** — Nothing much. What’s up with you?
>
> **You** — Let’s call the first release that.
>
> *Restart updawg.*
>
> **You** — What did we name the release?
>
> **Codex** — Nothing much.

Use a scripted bot for the exact exchange. With real Codex, check that it remembers the name in its own words. Keep the joke in the README, release notes, and tests. Commands stay predictable and JSON stays clean.

**First setup.** Link a dedicated WhatsApp account for the bot. From your personal number, send it a hello. On the host, verify your sender ID, allow that one DM, and start the Codex adapter. Once enabled, ordinary messages in that DM start turns automatically. No prefix or per-reply confirmation is needed. Anyone else gets silence.

```sh
# Terminal 1
updawg auth login -c dawg
updawg serve -C dawg

# Terminal 2, after the first hello
updawg recent -C dawg
updawg rolodex add me -C dawg -T user -t '12025550123@s.whatsapp.net'
updawg bot bind codex -C dawg -u @me
updawg bot run codex -C dawg
```

These are proposed commands with a fictional number. The binding records the verified identity, so changing an alias cannot redirect the bot. The greeting predates the binding and never triggers a reply. Start with a dedicated account so the bot has its own identity, and your phone’s messages are clearly inbound. A personal account can still use the CLI. Talking to the bot through “Message yourself” needs separate handling for outgoing echoes and is deferred.

**Account risk.** whatsmeow acts as an unofficial linked device. WhatsApp can change the protocol or [restrict accounts](https://faq.whatsapp.com/1848531392146538/). Disclose this before pairing. Start with a test number and consenting participants. For a service requiring official support, evaluate the [WhatsApp Business Platform](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview) separately.

## How a conversation works

```text
WhatsApp ⇄ whatsmeow ⇄ updawg serve ⇄ private Unix socket ⇄ updawg CLI
                            │                 └───────────⇄ bot adapter ⇄ Codex App Server
                         SQLite
```

1. **Receive.** Run one foreground daemon per context. Persist incoming events before dispatch. Deduplicate by context, canonical chat and message ID. Preserve sender identity for authorization. Resolve phone and privacy IDs from verified mappings. The [whatsmeow event stream](https://pkg.go.dev/go.mau.fi/whatsmeow/types/events) carries history and missed events too. Archive imports without triggering bots. Hold dispatch during reconnect, then process eligible missed messages received after the binding became active. Quarantine uncertain provenance.
2. **Route.** Only new inbound text in an enabled binding can start a turn. Ignore own-device echoes, bot outputs, receipts, edits, and reactions. Keep one active bot per DM in 0.1. Apply authorization before passing content to the adapter. A binding permits replies only in its originating chat. It grants no access to other chats.
3. **Converse.** The adapter starts a local [Codex App Server](https://learn.chatgpt.com/docs/app-server) over stdio. Initialize once, call `thread/start` on first contact, and persist the returned thread ID per context, binding, and sender. Use `turn/start` for subsequent messages and `thread/resume` after restart. Each binding gets a fresh conversation. Existing desktop chats are never attached implicitly.
4. **Respond.** Serialize turns per conversation while other chats proceed independently. Show typing while working. Send only the completed answer, quoting the triggering message. Keep tool calls and partial text local. Accept `/stop` immediately to interrupt the current turn and clear queued prompts. `/new` also starts fresh context. Neither command deletes history.
5. **Recover.** Maintain a durable inbox and outbox. Store the turn ID and a stable outbound ID before submitting the reply. Reconcile interrupted turns with Codex and uncertain sends with WhatsApp echoes or receipts. If unresolved, surface the uncertainty in `bot status` and require local review. Never replay a tool action or send blindly.

**Local bot interface.** Keep the WhatsApp session inside the daemon. A worker receives a scoped stream of `message` and `cancel` events and can return `typing`, `reply`, or `error` for a pending event ID. The daemon derives the destination, enforces a single final reply, and rejects stale, foreign, or cancelled IDs. Any language can implement this protocol. A sample exchange over newline-delimited JSON follows.

```jsonl
{"v":1,"type":"message","event_id":"e42","conversation":"c7","text":"What’s updawg?"}
{"v":1,"type":"reply","event_id":"e42","text":"Nothing much. What’s up with you?"}
```

**Local authority.** Run the model in a separate restricted environment with no access to the daemon control socket, session store, personal credentials, or unrelated projects. Allow conversation only by default. Fail closed if isolation cannot be applied. Grant project access locally and separately. Never let a WhatsApp message authorize shell execution, grant permissions, install tools, or change bindings. Tell participants that bound messages go to the chosen model provider.

## CLI contract

Define the command tree with [spf13/cobra](https://github.com/spf13/cobra) in `internal/cli`. Keep `-C/--context` on the root as a [persistent flag](https://cobra.dev/docs/how-to-guides/working-with-flags/). Define `-c` locally so login can use it for the new context name and messaging commands can use it for a group. Validate mutually exclusive targets before opening a session.

Use `RunE` handlers to call Go services and return errors. Let `cmd/updawg` format each error once and choose the exit code. Test help, flag conflicts, and JSON output with a fresh command tree and no WhatsApp connection.

For everyday messaging, use the CLI without a bot. These examples assume a linked personal context with its own daemon running.

```sh
updawg config switch -C personal
updawg chats -q "Sunday ride"
updawg rolodex add ride -T group -t '120363000000001@g.us'
updawg read -c '#ride' -l 10 --order asc
updawg search -c '#ride' -q 'meeting point'
updawg send -c '#ride' --reply-to M42 -m 'Still meeting at the west gate?' --dry-run
```

| Command | Behavior in 0.1 |
| --- | --- |
| `auth login -c NAME`, `auth status`, `auth logout` | Pair a fresh device and bootstrap history. Report paired, revoked, or unpaired separately from connectivity. Logout unlinks the device and retains local history. |
| `config contexts`, `config switch -C NAME`, `config info` | The first successful login becomes active. Elsewhere `-C/--context` overrides the active context for one invocation. Resolve it once, including for long-running commands. |
| `serve`, `status` | Maintain one connection, report readiness, backlog and last sync. Online operations need a running daemon. Offline reads remain available. |
| `bot bind/run/status/unbind` | Bind one bot to a verified DM, run its worker, inspect queue and failures, or revoke access and cancel pending jobs. Changes take effect immediately. |
| `chats [-q TEXT]`, `rolodex sync/list/add/remove` | Search known chats by name. Refresh contact and group suggestions separately from manually assigned aliases. List IDs and types. Removing an alias never edits a phone contact. |
| `read TARGET [-m ID]`, `recent`, `search -q TEXT [TARGET]` | Read a conversation or one message, show the latest visible message per chat, or search the local archive. Filter search by sender with `--from` and by RFC 3339 time with `--after` and `--before`. |
| `send TARGET -m TEXT [--reply-to ID] [--watch]` | Send native WhatsApp text. Preserve newlines and formatting characters, disable link previews, and reject empty messages. Validate quotes against the selected chat before sending. |
| `react TARGET -m ID -e EMOJI`, `react TARGET -m ID --remove` | Set or clear the caller’s reaction. Look up the original sender for group reactions. Refuse an unknown or deleted target. |
| `listen CHAT [--from USER] [--reply-to ID] [--after TOKEN]` | Emit the first matching inbound message as one JSON line. `--continuous` keeps streaming. `--timeout` is a total deadline in seconds. |
| `skill`, `skill --mode codex-project` | Print the skill or install it. Support Codex and Claude global and project modes, a version manifest, and explicit `--force` replacement. |
| `config purge -C NAME --confirm` | After logout and with the daemon stopped, remove that context’s local store and aliases. Show the path and estimated size without `--confirm`. Never delete remote messages. |

**Addressing.** TARGET means exactly one of `-u @maya` for a DM or `-c '#ride'` for a group. Both also accept a matching WhatsApp chat identifier (JID). A DM may use an international number like `+12025550123` if it resolves locally. CHAT accepts the same forms without a flag. Quote group aliases in the shell. For 0.1, outbound targets must be known locally.

Names are for discovery. Only user-pinned aliases, known IDs, or uniquely verified numbers can address writes. Two contacts called Maya produce two candidates. Never select the first match or merge identities by name. Trust a phone number and privacy ID (`@lid`) pairing only when whatsmeow verifies it. Renaming a group preserves its alias. A replacement group with the old name gets no alias. Manual sends and reactions support `--dry-run`.

**Reads.** Read, recent, and search work offline and send no read receipts. Report the last known sync time, even when no results match. History can be partial. Mirror [clacks recent](https://github.com/downstairs-dawgs/clacks/blob/835598caafb01cc758b06b753fdfd7dcb8d05a6e/src/slack_clacks/messaging/operations.py) by collecting distinct chats from newest-first pages until the limit or exhaustion. Group verified equivalent IDs together. Return up to 20 items by default, maximum 100. For read and search, issue opaque page cursors bound to the context and query. Select the newest messages for read and SQLite FTS5 hits ranked by relevance for search, then apply `--order asc|desc` within the page, newest first by default. A stale cursor requires restarting the query.

**Output.** Write one JSON object to stdout, except for streaming NDJSON, help, version, and printed skill text. `-o PATH` redirects results to a private file. Diagnostics and structured errors go to stderr. Show pairing material only on a controlling terminal. The following examples show a read result and a failed send.

```json
{
  "v": 1, "context": "personal",
  "data": {
    "messages": [{
      "chat_id": "120363000000001@g.us", "id": "M42",
      "sender_id": "12025550123@s.whatsapp.net", "from_me": false,
      "at": "2026-06-12T08:15:00Z", "kind": "text",
      "text": "Meet at the west gate", "reply_to": null
    }],
    "next_cursor": null
  },
  "source": {
    "scope": "local", "last_sync_at": "2026-06-12T08:16:00Z", "coverage": "partial"
  }
}
```

```json
{
  "v": 1, "context": "personal",
  "error": {
    "code": "send_unknown", "retryable": false,
    "message": "Check this chat before sending again."
  }
}
```

A message key is `(context ID, chat ID, message ID)`. Preserve case. Return media type and caption when available. Represent unavailable content explicitly. Suppress deleted payloads, including in direct lookups. A successful send returns `data.id`, `data.chat_id`, and `data.state="accepted"`. Acceptance does not prove delivery or reading. Preserve the ID and warn if saving local history failed. Never automatically resubmit an uncertain write. With `--watch`, capture a local event cursor before submission. Return it with the message ID so `listen --after TOKEN --reply-to ID` catches an immediate quoted reply.

| Exit | Meaning |
| --- | --- |
| 0 | Success, including an empty search |
| 1 / 2 | Unexpected failure / invalid arguments |
| 3 / 4 | Listen deadline reached / missing or revoked session |
| 5 / 6 | Missing, ambiguous, or mismatched target / invalid or expired continuation |
| 7 / 75 | Unknown write outcome / temporary failure safe to retry before submission |

## Build order and acceptance tests

Ship one `updawg` executable for macOS and Linux. Pin a tested whatsmeow revision. Keep transport, persistence, routing, CLI, and adapters in separate Go packages. No hosted relay is needed. The host must be awake and online for live replies.

1. **Deliver the first joke.** Pair by QR, receive a DM, and reply through the scripted worker. Test duplicate events, reconnect, backfill, outbound echoes, and unauthorized senders. A replayed question produces no second answer. An unbound chat produces zero worker events.
2. **Keep the conversation.** Add the Codex adapter. Pass the restart test, then test two simultaneous conversations, cancellation mid-turn, a crashed worker, and an expired session. Verify that a new sender cannot retrieve another sender’s private test phrase or trigger a local action.
3. **Finish the CLI.** Test aliases, ambiguous recipients, group quotes, offline search, reaction removal, cursor replay, and skill upgrades. Simulate lost acknowledgement and assert a single send attempt with exit 7. Run synthetic fixtures in CI and perform a separate opt-in smoke test on a linked test device.

**Storage.** Keep whatsmeow’s [session database](https://pkg.go.dev/go.mau.fi/whatsmeow/store/sqlstore) separate from the application database. Use one private directory per context, owner-only socket and files, and versioned migrations. Store chats, aliases, messages, search index, bindings, thread IDs, jobs, and outbound state. Commit a new message and its eligible job together. Keep pairing codes, keys, and message bodies out of logs. Skip view-once content, honor known expiry timers, and remove revoked content from search. Explain that a local purge cannot erase copies already sent to a model provider.

**Next release.** Add group bots gated by group ID, sender allowlist, and an explicit mention or reply. Give each group its own conversation with no DM history. Then add attachments and voice notes. Defer scheduling, self-chat routing, and remote deletion until their failure cases have tests.
