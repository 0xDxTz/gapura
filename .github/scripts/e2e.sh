#!/usr/bin/env bash
# Runs real servers on a fresh panel and checks what the node promises: its own
# uid per game, nothing of the host or other servers visible, limits enforced,
# clean stops, games that outlive a restart of the panel. Made for the root
# driver on a CI machine; with a user node it skips what only root can do.
#
#   SETUP_CODE=ABCD-EFGH-IJKL .github/scripts/e2e.sh [http://127.0.0.1:8420]
#
# DATA is the data directory, RESTART the command that restarts the panel.
set -euo pipefail

url=${1:-http://127.0.0.1:8420}
data=${DATA:-/var/lib/gapura}
restart=${RESTART:-systemctl restart gapura}
root=0 sctl=(systemctl --user)
if [ "$(id -u)" = 0 ]; then root=1 sctl=(systemctl); fi
key=

step() { printf '\n== %s\n' "$*"; }
ok() { printf 'ok   %s\n' "$*"; }
fail() {
	printf 'FAIL %s\n' "$*" >&2
	for id in ${a:-} ${b:-}; do
		tail -n 30 "$data/node/run/$id/console.log" >&2 || true
	done
	exit 1
}
is() { # what got want
	[ "$2" = "$3" ] || fail "$1: got '$2', want '$3'"
	ok "$1: $2"
}

api() { # METHOD path [json]
	curl -fsS --max-time 30 -X "$1" -H "Authorization: Bearer $key" -H 'Content-Type: application/json' \
		${3:+--data "$3"} "$url/api$2"
}
put() { curl -fsS --max-time 30 -T - -H "Authorization: Bearer $key" "$url/api/servers/$1/files/content?path=$2" >/dev/null; }
get() { curl -fsS --max-time 30 -H "Authorization: Bearer $key" "$url/api/servers/$1/files/content?path=$2"; }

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
in_state() { [ "$(api GET "/servers/$1" | jq -r .state)" = "$2" ]; }
said() { grep -qF -- "$2" <<<"$(get "$1" /out.txt)"; }
logged() { grep -qF -- "$2" "$data/node/run/$1/console.log"; }
prop() { "${sctl[@]}" show "gapura-$1.service" --property="$2" --value; }
no_unit() { ! "${sctl[@]}" is-active --quiet "gapura-$1.service"; }
backup_ready() { api GET "/servers/$1/backups" | jq -e '.[0].state == "ready"'; }

create() { # name
	api POST /servers "$(jq -n --arg n "$1" '{name: $n, template_id: "generic", variables: {},
		limits: {memory_mb: 256, cpu_percent: 50, disk_mb: 512}}')" | jq -r .id
}

step "Sign in"
wait_for 30 "the panel answers" curl -fsS "$url/healthz"
jar=$(mktemp)
curl -fsS -c "$jar" -H "Origin: $url" -H 'Content-Type: application/json' "$url/api/setup" \
	--data "$(jq -n --arg t "$SETUP_CODE" '{token: $t, username: "ci", email: "ci@example.com", password: "only for this run"}')" >/dev/null
key=$(curl -fsS -b "$jar" -H "Origin: $url" -H 'Content-Type: application/json' "$url/api/account/keys" --data '{"name":"ci"}' | jq -r .key)
rm "$jar"
node_info() { api GET /nodes | jq -r ".[0].info.$1"; }
wait_for 20 "the local node is online" sh -c "curl -fsS -H 'Authorization: Bearer $key' $url/api/nodes | jq -e '.[0].online'"
api GET /nodes | jq '.[0].info'
if [ "$root" = 1 ]; then
	is driver "$(node_info driver)" systemd-system
	is isolation "$(node_info isolation)" strong
fi

step "Create two servers"
a=$(create first) b=$(create second)
wait_for 60 "the first is installed" in_state "$a" offline
wait_for 60 "the second is installed" in_state "$b" offline
echo "secret of the second" | put "$b" /secret.txt

# Shared memory and temporary files of the host.
mark=gapura-e2e-$$
trap 'rm -f "/dev/shm/$mark" "/tmp/$mark" "/var/tmp/$mark"' EXIT
touch "/dev/shm/$mark" "/tmp/$mark" "/var/tmp/$mark"

# Runs as the game. Everything it prints goes to a file the test reads back.
put "$a" /start.sh <<EOF
exec >out.txt 2>&1
trap 'echo stopped by signal; exit 0' INT
echo "uid \$(id -u)"
echo "home \$(pwd)"
# An empty directory in place of the real one is fine, a name in it is not.
reads() { if head -c 1 "\$1" >/dev/null 2>&1 || [ -n "\$(ls -A "\$1" 2>/dev/null)" ]; then echo "OPEN \$1"; else echo "closed \$1"; fi; }
for p in $data/panel $data/panel/gapura.db $data/panel/instance.key $data/node/servers $data/node/backups \\
	$data/node/volumes/$b/secret.txt $data/node/run/$b $data/node/run/$a/shim.sock /etc/shadow /etc/gapura/gapura.env /etc/fstab /root/. \\
	/run/docker.sock /run/dbus/system_bus_socket /run/systemd/system /run/gapura/. /var/log/. /var/lib/dpkg/status /boot/grub \\
	/run/user/. /srv/. /dev/shm/$mark /tmp/$mark /var/tmp/$mark; do reads \$p; done
[ "\$(ls -A /home | xargs)" = "container runtimes" ] || echo "OPEN /home has \$(ls -A /home | xargs)"
for p in /x /usr/bin/x /etc/x /home/x /root/x /run/x /run/user/x /srv/x /var/x /mnt/x /home/runtimes/x $data/x; do if (: >\$p) 2>/dev/null; then echo "OPEN writes \$p"; else echo "closed writes \$p"; fi; done
# In memory, where the limit of the server counts them, and not on the host's disk.
for p in /tmp /var/tmp /dev/shm; do [ "\$(stat -f -c %T \$p/)" = tmpfs ] || echo "OPEN \$p is not in memory"; done
cat /proc/self/mountinfo >mounts.txt
echo "account \$(id -un)"
[ -s /etc/resolv.conf ] && [ -e /etc/ssl/certs ] && : >/var/tmp/x && : >/tmp/x && echo "finds what it needs"
grep -E '^(CapEff|CapBnd|NoNewPrivs|Seccomp):' /proc/self/status
for p in /proc/[0-9]*; do tr '\\0' ' ' <\$p/cmdline 2>/dev/null | grep -F $b && echo "OPEN sees \$p of the second server"; done
echo probed
while :; do
	if read -r line; then
		case \$line in
		hog) echo "hogging"; head -c 2G /dev/zero | tail -c 2G >/dev/null; echo "hog ended \$?" ;;
		*) echo "heard \$line" ;;
		esac
	fi
done
EOF
cat <<'EOF' | put "$b" /start.sh
trap 'exit 0' INT
while :; do read -r line; done
EOF

step "Start both and look around from inside the first"
api POST "/servers/$b/power" '{"action":"start"}'
api POST "/servers/$a/power" '{"action":"start"}'
wait_for 30 "the first is running" in_state "$a" running
wait_for 30 "the second is running" in_state "$b" running
wait_for 30 "the first has looked around" said "$a" probed
get "$a" /out.txt
if said "$a" OPEN; then
	get "$a" /mounts.txt
	fail "the game reaches something it must not"
fi
is "no capabilities" "$(get "$a" /out.txt | awk '/^CapEff/ {print $2}')" 0000000000000000
is "system calls are filtered" "$(get "$a" /out.txt | awk '/^Seccomp:/ {print $2}')" 2
is "its uid has a name" "$(get "$a" /out.txt | awk '/^account/ {print $2}')" game
said "$a" "finds what it needs" || fail "name servers, certificates or a temporary directory are missing"
is "no new privileges" "$(get "$a" /out.txt | awk '/^NoNewPrivs/ {print $2}')" 1

step "Look from outside"
if [ "$root" = 1 ]; then
	uid_a=$(stat -c %u "$data/node/volumes/$a") uid_b=$(stat -c %u "$data/node/volumes/$b")
	if [ "$uid_a" -lt 1900000000 ] || [ "$uid_b" -lt 1900000000 ] || [ "$uid_a" = "$uid_b" ]; then fail "uids $uid_a and $uid_b"; fi
	ok "every server has its own uid: $uid_a, $uid_b"
	is "the game runs as that uid" "$(get "$a" /out.txt | awk '/^uid/ {print $2}')" "$uid_a"
	is "an uploaded file belongs to it" "$(stat -c %u "$data/node/volumes/$a/start.sh")" "$uid_a"
fi
is "memory limit with its margin" "$(prop "$a" MemoryMax)" $(((256 + 64) << 20))
is "CPU limit" "$(prop "$a" CPUQuotaPerSecUSec)" 500ms
cgroup=/sys/fs/cgroup$(prop "$a" ControlGroup)
is "the kernel knows the memory limit" "$(cat "$cgroup/memory.max")" $(((256 + 64) << 20))

step "Use too much memory"
api POST "/servers/$a/command" '{"command":"hog"}'
# Usually the hog alone. While its memory is still being freed, the kernel may
# end the shell of the same game too; then the panel says so and starts it again.
over_limit() { said "$a" "hog ended 137" || logged "$a" "it needed more than its memory limit"; }
wait_for 60 "the kernel ends the hog" over_limit
said "$a" "hog ended 137" || sleep 4 # the restart comes after two seconds
wait_for 30 "the server is running" in_state "$a" running
in_state "$b" running || fail "the other server was hit"

step "Restart the panel, politely and not"
pid=$(prop "$a" MainPID)
$restart
wait_for 30 "the panel is back" curl -fsS "$url/healthz"
wait_for 30 "the server is still running" in_state "$a" running
is "same process" "$(prop "$a" MainPID)" "$pid"
api POST "/servers/$a/command" '{"command":"after restart"}'
wait_for 10 "it still hears commands" said "$a" "heard after restart"
if [ "$root" = 1 ]; then
	systemctl kill --signal=KILL gapura
	sleep 1
	wait_for 30 "the panel is back after a crash" curl -fsS "$url/healthz"
	wait_for 30 "the server is still running" in_state "$a" running
	is "same process" "$(prop "$a" MainPID)" "$pid"
fi

step "Stop, back up, restore"
api POST "/servers/$a/power" '{"action":"stop"}'
wait_for 20 "stopped" in_state "$a" offline
said "$a" "stopped by signal" || fail "it was killed instead of asked to stop"
wait_for 10 "its unit is gone" no_unit "$a"
api POST "/servers/$a/backups" '{"name":"ci"}' >/dev/null
wait_for 60 "the backup is ready" backup_ready "$a"
api POST "/servers/$a/files/ops" '{"op":"delete","paths":["/start.sh"]}'
bid=$(api GET "/servers/$a/backups" | jq -r '.[0].id')
api POST "/servers/$a/backups/$bid/restore" '{"wipe":true}'
wait_for 60 "start.sh is back" get "$a" /start.sh
[ "$root" = 0 ] || is "it still belongs to the game" "$(stat -c %u "$data/node/volumes/$a/start.sh")" "$uid_a"
wait_for 30 "it starts again" sh -c "curl -fsS -H 'Authorization: Bearer $key' -H 'Content-Type: application/json' --data '{\"action\":\"start\"}' $url/api/servers/$a/power"
wait_for 30 "running from the backup" in_state "$a" running

step "Delete"
api DELETE "/servers/$a"
wait_for 30 "its unit is gone" no_unit "$a"
gone() { [ ! -e "$data/node/volumes/$a" ]; }
wait_for 30 "its files are gone" gone
in_state "$b" running || fail "the other server was hit"
ok "the other server is untouched and still running"
printf '\nAll checks passed.\n'
