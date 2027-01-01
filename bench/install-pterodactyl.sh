#!/usr/bin/env bash
# Pterodactyl, as in https://docs.pterodactyl.io/v2/panel/docker and
# https://docs.pterodactyl.io/v2/wings/installing: its image and its example
# Compose file with MariaDB and Redis, and Wings as a service next to it.
# shellcheck source=bench/lib.sh
. "$(dirname "$0")/lib.sh"
panel=${PTERODACTYL_PANEL:-v2.0.0} wings=${PTERODACTYL_WINGS:-v1.13.6}
url=http://$ip

mkdir -p /opt/pterodactyl /etc/pterodactyl
cd /opt/pterodactyl
curl -fsSL -o compose.yaml "https://raw.githubusercontent.com/pterodactyl/panel/$panel/docker-compose.example.yml"
# What the page says to review: address, password, mail, and a fixed version.
# Three things are ours. Mail goes to the log, because there is no mail server
# to talk to. Telemetry is off, so that throwaway machines do not end up in the
# project's statistics. And the network has a range of its own: Docker would
# hand out 172.18.0.0/16, which Wings wants for its servers. The file of 1.x has
# that already, and an older name for the mailer.
sed -i \
	-e "s|APP_URL: .*|APP_URL: \"$url\"|" \
	-e "s|\"CHANGE_ME\"|\"$(openssl rand -hex 16)\"|" \
	-e "s|\"CHANGE_ME_TOO\"|\"$(openssl rand -hex 16)\"|" \
	-e "s|panel:latest|panel:$panel|" \
	-e 's#^\( *\)MAIL_\(MAILER\|DRIVER\): .*#\1MAIL_\2: "log"\n\1PTERODACTYL_TELEMETRY_ENABLED: "false"#' compose.yaml
grep -q '^networks:' compose.yaml || cat >>compose.yaml <<'YAML'

networks:
  default:
    ipam:
      config:
        - subnet: 172.20.0.0/16
YAML
compose() { docker compose -f compose.yaml "$@"; }
artisan() { compose exec -T --user nginx panel php artisan "$@"; }

compose pull --quiet
compose up -d --wait database cache
compose run --rm -T panel php artisan migrate --seed --force --no-interaction | tail -n 3
compose run --rm -T panel php artisan p:user:make --email=admin@example.com --username=admin \
	--name-first=Bench --name-last=Mark --password="$password" --admin=1 --no-interaction >/dev/null
again compose up -d --wait panel
until_ok 120 "the login page answers" answers "$url/auth/login"

artisan p:location:make --short=here --long="This machine" --no-interaction
artisan p:node:make --name=local --description="This machine" --locationId=1 --fqdn="$ip" --public=1 --scheme=http \
	--proxy=0 --maintenance=0 --maxMemory=4096 --overallocateMemory=0 --maxDisk=20480 --overallocateDisk=0 --uploadSize=100 \
	--daemonListeningPort=8080 --daemonSFTPPort=2022 --daemonBase=/var/lib/pterodactyl/volumes --no-interaction
artisan p:node:configuration 1 >/etc/pterodactyl/config.yml
start_wings /etc/pterodactyl "Pterodactyl Wings Daemon" \
	"https://github.com/pterodactyl/wings/releases/download/$wings/wings_linux_amd64"

# Asks Wings through the panel, with the token of the node.
php() { artisan tinker --execute="$1" | tail -n 1; }
[ "$(php 'echo Pterodactyl\Models\User::where("root_admin", true)->count();')" = 1 ] || die "There is no administrator."
echo "ok: an administrator exists"
case $panel in
v1.*) ask='app(Pterodactyl\Repositories\Wings\DaemonConfigurationRepository::class)->setNode(Pterodactyl\Models\Node::first())->getSystemInformation()["version"]' ;;
*) ask='Pterodactyl\Services\Daemon\NodeClient::forNode(Pterodactyl\Models\Node::first())->systemInformation()["version"]' ;;
esac
seen=$(php "echo $ask ?? \"nothing\";")
[ "v${seen#v}" = "$wings" ] || die "The panel does not reach Wings: $seen"
echo "ok: the node is connected, Wings $seen"

describe Pterodactyl "$(jq -n --arg panel "$panel" --arg wings "$wings" --arg image "$(docker image inspect -f '{{index .RepoDigests 0}}' "ghcr.io/pterodactyl/panel:$panel")" \
	--arg db "$(compose exec -T database mariadbd --version)" --arg redis "$(compose exec -T cache redis-server --version)" \
	--arg docker "$(docker version -f '{{.Server.Version}}'), $(docker info -f '{{.Driver}}')" \
	'{panel: $panel, wings: $wings, image: $image, mariadb: $db, redis: $redis, docker: $docker}')" \
	"The project's example Compose file (panel, MariaDB, Redis) and Wings as a system service" "$url/auth/login"
