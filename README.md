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
