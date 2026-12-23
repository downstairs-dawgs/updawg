#!/bin/sh
# Build and run the public CLI in a disposable offline context.
set -eu
cd "$(dirname "$0")/.."
dir=$(mktemp -d /tmp/updawg.XXXXXXXX)
daemon=
worker=
cleanup() {
    if [ -n "$worker" ]; then kill "$worker" 2>/dev/null || true; wait "$worker" || true; fi
    if [ -n "$daemon" ]; then kill "$daemon" 2>/dev/null || true; wait "$daemon" || true; fi
    rm -rf "$dir"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

go build -o "$dir/updawg" ./cmd/updawg
export HOME="$dir/home"
"$dir/updawg" --version | grep -q '^updawg '
"$dir/updawg" skill | cmp - .agents/skills/updawg/SKILL.md
"$dir/updawg" skill -m universal >/dev/null
"$dir/updawg" skill --check -m universal | grep -q '"current":true'
cli() { "$dir/updawg" -D "$dir/state" "$@"; }

start() {
    "$dir/updawg" -D "$dir/state" serve &
    daemon=$!
    attempts=0
    until cli status >/dev/null 2>&1; do
        kill -0 "$daemon"
        attempts=$((attempts+1))
        [ "$attempts" -lt 50 ] || exit 1
        sleep 0.1
    done
    "$dir/updawg" -D "$dir/state" bot run scripted &
    worker=$!
}

ask() {
    printf 'You: %s\n' "$2"
    if [ "$#" -eq 4 ]; then
        cli demo receive --chat pack@g.us --from "$4" --id "$1" -m "$2" >/dev/null
    else
        cli demo receive --id "$1" -m "$2" >/dev/null
    fi
    attempts=0
    while :; do
        kill -0 "$worker"
        if [ "$#" -eq 4 ]; then
            reply=$(cli read -c '#pack' -l 1)
        else
            reply=$(cli read -u @me -l 1)
        fi
        case "$reply" in
            *'"from_me":true'*"\"text\":\"$3\""*"\"reply_to\":\"$1\""*) break ;;
        esac
        attempts=$((attempts+1))
        if [ "$attempts" -ge 50 ]; then
            echo "Unexpected reply: $reply" >&2
            cli bot status >&2
            exit 1
        fi
        sleep 0.1
    done
    printf 'Bot: %s\n' "$3"
}

cli config init lab --demo >/dev/null
cli demo receive -m hello >/dev/null
cli rolodex add me -T user -t alice@s.whatsapp.net >/dev/null
cli bot bind scripted -u @me >/dev/null
start
sent=$(cli send -u @me -m greeting --watch)
echo "$sent" | grep -q '"reaction_cursor":0'
target=$(printf '%s' "$sent" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
cli demo react -m "$target" -e yes >/dev/null
cli listen @me --reactions --reply-to "$target" --after 0 --timeout 2 | grep -q '"emoji":"yes"'
cli read -u @me -m "$target" | grep -q '"emoji":"yes"'
cli demo react -m "$target" --remove >/dev/null
cli read -u @me -m "$target" | grep -q '"reactions":\[\]'
ask first "What's updawg?" 'Nothing much. What’s up with you?'
ask second 'Name the release Nothing much' 'Got it.'
cli demo receive --chat pack@g.us -m hello >/dev/null
cli rolodex add pack -T group -t pack@g.us >/dev/null
cli bot bind scripted -c '#pack' >/dev/null
ask pack-one 'Rex, name the release Nothing much' '`[rex]` Got it.' alice@lid
kill "$worker"; wait "$worker"; worker=
kill "$daemon"; wait "$daemon"; daemon=
echo 'Restarting daemon and bot.'
start
ask third 'What did we name the release?' 'Nothing much'
cli demo receive --id third -m 'duplicate' | grep -q '"inserted":false'
ask pack-two 'Rex, what did we name the release?' '`[rex]` Nothing much' bob@lid
cli bot unbind scripted -c '#pack' >/dev/null
echo 'Offline smoke test passed.'
