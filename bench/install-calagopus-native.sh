#!/usr/bin/env bash
# Calagopus without containers for the panel, as in
# https://calagopus.com/docs/panel/installation/pkgmanager: PostgreSQL 18 from
# its own repository, Valkey, and the all-in-one package with Wings inside. Not
# part of the comparison: it answers what this documented way would have cost.
# shellcheck source=bench/lib.sh
. "$(dirname "$0")/lib.sh"
panel=${CALAGOPUS_PANEL:-1.2.11}
env_from=${CALAGOPUS_COMPOSE:-8632147a106c5e49f00c02b73e0683edd4a4b806}
url=http://$ip:8000 db_password=$(openssl rand -hex 16)
echo system-postgresql.slice/postgresql@18-main valkey-server calagopus-panel >"$STATE/units"

export DEBIAN_FRONTEND=noninteractive
# A GitHub runner has PostgreSQL 16 on it, switched off. It would keep the usual port.
if [ -d /etc/postgresql/16/main ]; then pg_dropcluster --stop 16 main; fi
rm -f /etc/apt/sources.list.d/pgdg.*
packages postgresql-common ca-certificates
/usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y >/dev/null
curl -fsSL https://packages.calagopus.com/pub.gpg -o /usr/share/keyrings/calagopus-archive-keyring.gpg
echo "deb [signed-by=/usr/share/keyrings/calagopus-archive-keyring.gpg] https://packages.calagopus.com/deb stable main" >/etc/apt/sources.list.d/calagopus.list
# The page says "valkey"; on Ubuntu 24.04 the package is called valkey-server.
packages postgresql-18 valkey-server "calagopus-panel-aio=$panel"
systemctl enable --now postgresql valkey-server
[ "$(pg_lsclusters -h | awk '{print $1, $3, $4}')" = "18 5432 online" ] || die "PostgreSQL 18 is not the one on port 5432."

runuser -u postgres -- psql -q <<SQL
CREATE USER calagopus WITH PASSWORD '$db_password';
CREATE DATABASE panel OWNER calagopus;
GRANT ALL PRIVILEGES ON DATABASE panel TO calagopus;
SQL
mkdir -p /etc/calagopus
cd /etc/calagopus
curl -fsSL -o .env "https://raw.githubusercontent.com/calagopus/panel/$env_from/.env.example"
sed -i -e "s/CHANGEME/$(openssl rand -hex 8)/g" \
	-e "s|^DATABASE_URL=.*|DATABASE_URL=\"postgresql://calagopus:$db_password@localhost:5432/panel\"|" .env

# "Test the configuration": once by hand, then as a service. The page writes
# calagopus-panel; the all-in-one package names its program calagopus-panel-aio.
calagopus-panel-aio >"$STATE/first-start.log" 2>&1 &
first=$!
until_ok 60 "the panel starts" calagopus_answers http://127.0.0.1:8000 '.oobe_step == "register"'
kill "$first"
wait "$first" || true
calagopus-panel-aio service-install
systemctl start calagopus-panel
calagopus_account http://127.0.0.1:8000 "$url"
calagopus_finish "$url"

describe "Calagopus, native" "$(jq -n --arg panel "$(dpkg-query -W -f '${Version}' calagopus-panel-aio)" --arg wings "$seen" \
	--arg db "$(dpkg-query -W -f '${Version}' postgresql-18)" --arg cache "$(dpkg-query -W -f '${Version}' valkey-server)" \
	'{panel: $panel, wings: $wings, postgres: $db, valkey: $cache}')" \
	"The project's all-in-one package (panel with Wings), PostgreSQL and Valkey from packages" "$url/auth/login"
disk_elsewhere /etc/calagopus /var/lib/calagopus /tmp/calagopus /var/lib/postgresql /var/lib/valkey \
	/etc/calagopus-wings /var/lib/calagopus-wings /var/log/calagopus-wings
