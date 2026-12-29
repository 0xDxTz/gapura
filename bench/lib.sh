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

# describe NAME VERSIONS-JSON SETUP LOGIN-URL
describe() {
	jq -n --arg name "$1" --argjson versions "$2" --arg setup "$3" --arg login "$4" \
		'{name: $name, versions: $versions, setup: $setup, login: $login}' >"$STATE/product.json"
}
