#!/usr/bin/env bash
# Installs, starts, uses, stops and restarts one real game server through the
# API, the way its owner would. It needs root, a machine to throw away and up to
# 70 GB of disk, so it runs on CI and not on a laptop.
#
#   sudo JOIN=./join .github/scripts/verify-template.sh ./gapura valheim
#
# JOIN is the program from tests/joins/join, which comes in as a player would. WORK is where the servers go, OUT where logs and result.md are left.
set -euo pipefail

gapura=$1 id=$2
work=${WORK:-/srv/gapura-verify} out=${OUT:-$PWD/verify-$id}
url=http://127.0.0.1:22599
key='' panel='' server='' failed=0
mkdir -p "$work" "$out"

# ---------- what each game is tested with ----------

vars='{}'            # settings that differ from the defaults
memory=32768         # limit in MB, more than a runner has: it is measured, not enforced
password=''          # that players need
command='' answer='' # typed into the console, and what must come back
save=''              # must exist after a stop, relative to the server directory
install_wait=1500 ready_wait=600
case $id in
valheim)
	vars='{"SERVER_PASSWORD": "only-for-this-run"}'
	save='saves/worlds_local/Dedicated/*.db2'
	;;
project-zomboid)
	vars='{"ADMIN_PASSWORD": "only-for-this-run"}'
	memory=8192 ready_wait=1200
	command=players answer='Players connected'
	save='Zomboid/Saves/Multiplayer/server/*'
	;;
palworld)
	vars='{"ADMIN_PASSWORD": "only-for-this-run", "SERVER_PASSWORD": "a,b c"}'
	command=players answer='"players"'
	save='Pal/Saved/SaveGames/0/*/Level.sav'
	;;
terraria | terraria-tshock | mumble)
	password=only-for-this-run
	vars='{"SERVER_PASSWORD": "only-for-this-run"}'
	;;
garrys-mod) command=status answer='hostname: Gapura CI' ;;
counter-strike-2) command=status answer='Gapura CI' install_wait=2100 ;;
rust)
	vars='{"WORLD_SIZE": "1000", "MAP_SEED": "1234", "RCON_PASSWORD": "only-for-this-run"}'
	command=status answer='hostname: Gapura CI'
	save='server/main/*.sav'
	ready_wait=900
	;;
satisfactory) save='.config/Epic/FactoryGame/Saved/SaveGames/server/*.sav' ;;
seven-days-to-die)
	command=gettime answer='Day [0-9]+'
	save='data/Saves/Navezgane/*/main.ttw'
	;;
ark-survival-evolved)
	vars='{"ADMIN_PASSWORD": "only-for-this-run"}'
	command=listplayers answer='No Players Connected'
	save='ShooterGame/Saved/SavedArks/TheIsland.ark'
	ready_wait=900
	;;
minecraft-velocity)
	vars='{"ONLINE_MODE": "false"}'
	memory=1024
	;;
minecraft-*)
	if [ "${ACCEPT_MINECRAFT_EULA:-}" != true ]; then
		echo "Minecraft servers only start for people who accept https://aka.ms/MinecraftEULA; whoever runs this has to say so."
		exit 1
	fi
	# Our players have no account at Mojang or Microsoft.
	vars='{"EULA": "true", "ONLINE_MODE": "false"}'
	memory=4096
	command=list answer='players online'
	save='world/level.dat'
	[ "$id" != minecraft-bedrock ] || save='worlds/*/level.dat'
	;;
esac

[ -z "${SETTINGS:-}" ] || vars=$(jq -cn --argjson a "$vars" --argjson b "$SETTINGS" '$a + $b')

# ---------- helpers ----------

note() { printf '%s\n' "$*" | tee -a "$out/result.md"; }
pass() { note "- ok: $*"; }
bad() {
	note "- **FAILED: $***"
	failed=1
}
die() {
	bad "$*"
	exit 1
}
api() { # METHOD path [json]
	curl -sS --fail-with-body --max-time 60 -X "$1" -H "Authorization: Bearer $key" -H 'Content-Type: application/json' \
		${3:+--data "$3"} "$url/api$2"
}
state() { api GET "/servers/$server" | jq -r .state; }
power() { api POST "/servers/$server/power" "{\"action\": \"$1\"}"; }
console() { jq -r .text "$work/node/run/$server/console.log" 2>/dev/null || true; }
lines() { console | wc -l; }
keep_log() { cp "$work/node/run/$server/console.log" "$out/$1.jsonl" 2>/dev/null && console >"$out/$1.log"; }

# somebody_plays WHEN: a client comes in as a player does, or as far as one gets
# without an account. A template counts as tested only when that works.
somebody_plays() {
	local line args=() java=''
	[ -n "${JOIN:-}" ] || return 0
	while read -r line; do args+=(-port "$line"); done < <(api GET "/servers/$server" | jq -r '.ports[] | "\(.name)=\(.port)"')
	java=$(compgen -G "$work/node/runtimes/java-*/bin/java" | tail -n 1 || true)
	# Not over loopback, where some games keep silent.
	if "$JOIN" -template "$id" -host "$(hostname -I | cut -d' ' -f1)" "${args[@]}" -password "$password" ${java:+-java "$java"} >"$out/join.txt" 2>&1; then
		while read -r line; do pass "$1: $line"; done <"$out/join.txt"
	elif [ "$id" = minecraft-bedrock ] && [ "$1" = 'started again at once' ] && ! console | tail -n +"$again" | grep -q 'Accepting clients on'; then
		# Expected until the branch fix-bedrock-port is in; see tests/joins/bedrock_test.go.
		note "- expected failure: $1, Bedrock runs without its TCP port: $(tail -n 1 "$out/join.txt" | cut -c1-200)"
	else
		while read -r line; do bad "$1: $line"; done <"$out/join.txt"
	fi
}

# shellcheck disable=SC2317,SC2329 # called by the trap below
finish() {
	code=$?
	if [ -n "$server" ]; then
		keep_log last || true
		(cd "$work/node/volumes/$server" && find . -type f -newer "$out/.start" | sed -n 1,400p) >"$out/files.txt" 2>/dev/null || true
		mkdir -p "$out/logs"
		find "$work/node/volumes/$server" -name '*.log' -newer "$out/.start" -size -4096k -exec cp --backup=numbered {} "$out/logs/" \; || true
	fi
	if [ "$code" != 0 ] && [ -n "$server" ]; then console | tail -n 80; fi
	[ -z "$server" ] || api POST "/servers/$server/power" '{"action": "kill"}' >/dev/null 2>&1 || true
	[ -z "$panel" ] || kill "$panel" 2>/dev/null || true
	chmod -R a+rX "$out"
}
trap finish EXIT

# until_state SECONDS WANTED: prints how long it took; stops early when it cannot come any more.
until_state() {
	local begin=$SECONDS now
	while :; do
		# Servers may not swap, but a runner has less memory than the larger games need.
		systemctl set-property --runtime "gapura-$server.service" MemorySwapMax=infinity 2>/dev/null || true
		now=$(state || echo unreachable)
		case $now in
		"$2") echo $((SECONDS - begin)) && return ;;
		crashed | install_failed) echo "$now" && return 1 ;;
		offline) [ $((SECONDS - begin)) -lt 5 ] || { echo "$now" && return 1; } ;;
		esac
		[ $((SECONDS - begin)) -lt "$1" ] || { echo "still $now after $1 s" && return 1; }
		if [ $(((SECONDS - begin) % 60)) -lt 2 ]; then
			echo "  $now, $(df -h --output=avail "$work" | tail -n 1 | xargs) free: $(console | tail -n 1 | cut -c1-150)" >&2
		fi
		sleep 2
	done
}

# ---------- the panel ----------

note "## $id"
[ "$id" != seven-days-to-die ] || note "- Epic's login answers $(curl -s -m 15 -o /dev/null -w '%{http_code}' -X POST https://api.epicgames.dev/auth/v1/accounts/deviceid) to this machine; 415 is normal, anything else means it is refused"
"$gapura" serve --data "$work" --listen 127.0.0.1:22599 --sftp-listen '' --public-host 127.0.0.1 >"$out/panel.log" 2>&1 &
panel=$!
curl -fsS --retry 20 --retry-delay 1 --retry-connrefused "$url/healthz" >/dev/null
code=$(sed -n 's/.*Setup code: //p' "$out/panel.log")
jar=$(mktemp)
curl -sS --fail-with-body -c "$jar" -H "Origin: $url" -H 'Content-Type: application/json' "$url/api/setup" \
	--data "{\"token\": \"$code\", \"username\": \"ci\", \"email\": \"ci@example.com\", \"password\": \"only for this run\"}" | jq -c "{username, code, message}"
key=$(curl -fsS -b "$jar" -H "Origin: $url" -H 'Content-Type: application/json' "$url/api/account/keys" --data '{"name": "ci"}' | jq -r .key)
rm "$jar"
until [ "$(api GET /nodes | jq '.[0].online')" = true ]; do sleep 1; done
node=$(api GET /nodes | jq -r '.[0].id')

# ---------- install ----------

template=$(api GET "/templates/$id")
# Not the default ports: a game that ignores its settings must not get away with it.
ports=$(jq '[.ports | to_entries[] | select((.value.offset // 0) == 0) | {(.value.name): (22500 + 10 * .key)}] | add' <<<"$template")
created=$(api POST /servers "$(jq -n --arg id "$id" --argjson vars "$vars" --argjson ports "$ports" --argjson memory "$memory" --arg node "$node" \
	'{name: "Gapura CI", description: "", template_id: $id, node_id: $node, variables: $vars, ports: $ports, limits: {memory_mb: $memory}}')") || die "the panel refused the server: $created"
server=$(jq -r .id <<<"$created")
root=$work/node/volumes/$server
took=$(until_state "$install_wait" offline) || { keep_log install; die "installation: $took"; }
keep_log install
if [ "$took" -lt 5 ] && [ -z "$(ls -A "$root")" ]; then die "nothing was installed"; fi
pass "installed in $took s, $(du -sh "$root" | cut -f1)"

# ---------- start ----------

# What the game is linked against and this machine does not have.
find "$root" -name '*.so*' -type f -exec sh -c 'ldd "$1" 2>/dev/null | sed -n "s|^[[:space:]]*\(lib[^ ]*\) => not found|$1 needs \1|p"' _ {} \; |
	sed "s|$root/||" | grep -v '^\.steamcmd' | while read -r file needs lib; do
	[ -n "$(find "$root" -name "$lib" -print -quit)" ] || echo "$file $needs $lib"
done >"$out/missing-libraries.txt" || true

touch "$out/.start"
power start
if ! took=$(until_state "$ready_wait" running); then
	console | grep -q NoLoginTicket || die "start: $took"
	note "- note: Epic refuses the login from here; going on without it"
	power stop || true
	api PATCH "/servers/$server" '{"variables": {"EPIC": "false"}}' >/dev/null
	power start
	took=$(until_state "$ready_wait" running) || die "start: $took"
fi
pass "ready after $took s"

listens() { # protocol port
	ss -H -ln "--$1" | awk '{print $4}' | grep -qE ":$2\$"
}
sleep 5
while read -r name protocol port; do
	[ "$protocol" != both ] || protocol='tcp udp'
	for p in $protocol; do
		for _ in $(seq 15); do
			if listens "$p" "$port"; then break; fi
			sleep 2
		done
		if listens "$p" "$port"; then
			pass "port $name listens on $port/$p"
		elif [ "$id $p" = 'minecraft-bedrock udp' ]; then
			note "- note: port $name listens on $port/udp only while somebody plays; the client below needs it"
		elif [ "$port" = 22500 ]; then
			bad "port $name does not listen on $port/$p"
		else
			note "- note: port $name does not listen on $port/$p"
		fi
	done
done < <(api GET "/servers/$server" | jq -r '.ports[] | "\(.name) \(.protocol) \(.port)"')
ss -H -lntup >"$out/sockets.txt"

if jq -e .query <<<"$template" >/dev/null; then
	for _ in $(seq 30); do
		players=$(api GET "/servers/$server" | jq -c '.stats.players // empty')
		[ -z "$players" ] || break
		sleep 3
	done
	if [ -n "$players" ]; then pass "player query answers $players"; else bad "the player query gets no answer"; fi
fi
if [ "$(jq -r '.query.type // empty' <<<"$template")" = source ]; then
	# The same question without the panel in between; some games ignore it on loopback.
	port=$(api GET "/servers/$server" | jq --arg n "$(jq -r .query.port <<<"$template")" '.ports[] | select(.name == $n).port')
	for host in 127.0.0.1 "$(hostname -I | cut -d' ' -f1)"; do
		python3 - "$host" "$port" <<'PY' || true
import socket, sys
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
s.settimeout(3)
ask = b"\xff\xff\xff\xffTSource Engine Query\x00"
for i in range(3):
    s.sendto(ask, (sys.argv[1], int(sys.argv[2])))
    try:
        b = s.recv(4096)
    except OSError as e:
        print(sys.argv[1:], e)
        continue
    print(sys.argv[1:], b[:120])
    if b[4:5] == b"A":
        ask = ask[:25] + b[5:9]
PY
	done >"$out/query.txt"
	if grep -q 'Gapura CI' "$out/query.txt"; then pass "it goes by the name it was given"; else bad "its name is not the one it was given"; fi
fi

if [ -n "$command" ]; then
	before=$(lines)
	api POST "/servers/$server/command" "$(jq -n --arg c "$command" '{command: $c}')"
	said=''
	for _ in $(seq 15); do
		sleep 2
		said=$(console | tail -n +$((before + 2)) | grep -m 1 -E "$answer" || true)
		[ -z "$said" ] || break
	done
	if [ -n "$said" ]; then pass "console command \`$command\` answers \`${said:0:80}\`"; else bad "no answer to the console command $command"; fi
fi
# Some games have no world until a player has set the server up.
if [ "$id" = satisfactory ]; then
	ask() { # FUNCTION JSON [token]
		curl -sSk --max-time 60 -H 'Content-Type: application/json' ${3:+-H "Authorization: Bearer $3"} \
			--data "{\"function\": \"$1\", \"data\": $2}" https://127.0.0.1:22500/api/v1
	}
	token=$(ask PasswordlessLogin '{"MinimumPrivilegeLevel": "InitialAdmin"}' | jq -r .data.authenticationToken)
	token=$(ask ClaimServer '{"ServerName": "Gapura CI", "AdminPassword": "only-for-this-run"}' "$token" | jq -r .data.authenticationToken)
	cp "$root/CommunityResources/DedicatedServerAPIDocs.md" "$out/" || true
	game='{"SessionName": "CI", "MapName": "Persistent_Level", "StartingLocation": "GrassFields", "bSkipOnboarding": true}'
	for _ in $(seq 8); do
		ask CreateNewGame "{\"NewGameData\": $game}" "$token" >"$out/new-game.json"
		# Newer versions insist on more fields; empty ones mean the defaults.
		field=$(grep -oE 'Missing JSON value named [A-Za-z]+' "$out/new-game.json" | head -n 1 | sed 's/.* //' || true)
		[ -n "$field" ] || break
		game=$(jq -c --arg f "$field" '. + {($f): {}}' <<<"$game")
	done
	note "- new game: \`$game\` answered \`$(head -c 300 "$out/new-game.json")\`"
	sleep 60
	ask QueryServerState '{}' "$token" >"$out/state.json"
	token=$(ask RunCommand '{"Command": "server.GenerateAPIToken"}' "$token" | jq -r .data.commandResult | grep -oE '[A-Za-z0-9+/=_-]{20,}\.[A-Za-z0-9+/=_.-]+' | head -n 1 || true)
	[ -n "$token" ] || bad "the game gave no API token"
	api PATCH "/servers/$server" "{\"variables\": {\"API_TOKEN\": \"$token\"}}" >/dev/null
	note "- claimed it and began a game: $(jq -c '.data.serverGameState | {activeSessionName, isGameRunning, playerLimit, totalGameDuration}' "$out/state.json")"
fi

somebody_plays 'first start'

memory_peak=$(cat "/sys/fs/cgroup$(systemctl show "gapura-$server.service" --property=ControlGroup --value 2>/dev/null)/memory.peak" 2>/dev/null || echo 0)
note "- peak memory with file cache $((memory_peak >> 20)) MB, uses $(api GET "/servers/$server" | jq -r '"\(.stats.memory_mb) MB, \(.stats.processes) processes"')"

# ---------- stop ----------

sleep 20
keep_log run
touch "$out/.stop"
power stop
took=$(until_state 300 offline) || die "stop: $took"
keep_log stop
if console | grep -q 'Did not stop within'; then
	bad "it had to be killed after $took s"
else
	pass "stopped by itself in $took s: $(console | tail -n 1)"
fi
if [ -n "$save" ]; then
	mapfile -t files < <(cd "$root" && compgen -G "$save" | head -n 3)
	if [ "${#files[@]}" -gt 0 ]; then
		when='not written while stopping'
		[ -z "$(cd "$root" && find "${files[@]}" -newer "$out/.stop" -print -quit)" ] || when='written while stopping'
		pass "saved \`${files[*]}\`, $when"
	else
		bad "there is no $save"
	fi
fi

# ---------- and again ----------

again=$(($(lines) + 1))
power start
took=$(until_state "$ready_wait" running) || die "second start: $took"
pass "second start ready after $took s"
sleep 5
somebody_plays 'started again at once'
if [ "$id" = satisfactory ]; then
	sleep 60 # loads the world
	touch "$out/.stop"
	power stop
	took=$(until_state 300 offline) || die "second stop: $took"
	if [ "$root/.config/Epic/FactoryGame/Saved/SaveGames/server/saved_by_panel.sav" -nt "$out/.stop" ]; then
		pass "with an API token the world is saved before the stop, which took $took s"
	else
		bad "the world was not saved before the stop"
	fi
fi
exit "$failed"
