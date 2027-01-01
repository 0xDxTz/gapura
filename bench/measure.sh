#!/usr/bin/env bash
# Measures whatever is installed; it treats every panel the same way.
#
#   measure.sh baseline   before anything is installed
#   measure.sh disk       after the installation
#   measure.sh sample     when it has come to rest
#   measure.sh use        while a game runs and somebody watches it
#
# Processes are found by control group, not by name: everything in a container,
# in the service of a node or in the one of Gapura belongs to the product, and
# so do the short-lived ones these start. Whatever else appeared since the
# baseline is listed under "strays", to show that nothing was missed.
#
# In use, the game itself does not count, for anybody: its container, or what
# its unit holds besides the shim of Gapura. What the panel keeps running next
# to that one game is counted on its own, as the "helper": the shim of Gapura,
# or the shim of containerd and Docker's proxies for the ports of the game.
set -euo pipefail
export LC_ALL=C
state=${STATE:?} cg=/sys/fs/cgroup

product_groups() {
	local g
	for g in "$cg"/system.slice/docker-*.scope "$cg"/system.slice/{wings,gapura}.service "$cg"/gapura.slice; do
		[ ! -d "$g" ] || echo "$g"
	done
	# Only an installation without containers has more: its web server, PHP, database and so on.
	# shellcheck disable=SC2013 # words, not lines
	[ ! -f "$state/units" ] || for g in $(cat "$state/units"); do echo "$cg/system.slice/$g.service"; done
}
docker_groups() {
	local g
	for g in "$cg"/system.slice/{docker,containerd}.service; do [ ! -d "$g" ] || echo "$g"; done
}
pids() { # group... (nothing given: nothing printed)
	[ $# = 0 ] || find "$@" -name cgroup.procs -exec cat {} + 2>/dev/null | sort -n
}
field() { # Pss|SwapPss|Rss pid...: the sum in bytes; processes that just ended count as nothing
	local name=$1
	shift
	[ $# -gt 0 ] || { echo 0; return; }
	{ cat "${@/%//smaps_rollup}" 2>/dev/null || true; } | awk -v name="$name:" '$1 == name {sum += $2} END {printf "%.0f\n", sum * 1024}'
}
cpu_us() { # group...
	local g
	for g in "$@"; do cat "$g/cpu.stat"; done | awk '/^usage_usec/{sum += $2} END {printf "%.0f\n", sum}'
}
cgroup_memory() { # group...: the kernel's own bookkeeping, as JSON
	local g
	for g in "$@"; do
		sed 's/^/stat /' "$g/memory.stat"
		echo "stat current $(cat "$g/memory.current")"
	done | awk '$2 ~ /^(anon|shmem|file|file_mapped|kernel|current)$/ {s[$2] += $3}
		END {printf "{\"anon\": %.0f, \"shmem\": %.0f, \"file\": %.0f, \"file_mapped\": %.0f, \"kernel\": %.0f, \"current\": %.0f}\n",
			s["anon"], s["shmem"], s["file"], s["file_mapped"], s["kernel"], s["current"]}'
}
without() { # pid...: the pids from stdin that are not among them
	if [ $# = 0 ]; then cat; else grep -vxFf <(printf '%s\n' "$@") || true; fi
}
ticks_us() { # pid...: the processor time of these so far
	local p stat sum=0
	for p in "$@"; do
		stat=$(cat "/proc/$p/stat") || { echo "Process $p has ended." >&2; return 1; }
		stat=${stat##*) }
		# shellcheck disable=SC2086 # split on purpose
		set -- $stat
		sum=$((sum + ${12} + ${13}))
	done
	echo $((sum * 1000000 / $(getconf CLK_TCK)))
}
find_game() { # the control group of the one game server, whose id bench/use.py wrote down
	local id container
	id=$(cat "$state/game")
	if [ -d "$cg/gapura.slice/gapura-$id.service" ]; then
		echo "$cg/gapura.slice/gapura-$id.service"
		return
	fi
	container=$(docker ps -q --no-trunc --filter "name=$id")
	if [ -z "$container" ] || [ ! -d "$cg/system.slice/docker-$container.scope" ]; then
		echo "The game is not running." >&2
		return 1
	fi
	echo "$cg/system.slice/docker-$container.scope"
}
find_helpers() { # group-of-the-game: the processes that are there because of it and are not the game
	local id address p
	case $1 in
	*/gapura.slice/*)
		for p in $(pids "$1"); do
			case "$(tr '\0' ' ' 2>/dev/null <"/proc/$p/cmdline")" in "/usr/local/bin/gapura shim "*) echo "$p" ;; esac
		done
		;;
	*)
		id=${1##*/docker-}
		id=${id%.scope}
		address=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "$id" | tr -d ' ')
		for p in $(pids "${docker[@]}"); do
			case " $(tr '\0' ' ' 2>/dev/null <"/proc/$p/cmdline")" in
			*"containerd-shim"*" -id $id "* | *"docker-proxy"*" -container-ip $address "*) echo "$p" ;;
			esac
		done
		;;
	esac
}
available() { awk '/^MemAvailable/{print $2 * 1024}' /proc/meminfo; }
median() { sort -n | awk '{v[NR] = $1} END {printf "%.0f\n", NR % 2 ? v[(NR + 1) / 2] : (v[NR / 2] + v[NR / 2 + 1]) / 2}'; }
everybody() { # pid and start time of all processes with memory of their own
	local p stat
	for p in /proc/[0-9]*; do
		[ -s "$p/cmdline" ] || [ -n "$(tr -d '\0' 2>/dev/null <"$p/cmdline")" ] || continue
		stat=$(cat "$p/stat" 2>/dev/null) || continue
		stat=${stat##*) }
		# shellcheck disable=SC2086 # split on purpose
		set -- $stat
		echo "${p#/proc/} ${20}"
	done
}

# Every place one of the three writes to. /var/lib/docker was there before; only the difference counts.
places=(
	/var/lib/docker /var/lib/containerd
	/usr/local/bin/wings /srv/pterodactyl /opt/pterodactyl /etc/pterodactyl /var/lib/pterodactyl /var/log/pterodactyl
	/opt/pelican /etc/pelican /var/lib/pelican /var/log/pelican
	/usr/local/bin/gapura /etc/gapura /var/lib/gapura
	/etc/systemd/system/wings.service /etc/systemd/system/gapura.service
	/var/www /var/lib/mysql /var/lib/redis /root/.cache/composer
)
disk() {
	local place
	sync
	for place in "${places[@]}"; do
		[ -e "$place" ] || continue
		# Blocks in use, one file system: a running container's view of its files is not a second copy.
		echo "$(du -sx -B1 "$place" | cut -f1) $place"
	done | jq -Rn '[inputs | split(" ") | {(.[1]): (.[0] | tonumber)}] | add // {}'
}
used() { df -B1 --output=used / | tail -n 1 | tr -d ' '; }

case ${1:-} in
baseline)
	everybody >"$state/processes"
	for _ in $(seq 10); do available && sleep 1; done | median >"$state/available"
	mapfile -t docker < <(docker_groups)
	mapfile -t p < <(pids "${docker[@]}")
	field Pss "${p[@]/#//proc/}" >"$state/docker-pss"
	disk >"$state/places"
	used >"$state/used"
	echo "available $(cat "$state/available"), Docker $(cat "$state/docker-pss")"
	;;
disk)
	disk | jq --slurpfile before "$state/places" --argjson used "$(($(used) - $(cat "$state/used")))" '
		with_entries(.value -= ($before[0][.key] // 0)) | with_entries(select(.value != 0))
		| {added: ([.[]] | add // 0), places: ., file_system_grew_by: $used}' | tee "$state/disk.json"
	;;
sample | use)
	mode=$1 game='' helpers=()
	mapfile -t docker < <(docker_groups)
	if [ "$mode" = use ]; then
		game=$(find_game)
		mapfile -t helpers < <(find_helpers "$game" | sort -n)
		[ ${#helpers[@]} -gt 0 ] || { echo "No process looks after the game?" >&2; exit 1; }
		# The slice of Gapura holds nothing but games.
		counted() { product_groups | grep -vxF -e "$game" -e "$cg/gapura.slice"; }
	else
		counted() { product_groups; }
	fi
	mapfile -t product < <(counted)
	[ ${#product[@]} -gt 0 ] || { echo "Nothing is installed." >&2; exit 1; }
	containers=0
	if [ -S /run/docker.sock ] && systemctl is-active --quiet docker; then containers=$(docker ps -q | wc -l); fi

	begin=${EPOCHREALTIME/./}
	cpu=$(cpu_us "${product[@]}") docker_cpu=$(cpu_us "${docker[@]}")
	helper_cpu=$(ticks_us "${helpers[@]}") game_cpu=0
	[ -z "$game" ] || game_cpu=$(cpu_us "$game")
	for ((i = 0; i <= WINDOW / EVERY; i++)); do
		left=$((begin + i * EVERY * 1000000 - ${EPOCHREALTIME/./}))
		[ "$left" -le 0 ] || sleep "$((left / 1000000)).$(printf %06d $((left % 1000000)))"
		mapfile -t p < <(pids "${product[@]}")
		mapfile -t d < <(pids "${docker[@]}" | without "${helpers[@]}")
		g=()
		[ -z "$game" ] || mapfile -t g < <(pids "$game" | without "${helpers[@]}")
		echo "$((i * EVERY)) $(field Pss "${p[@]/#//proc/}") $(field SwapPss "${p[@]/#//proc/}") ${#p[@]} $(field Pss "${d[@]/#//proc/}") $(available) $(field Pss "${helpers[@]/#//proc/}") $(field Pss "${g[@]/#//proc/}")"
	done >"$state/samples"
	end=${EPOCHREALTIME/./}
	cpu=$(($(cpu_us "${product[@]}") - cpu)) docker_cpu=$(($(cpu_us "${docker[@]}") - docker_cpu))
	helper_cpu=$(($(ticks_us "${helpers[@]}") - helper_cpu))
	# Where the helper lives in a group with others, its time is taken out there.
	if [ "$mode" = use ]; then
		game_cpu=$(($(cpu_us "$game") - game_cpu))
		case $game in */gapura.slice/*) game_cpu=$((game_cpu - helper_cpu)) ;; *) docker_cpu=$((docker_cpu - helper_cpu)) ;; esac
		[ "$(find_helpers "$(find_game)" | sort -n | xargs)" = "${helpers[*]}" ] || { echo "The game restarted during the window." >&2; exit 1; }
	fi
	mapfile -t after < <(counted)
	[ "${product[*]}" = "${after[*]}" ] || { echo "A service or container came or went during the window." >&2; exit 1; }
	cgroup_memory "${product[@]}" >"$state/cgroup"

	# Who is who, for the table in the documentation and for the doubtful.
	names=$(docker ps --no-trunc --format '{{.ID}} {{.Names}}' 2>/dev/null || true)
	describe() { # pid group-name
		local pss command
		pss=$(field Pss "/proc/$1")
		command=$(tr '\0' ' ' 2>/dev/null <"/proc/$1/cmdline" | cut -c1-120) || return 0
		jq -cn --arg group "$2" --arg command "${command% }" --argjson pss "$pss" --argjson rss "$(field Rss "/proc/$1")" \
			'{group: $group, command: $command, pss: $pss, rss: $rss}'
	}
	for g in "${product[@]}" "${docker[@]}" ${game:+"$game"}; do
		name=${g##*/}
		id=${name#docker-}
		id=${id%.scope}
		found=$(awk -v id="$id" '$1 == id {print $2}' <<<"$names")
		for pid in $(pids "$g"); do describe "$pid" "${found:-$name}"; done
	done | jq -s . >"$state/processes.json"

	mine=" $$ ${CLIENT:-} "
	pid=$$
	while [ "$pid" -gt 1 ]; do
		pid=$(awk '/^PPid/{print $2}' "/proc/$pid/status")
		mine+="$pid "
	done
	known=" $(pids "${product[@]}" "${docker[@]}" ${game:+"$game"} | tr '\n' ' ') "
	everybody >"$state/now"
	{ grep -vxFf "$state/processes" "$state/now" || true; } | while read -r pid _; do
		case "$mine$known" in *" $pid "*) continue ;; esac
		describe "$pid" "$(cut -d: -f3 "/proc/$pid/cgroup" 2>/dev/null)"
	done | jq -s . >"$state/strays.json"

	jq -Rn '[inputs | split(" ") | map(tonumber) | {t: .[0], pss: .[1], swap: .[2], processes: .[3], docker_pss: .[4], available: .[5], helper: .[6], game: .[7]}]' \
		"$state/samples" >"$state/samples.json"
	if [ "$mode" = use ]; then
		jq -n --argjson cpu "$cpu" --argjson docker_cpu "$docker_cpu" --argjson helper_cpu "$helper_cpu" --argjson game_cpu "$game_cpu" \
			--argjson us "$((end - begin))" --argjson has_docker "$([ ${#docker[@]} -gt 0 ] && echo true || echo false)" \
			--argjson helpers "$(printf '%s\n' "${helpers[@]}" | jq -s .)" --arg game "${game##*/}" \
			--slurpfile samples "$state/samples.json" --slurpfile cgroup "$state/cgroup" \
			--slurpfile processes "$state/processes.json" --slurpfile strays "$state/strays.json" '
			def median: sort | if length % 2 == 1 then .[length / 2 | floor] else (.[length / 2 - 1] + .[length / 2]) / 2 end;
			def percent: . / $us * 10000 | round / 100;
			$samples[0] as $s | ($s | map(.pss)) as $pss | {
				metrics: {
					memory_use: ($pss | median),
					memory_use_helper: ($s | map(.helper) | median),
					memory_use_docker: (if $has_docker then $s | map(.docker_pss) | median else null end),
					cpu_use: ($cpu | percent),
					cpu_use_helper: ($helper_cpu | percent),
					cpu_use_docker: (if $has_docker then $docker_cpu | percent else null end),
					# In the same moment, so this is not always the sum of the medians above.
					memory_use_total: ($s | map(.pss + .helper + (if $has_docker then .docker_pss else 0 end)) | median),
					cpu_use_total: ($cpu + $helper_cpu + (if $has_docker then $docker_cpu else 0 end) | percent),
					processes_use: ($s | map(.processes) | median),
					processes_use_helper: ($helpers | length)
				},
				check: {
					memory_min: ($pss | min), memory_max: ($pss | max),
					memory_first_minute: ($s | map(select(.t < 60).pss) | median), memory_last_minute: ($s | map(select(.t > $s[-1].t - 60).pss) | median),
					swapped: ($s | map(.swap) | max), cgroup: $cgroup[0],
					game: {group: $game, memory: ($s | map(.game) | median), cpu: ($game_cpu | percent)},
					strays: ($strays[0] | map(.pss) | add // 0)
				},
				samples: $s, processes: $processes[0], strays: $strays[0]
			}' >"$state/use.json"
		exit
	fi
	jq -n --argjson cpu "$cpu" --argjson docker_cpu "$docker_cpu" --argjson us "$((end - begin))" \
		--argjson containers "$containers" --argjson has_docker "$([ ${#docker[@]} -gt 0 ] && [ "$containers" -gt 0 ] && echo true || echo false)" \
		--argjson available "$(cat "$state/available")" --argjson docker_before "$(cat "$state/docker-pss")" \
		--slurpfile samples "$state/samples.json" --slurpfile disk "$state/disk.json" --slurpfile page "$state/page.json" \
		--slurpfile cgroup "$state/cgroup" --slurpfile processes "$state/processes.json" --slurpfile strays "$state/strays.json" '
		def median: sort | if length % 2 == 1 then .[length / 2 | floor] else (.[length / 2 - 1] + .[length / 2]) / 2 end;
		def percent: . / $us * 10000 | round / 100;
		$samples[0] as $s | ($s | map(.pss)) as $pss | {
			metrics: {
				memory_idle: ($pss | median),
				memory_docker: (if $has_docker then $s | map(.docker_pss) | median else null end),
				disk_added: $disk[0].added,
				processes: ($s | map(.processes) | median),
				containers: $containers,
				cpu_idle: ($cpu | percent),
				login_page_bytes: $page[0].bytes,
				login_page_requests: $page[0].requests
			},
			check: {
				memory_mean: ($pss | add / length | round), memory_min: ($pss | min), memory_max: ($pss | max),
				memory_first_minute: ($s | map(select(.t < 60).pss) | median), memory_last_minute: ($s | map(select(.t > $s[-1].t - 60).pss) | median),
				swapped: ($s | map(.swap) | max),
				cgroup: $cgroup[0],
				available_fell_by: ($available - ($s | map(.available) | median)),
				docker_before: $docker_before, cpu_docker: (if $has_docker then $docker_cpu | percent else null end),
				strays: ($strays[0] | map(.pss) | add // 0)
			},
			samples: ($s | map(del(.helper, .game))), processes: $processes[0], strays: $strays[0]
		}' >"$state/sample.json"
	;;
*)
	echo "Usage: measure.sh baseline|disk|sample|use" >&2
	exit 2
	;;
esac
