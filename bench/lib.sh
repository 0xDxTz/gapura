# shellcheck shell=bash
# Shared by the installation scripts.
set -euo pipefail
: "${STATE:?run this through bench/run.sh}"

# The address the documentation of both others tells you to take.
ip=$(hostname -I | awk '{print $1}')
# Lives as long as this machine, and outside of STATE because that may be kept
# to look for a mistake. bench/use.py signs in with it.
password="Bench-$(openssl rand -hex 12)-9A"
install -m 600 /dev/null /run/gapura-bench-password
printf %s "$password" >/run/gapura-bench-password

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
# On a runner that has just started, something holds port 443 for a moment.
again() { # command...
	local try
	for try in 1 2 3 4 5; do
		if "$@"; then return; fi
		echo "Try $try failed. Who listens:" >&2
		ss -Hltnp '( sport = :80 or sport = :443 )' >&2
		sleep 5
	done
	return 1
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

# For the two native installations.
packages() {
	# A GitHub runner has MySQL and other web servers on it, switched off. MariaDB cannot be installed beside MySQL.
	if dpkg -s mysql-server-8.0 >/dev/null 2>&1; then
		apt-get purge -y -qq 'mysql-server*' 'mysql-client*' >/dev/null
		mv /var/lib/mysql "$STATE/mysql-of-the-runner" 2>/dev/null || true
	fi
	apt-get update -qq
	apt-get install -y -qq "$@" >/dev/null
}
site() { # name php-socket: the page of both projects without TLS
	rm -f /etc/nginx/sites-enabled/default
	cat >"/etc/nginx/sites-available/$1.conf" <<-NGINX
		server {
		    listen 80;
		    server_name $ip;

		    root /var/www/$1/public;
		    index index.html index.htm index.php;
		    charset utf-8;

		    location / {
		        try_files \$uri \$uri/ /index.php?\$query_string;
		    }

		    access_log off;
		    error_log  /var/log/nginx/$1.app-error.log error;
		    client_max_body_size 100m;
		    client_body_timeout 120s;
		    sendfile off;

		    location ~ \.php\$ {
		        fastcgi_split_path_info ^(.+\.php)(/.+)\$;
		        fastcgi_pass unix:$2;
		        fastcgi_index index.php;
		        include fastcgi_params;
		        fastcgi_param PHP_VALUE "upload_max_filesize = 100M \n post_max_size=100M";
		        fastcgi_param SCRIPT_FILENAME \$document_root\$fastcgi_script_name;
		        fastcgi_param HTTP_PROXY "";
		        fastcgi_buffer_size 16k;
		        fastcgi_buffers 4 16k;
		    }

		    location ~ /\.ht {
		        deny all;
		    }
		}
	NGINX
	ln -sf "/etc/nginx/sites-available/$1.conf" "/etc/nginx/sites-enabled/$1.conf"
	systemctl enable "$(basename "$2" .sock)" nginx
	systemctl restart "$(basename "$2" .sock)" nginx
}

# For the two installations of Calagopus: the pages of its setup wizard, as in
# https://calagopus.com/docs/panel/installation/first-vps, through the same API.
calagopus_answers() { curl -fsS --max-time 10 "$1/api/settings" | jq -e "$2"; }
calagopus_account() { # address-until-there-is-an-account real-address
	local jar
	until_ok 120 "the setup wizard answers" calagopus_answers "$1" '.oobe_step == "register"'
	jar=$(mktemp)
	jq -n --arg p "$password" '{username: "admin", email: "admin@example.com", name_first: "Bench", name_last: "Mark", password: $p}' |
		curl -fsS -c "$jar" -H 'Content-Type: application/json' "$1/api/auth/register" --data @- | jq -e '.user.admin == true' >/dev/null ||
		die "The first account is not an administrator."
	echo "ok: an administrator exists"
	# The page "Application Settings" with its defaults and the real address. Telemetry is off, as with Pterodactyl.
	jq -n --arg url "$2" '{oobe_step: "repositories", app: {url: $url, registration_enabled: false, telemetry_enabled: false},
		webauthn: {enabled: false}}' |
		curl -fsS -b "$jar" -X PUT -H 'Content-Type: application/json' "$1/api/admin/settings" --data @- >/dev/null
	rm "$jar"
}
calagopus_finish() { # real-address: signs in there, skips the egg repositories and the location, asks the node for its version
	local url=$1 jar node
	until_ok 120 "the login page answers" answers "$url/auth/login"
	jar=$(mktemp)
	jq -n --arg p "$password" '{user: "admin", password: $p}' |
		curl -fsS -c "$jar" -H 'Content-Type: application/json' "$url/api/auth/login" --data @- | jq -e '.type == "completed"' >/dev/null ||
		die "The administrator cannot sign in."
	curl -fsS -b "$jar" -X PUT -H 'Content-Type: application/json' "$url/api/admin/settings" --data '{"oobe_step": null}' >/dev/null
	calagopus_answers "$url" '.oobe_step == null' >/dev/null || die "The setup wizard is not finished."
	calagopus_answers "$url" ".app.url == \"$url\"" >/dev/null || die "The panel has another address than $url."
	curl -fsS -b "$jar" "$url/api/admin/settings" | jq -e '.settings.app.telemetry_enabled == false' >/dev/null || die "Telemetry is on."
	node=$(curl -fsS -b "$jar" "$url/api/admin/nodes" | jq -er '.nodes.data | if length == 1 then .[0].uuid else error("not one node") end')
	# The panel asks its Wings for this, with the token of the node.
	until_ok 60 "the node is connected" curl -fsS -b "$jar" "$url/api/admin/nodes/$node/system/overview"
	seen=$(curl -fsS -b "$jar" "$url/api/admin/nodes/$node/system/overview" | jq -er .version)
	echo "ok: Wings $seen"
	rm "$jar"
}
# measure.sh looks for files where the first three panels put theirs. What
# Calagopus keeps elsewhere is noted here in the same way, right before
# measure.sh looks, and bench/merge.sh adds it.
disk_elsewhere() { # directory...
	local place
	sync
	for place in "$@"; do
		[ ! -e "$place" ] || echo "$(du -sx -B1 "$place" | cut -f1) $place"
	done | jq -Rn '[inputs | split(" ") | {(.[1]): (.[0] | tonumber)}] | add // {}' >"$STATE/elsewhere.json"
	jq --slurpfile places "$STATE/elsewhere.json" '.disk_elsewhere = $places[0]' "$STATE/product.json" >"$STATE/product.new"
	mv "$STATE/product.new" "$STATE/product.json"
}

# describe NAME VERSIONS-JSON SETUP LOGIN-URL
describe() {
	jq -n --arg name "$1" --argjson versions "$2" --arg setup "$3" --arg login "$4" \
		'{name: $name, versions: $versions, setup: $setup, login: $login}' >"$STATE/product.json"
}
