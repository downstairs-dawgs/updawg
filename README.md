# updawg

Whatsapp dawg?

*The cat speaks WhatsApp. The dog knows who to wake up.*

A Go CLI for WhatsApp, inspired by [clacks](https://github.com/downstairs-dawgs/clacks). The first build supports offline contexts, aliases and full-text search.

[Read the spec for 0.1, **Nothing much**.](spec.md)

## Offline demo

Use Go 1.26 or newer. Demo contexts accept synthetic messages only.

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
