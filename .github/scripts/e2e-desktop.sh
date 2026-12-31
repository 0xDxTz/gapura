#!/usr/bin/env bash
# What somebody does who hosts a game for friends on Windows or macOS, against
# a fresh panel: create a Minecraft server, talk to it, restart the panel under
# it, back it up while it runs, stop it, restore it. Accepts Minecraft's EULA.
#
#   DATA=... RESTART='...' SETUP_CODE=ABCD-EFGH-IJKL .github/scripts/e2e-desktop.sh [http://127.0.0.1:8420]
#
# DATA is the data directory, RESTART the command that restarts the panel. The
# server is left running, with its id in the file $LEAVE when that is set.
set -euo pipefail

url=${1:-http://127.0.0.1:8420}
key='' id=''

step() { printf '\n== %s\n' "$*"; }
ok() { printf 'ok   %s\n' "$*"; }
fail() {
	printf 'FAIL %s\n' "$*" >&2
	[ -z "$id" ] || tail -n 40 "$DATA/node/run/$id/console.log" >&2 || true
	exit 1
}
is() { # what got want
	[ "$2" = "$3" ] || fail "$1: got '$2', want '$3'"
	ok "$1: $2"
}
api() { # METHOD path [json]
	# From a file, because Windows changes the character set of arguments.
	printf '%s' "${3:-}" | curl -fsS --max-time 60 -X "$1" -H "Authorization: Bearer $key" -H 'Content-Type: application/json' ${3:+--data-binary @-} "$url/api$2"
}
code() { # METHOD path [json]: only the status
	curl -sS -o "$answer" -w '%{http_code}' --max-time 60 -X "$1" -H "Authorization: Bearer $key" -H 'Content-Type: application/json' ${3:+--data "$3"} "$url/api$2"
}
json() { jq -r "$@" | tr -d '\r'; }
wait_for() { # seconds what command...
	local left=$(($1 * 2)) what=$2
	shift 2
	until "$@" >/dev/null 2>&1; do
		left=$((left - 1))
		[ "$left" -gt 0 ] || fail "timed out waiting for $what"
		sleep 0.5
	done
	ok "$what"
}
state() { api GET "/servers/$id" | json .state; }
in_state() { [ "$(state)" = "$1" ]; }
settled() { # like in_state, but gives up at once when it went wrong
	case $(state) in "$1") ;; install_failed | crashed) fail "the server is $(state)" ;; *) return 1 ;; esac
}
logged() { grep -qF -- "$1" "$DATA/node/run/$id/console.log"; }
stats() { api GET "/servers/$id" | json ".stats.$1 // 0"; }
backup_done() { [ "$(api GET "/servers/$id/backups" | json '.[0].state')" != running ]; }
answer=$(mktemp)
trap 'rm -f "$answer"' EXIT

step "Sign in"
wait_for 30 "the panel answers" curl -fsS "$url/healthz"
jar=$(mktemp)
curl -fsS -c "$jar" -H "Origin: $url" -H 'Content-Type: application/json' "$url/api/setup" \
	--data "$(jq -n --arg t "$SETUP_CODE" '{token: $t, username: "ci", email: "ci@example.com", password: "only for this run"}')" >/dev/null
key=$(curl -fsS -b "$jar" -H "Origin: $url" -H 'Content-Type: application/json' "$url/api/account/keys" --data '{"name":"ci"}' | json .key)
rm "$jar"
online() { [ "$(api GET /nodes | json '.[0].online')" = true ]; }
wait_for 20 "the local node is online" online
api GET /nodes | jq '.[0] | {system, info, stats}'
is isolation "$(api GET /nodes | json '.[0].info.isolation')" none
grep -q '^Games are not isolated' <<<"$(api GET /nodes | json '.[0].info.warnings[]')" || fail "it does not say that games are not isolated"

if [ "$(uname -s)" != Linux ]; then # where this script itself is tried out
	step "A game that only runs on Linux is refused at once"
	is status "$(code POST /servers '{"name":"no","template_id":"valheim","variables":{"SERVER_PASSWORD":"long enough"},"limits":{"memory_mb":1024,"disk_mb":1024}}')" 400
	grep -q 'has no server for' "$answer" || fail "the reason is $(cat "$answer")"
	json .message <"$answer"
fi

step "Install and start Minecraft"
id=$(api POST /servers '{"name":"Höhle für Freunde","template_id":"minecraft-paper","variables":{"EULA":"true"},"start_after_install":true,
	"limits":{"memory_mb":2048,"disk_mb":4096}}' | json .id)
wait_for 420 "it runs" settled running
port=$(api GET "/servers/$id" | json '.ports[0].port')
ok "port $port"
said_memory() { [ "$(stats memory_mb)" -gt 200 ]; }
wait_for 60 "its memory is measured" said_memory
is "player slots, asked from the game" "$(for _ in $(seq 60); do n=$(stats players.max); [ "$n" = 0 ] || break; sleep 1; done; echo "$n")" 20
api GET "/servers/$id" | jq -c .stats
api POST "/servers/$id/command" '{"command":"say grüße"}'
wait_for 20 "it hears commands, umlauts included" logged "grüße"

step "Restart the panel under it"
before=$(stats uptime_seconds)
$RESTART
wait_for 60 "the panel is back" curl -fsS "$url/healthz"
wait_for 30 "the server still runs" in_state running
is "times it was started" "$(grep -c 'Done (' "$DATA/node/run/$id/console.log")" 1
still() { [ "$(stats uptime_seconds)" -gt "$before" ]; }
wait_for 30 "it is the same process" still
api POST "/servers/$id/command" '{"command":"say after the restart"}'
wait_for 20 "it still hears commands" logged "after the restart"

step "Back up while it runs"
api POST "/servers/$id/backups" '{"name":"ci"}' >/dev/null
wait_for 120 "the backup is done" backup_done
api GET "/servers/$id/backups" | jq -c '.[0]'
is "the backup" "$(api GET "/servers/$id/backups" | json '.[0].state')" ready
bid=$(api GET "/servers/$id/backups" | json '.[0].id')

step "Stop"
api POST "/servers/$id/power" '{"action":"stop"}'
wait_for 90 "stopped" in_state offline
if logged "killing it"; then fail "it was killed instead of asked to stop"; fi
logged "Saving worlds" || logged "All dimensions are saved" || logged "Saving chunks" || fail "it did not save"
ok "it saved the world"

step "Names that lead somewhere else"
echo marker >"$DATA/marker.txt"
for name in '../../../marker.txt' '/../../../marker.txt'; do
	got=$(curl -sS -o "$answer" -w '%{http_code}' -H "Authorization: Bearer $key" -G --data-urlencode "path=$name" "$url/api/servers/$id/files/content")
	if [ "$got" = 200 ] && grep -q marker "$answer"; then fail "$name leads out"; fi
done
if [ "${OS:-}" = Windows_NT ]; then
	for name in '..\..\..\marker.txt' 'C:\Windows\win.ini' 'C:/Windows/win.ini' '\\localhost\c$\Windows\win.ini' 'server.jar:x' 'NUL' 'server.properties.'; do
		is "$name" "$(curl -sS -o "$answer" -w '%{http_code}' -H "Authorization: Bearer $key" -G --data-urlencode "path=$name" "$url/api/servers/$id/files/content")" 400
		is "writing $name" "$(curl -sS -o "$answer" -w '%{http_code}' -X PUT --data x -H "Authorization: Bearer $key" "$url/api/servers/$id/files/content?path=$(jq -rn --arg n "$name" '$n | @uri' | tr -d '\r')")" 400
	done
fi

step "Restore and start again"
api POST "/servers/$id/files/ops" '{"op":"delete","paths":["/world"]}'
api POST "/servers/$id/backups/$bid/restore" '{"wipe":true}'
world() { api GET "/servers/$id/files?path=/world" | jq -e '.entries | length > 0'; }
wait_for 60 "the world is back" world
idle() { [ "$(api GET "/servers/$id" | json '.busy // ""')" = "" ]; }
wait_for 60 "the restore is over" idle
api POST "/servers/$id/power" '{"action":"start"}'
wait_for 180 "it runs from the backup" settled running

step "Kill and start again"
api POST "/servers/$id/power" '{"action":"kill"}'
wait_for 30 "killed" in_state offline
api POST "/servers/$id/power" '{"action":"start"}'
wait_for 180 "the port and the world were free again" settled running
[ -z "${LEAVE:-}" ] || printf '%s' "$id" >"$LEAVE"
printf '\nAll checks passed.\n'
