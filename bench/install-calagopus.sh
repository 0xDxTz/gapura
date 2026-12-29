#!/usr/bin/env bash
# Calagopus, as in https://calagopus.com/docs/panel/installation/docker (option
# A, "recommended for single-node setups") and .../installation/first-vps: the
# project's all-in-one image, which has Wings inside, with its Compose file for
# PostgreSQL and Valkey. The "heavy" images are only for extensions.
# shellcheck source=bench/lib.sh
. "$(dirname "$0")/lib.sh"
panel=${CALAGOPUS_PANEL:-1.2.11}
# The documentation downloads this file from the branch main. This is where main was on 29 December 2026.
compose_from=${CALAGOPUS_COMPOSE:-8632147a106c5e49f00c02b73e0683edd4a4b806}
url=http://$ip:8000

mkdir -p /opt/calagopus-panel
cd /opt/calagopus-panel
curl -fsSL -o compose.yml "https://raw.githubusercontent.com/calagopus/panel/$compose_from/compose.aio.yml"
echo 'app_name: Calagopus' >wings-config.yml
# As on that page: a key, and nobody else can reach the panel until there is an account. Only the version is ours.
sed -i \
	-e "s/CHANGEME/$(openssl rand -hex 16)/g" \
	-e 's/- 8000:8000/- 127.0.0.1:8000:8000/' \
	-e "s|calagopus/panel:aio|calagopus/panel:$panel-aio|" compose.yml
chmod 600 compose.yml wings-config.yml
grep -q "image: calagopus/panel:$panel-aio\$" compose.yml || die "The Compose file has changed."

docker compose pull --quiet
docker compose up -d
calagopus_account http://127.0.0.1:8000 "$url"

# "Make the panel reachable", without a domain. This replaces the container of the panel, so it starts again.
sed -i 's/- 127.0.0.1:8000:8000/- 8000:8000/' compose.yml
docker compose up -d
calagopus_finish "$url"

image() { docker image inspect -f '{{index .RepoDigests 0}}' "$(docker compose images -q "$1")"; }
describe Calagopus "$(jq -n --arg panel "$panel" --arg wings "$seen" --arg image "$(image web)" \
	--arg db "$(docker compose exec -T db postgres --version)" --arg db_image "$(image db)" \
	--arg cache "$(docker compose exec -T cache valkey-server --version)" --arg cache_image "$(image cache)" \
	--arg docker "$(docker version -f '{{.Server.Version}}'), $(docker info -f '{{.Driver}}')" \
	'{panel: $panel, wings: $wings, image: $image, postgres: $db, postgres_image: $db_image, valkey: $cache, valkey_image: $cache_image, docker: $docker}')" \
	"The project's all-in-one Compose file (panel with Wings, PostgreSQL, Valkey)" "$url/auth/login"
disk_elsewhere /opt/calagopus-panel /etc/calagopus-wings /var/lib/calagopus-wings /var/log/calagopus-wings
