#!/usr/bin/env bash
# Gapura, as in docs/install.md: a system service, installed by the installer
# from the files of a release. GAPURA_DIST is where those are: downloaded from
# the release page, or made with `make release-local`.
# shellcheck source=bench/lib.sh
. "$(dirname "$0")/lib.sh"
dist=$(realpath "${GAPURA_DIST:-$(dirname "$0")/../dist}")
[ -f "$dist/checksums.txt" ] || die "There is no release in $dist; set GAPURA_DIST."

python3 -m http.server --bind 127.0.0.1 --directory "$dist" 8000 >/dev/null 2>&1 &
server=$!
trap 'kill $server' EXIT
until_ok 10 "the release can be downloaded" answers http://127.0.0.1:8000/checksums.txt
GAPURA_DOWNLOAD_URL=http://127.0.0.1:8000 sh "$dist/install.sh" | sed 's/\(Setup code: \).*/\1(hidden)/'

url=http://$ip:8420
until_ok 30 "the panel answers" answers "$url/healthz"

# The first account, as the setup page makes it.
code=$(journalctl -u gapura -o cat --no-pager | sed -n 's/.*Setup code: //p' | tail -n 1)
jar=$(mktemp)
curl -fsS -c "$jar" -H "Origin: $url" -H 'Content-Type: application/json' "$url/api/setup" \
	--data "$(jq -n --arg t "$code" --arg p "$password" '{token: $t, username: "admin", email: "admin@example.com", password: $p}')" >/dev/null
echo "ok: an administrator exists"
connected() { curl -fsS -b "$jar" "$url/api/nodes" | jq -e '.[0].online and .[0].info.driver == "systemd-system"'; }
until_ok 30 "the node is connected" connected
rm "$jar"

describe Gapura "$(jq -n --arg v "$(/usr/local/bin/gapura version)" '{gapura: $v}')" \
	"System service from the release, installed by install.sh: panel, web interface, SQLite and node in one process" "$url/"
