#!/usr/bin/env bash
# Installs one panel with its node on this machine, checks that it works, and
# measures what it costs. Made for a fresh Ubuntu 24.04 machine you can throw
# away afterwards. docs/benchmarks.md explains the method.
#
#   sudo bench/run.sh gapura|pterodactyl|pelican|calagopus [result.json]
#
# pterodactyl-native, pelican-native and calagopus-native install the same
# without containers for the panel. They are not part of the comparison;
# docs/benchmarks.md says why.
#
# Needs curl, jq, python3, Google Chrome and, for Gapura, the files of a
# release in GAPURA_DIST. SETTLE, WINDOW and EVERY are in seconds, and so are
# the same three with USE_ in front, for the second part: one Minecraft server
# runs, its console is open, and somebody who is signed in keeps asking for its
# page (bench/use.py). By running this you accept the Minecraft EULA,
# https://aka.ms/MinecraftEULA. USE=no leaves the second part out.
set -euo pipefail
contender=${1:?which one: gapura, pterodactyl, pelican or calagopus}
result=$(realpath -m "${2:-$contender.json}")
cd "$(dirname "$0")"
export SETTLE=${SETTLE:-120} WINDOW=${WINDOW:-180} EVERY=${EVERY:-5} WARMUP=${WARMUP:-20}
USE_SETTLE=${USE_SETTLE:-180} USE_WINDOW=${USE_WINDOW:-300}
# Not a divisor of the five seconds between the requests, so that the samples fall anywhere between two of them.
USE_EVERY=${USE_EVERY:-3}
export STATE=${STATE:-/var/tmp/gapura-bench}

[ "$(id -u)" = 0 ] || { echo "Run this as root." >&2; exit 1; }
[ -f "install-$contender.sh" ] || { echo "There is no install-$contender.sh." >&2; exit 1; }
for tool in curl jq python3 google-chrome; do
	command -v "$tool" >/dev/null || { echo "$tool is needed but not installed." >&2; exit 1; }
done
mkdir -p "$STATE" "$(dirname "$result")"

step() { printf '\n== %s  (%s s)\n' "$*" "$SECONDS"; }

# Docker is there before the baseline, so that its own files and memory do not
# count for the panels that need it. Gapura does not, so there it is off.
step "Docker"
if [ "$contender" = gapura ]; then
	systemctl stop docker.socket docker.service containerd.service 2>/dev/null || true
else
	command -v docker >/dev/null || curl -fsSL https://get.docker.com/ | CHANNEL=stable bash
	systemctl enable --now docker
	docker version --format 'client {{.Client.Version}}, server {{.Server.Version}}'
	[ -z "$(docker ps -aq)" ] || { echo "There are containers already; use a fresh machine." >&2; exit 1; }
	# Some of GitHub's runners have a program of their own on port 443. It is not ours to stop, and another address for
	# the panel would be another setup, so such a machine is not used.
	taken() { ss -Hltnp '( sport = :80 or sport = :443 )'; }
	for _ in $(seq 15); do [ -n "$(taken)" ] || break; sleep 2; done
	[ -z "$(taken)" ] || { taken >&2; echo "Port 80 or 443 of this machine is taken; use another machine." >&2; exit 1; }
fi

step "Baseline"
./measure.sh baseline

step "Install $contender"
"./install-$contender.sh"
./measure.sh disk
login=$(jq -r .login "$STATE/product.json")

step "First visit to $login"
python3 page-weight.py "$login" >"$STATE/page.json"
jq -c 'del(.list)' "$STATE/page.json"

step "$WARMUP requests, then $SETTLE s of rest"
for _ in $(seq "$WARMUP"); do curl -fsSL -o /dev/null "$login"; done
sleep "$SETTLE"

step "Sample for $WINDOW s"
./measure.sh sample

# What was true before the window should be true after it.
step "Still working?"
curl -fsSL -o /dev/null "$login"

step "Result"
jq -n --arg contender "$contender" --arg date "$(date -u +%FT%TZ)" --arg kernel "$(uname -r)" \
	--arg os "$(sed -n 's/^PRETTY_NAME="\(.*\)"$/\1/p' /etc/os-release)" --arg image "${ImageVersion:-}" \
	--arg cpu "$(sed -n 's/^model name.*: //p' /proc/cpuinfo | head -n 1)" --argjson cpus "$(nproc)" \
	--argjson memory "$(awk '/^MemTotal/{print $2 * 1024}' /proc/meminfo)" \
	--argjson settle "$SETTLE" --argjson window "$WINDOW" --argjson every "$EVERY" --argjson warmup "$WARMUP" \
	--slurpfile product "$STATE/product.json" --slurpfile disk "$STATE/disk.json" \
	--slurpfile page "$STATE/page.json" --slurpfile sample "$STATE/sample.json" '{
		contender: $contender, date: $date,
		machine: {os: $os, kernel: $kernel, runner_image: $image, cpu: $cpu, cpus: $cpus, memory: $memory},
		settings: {settle_s: $settle, window_s: $window, every_s: $every, warmup_requests: $warmup},
		product: $product[0], disk: $disk[0], page: $page[0]
	} + $sample[0]' >"$result"
jq '{contender, product: .product.versions, metrics, check, disk: .disk.added}' "$result"

case $contender in *-native) USE=no ;; esac
[ "${USE:-yes}" = yes ] || exit 0
step "A game server, its console, and somebody who watches"
rm -f "$STATE"/{game,ready,session.json}
# Plain "python3 use.py" in the background, so that $! is the one that signals go to.
python3 use.py "$contender" "$login" &
client=$!
trap 'kill "$client" 2>/dev/null || true' EXIT
until [ -e "$STATE/ready" ]; do
	kill -0 "$client" 2>/dev/null || { wait "$client" || true; echo "The game server could not be used." >&2; exit 1; }
	[ "$SECONDS" -lt 2400 ] || { echo "Gave up waiting for the game server." >&2; exit 1; }
	sleep 1
done

step "In use for $USE_SETTLE s, then a sample for $USE_WINDOW s"
sleep "$USE_SETTLE"
kill -USR1 "$client" # count from here
CLIENT=$client WINDOW=$USE_WINDOW EVERY=$USE_EVERY ./measure.sh use
kill -TERM "$client" # writes down what it did, after one more command in the console
wait "$client" || { echo "The console or the page did not work until the end." >&2; exit 1; }
trap - EXIT

step "Result in use"
jq --argjson settle "$USE_SETTLE" --argjson window "$USE_WINDOW" --argjson every "$USE_EVERY" \
	--slurpfile use "$STATE/use.json" --slurpfile session "$STATE/session.json" \
	'.use = {settings: {settle_s: $settle, window_s: $window, every_s: $every}, session: $session[0]} + $use[0]' "$result" >"$result.new"
mv "$result.new" "$result"
jq '.use | {metrics, check, session}' "$result"
