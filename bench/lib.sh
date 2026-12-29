# shellcheck shell=bash
# Shared by the installation scripts.
set -euo pipefail
: "${STATE:?run this through bench/run.sh}"

# The address the documentation of both others tells you to take.
ip=$(hostname -I | awk '{print $1}')
# Lives as long as this machine and is not written down anywhere.
# shellcheck disable=SC2034 # used by the scripts that read this file
password="Bench-$(openssl rand -hex 12)-9A"

die() {
	echo "$*" >&2
	exit 1
}
until_ok() { # SECONDS what command...
	local end=$((SECONDS + $1)) what=$2
	shift 2
	until "$@" >/dev/null 2>&1; do
		[ "$SECONDS" -lt "$end" ] || die "Gave up waiting: $what"
		sleep 1
	done
	echo "ok: $what"
}
answers() { curl -fsSL --max-time 10 -o /dev/null "$1"; }

# Wings with the service file of its documentation. Both projects use the same
# one, but for the directory. Expects the configuration in place.
start_wings() { # directory description download-url
	curl -fsSL -o /usr/local/bin/wings "$3"
	chmod u+x /usr/local/bin/wings
	cat >/etc/systemd/system/wings.service <<-UNIT
		[Unit]
		Description=$2
		After=docker.service
		Requires=docker.service
		PartOf=docker.service

		[Service]
		User=root
		WorkingDirectory=$1
		LimitNOFILE=4096
		PIDFile=/var/run/wings/daemon.pid
		ExecStart=/usr/local/bin/wings
		Restart=on-failure
		StartLimitInterval=180
		StartLimitBurst=30
		RestartSec=5s

		[Install]
		WantedBy=multi-user.target
	UNIT
	systemctl daemon-reload
	systemctl enable --now wings
	until_ok 60 "Wings listens" curl -sS --max-time 5 -o /dev/null "http://$ip:8080/"
	# The documentation has you run it once by hand before it becomes a service,
	# so the service never is the run that creates Docker's network.
	systemctl restart wings
	until_ok 60 "Wings listens again" curl -sS --max-time 5 -o /dev/null "http://$ip:8080/"
}

# describe NAME VERSIONS-JSON SETUP LOGIN-URL
describe() {
	jq -n --arg name "$1" --argjson versions "$2" --arg setup "$3" --arg login "$4" \
		'{name: $name, versions: $versions, setup: $setup, login: $login}' >"$STATE/product.json"
}
