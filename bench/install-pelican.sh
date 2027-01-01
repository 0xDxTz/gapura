#!/usr/bin/env bash
# Pelican, as in https://pelican.dev/docs/panel/install#docker-compose and
# https://pelican.dev/docs/wings/install. Of the documented ways this one runs
# the least: a single container with SQLite. The project's install script does
# the same with Docker Swarm and Traefik on top.
# shellcheck source=bench/lib.sh
. "$(dirname "$0")/lib.sh"
panel=${PELICAN_PANEL:-v1.0.1} wings=${PELICAN_WINGS:-v1.0.0}
url=http://$ip

mkdir -p /opt/pelican /etc/pelican /var/run/wings
cd /opt/pelican
# The file of that page, with this machine's address and a fixed version.
cat >compose.yml <<YAML
services:
  panel:
    image: ghcr.io/pelican/panel:$panel
    restart: always
    networks:
      - default
    ports:
      - "80:80"
      - "443:443"
    extra_hosts:
      - "host.docker.internal:host-gateway"
    volumes:
      - pelican-data:/pelican-data
      - pelican-logs:/var/www/html/storage/logs
      - pelican-plugins:/var/www/html/plugins
    environment:
      XDG_DATA_HOME: /pelican-data
      APP_URL: "$url"
      LE_EMAIL: "USEYOUROWNEMAILHERE@example.com"

volumes:
  pelican-data:
  pelican-logs:
  pelican-plugins:

networks:
  default:
    ipam:
      config:
        - subnet: 172.20.0.0/16
YAML
artisan() { docker compose exec -T panel php artisan "$@"; }

docker compose pull --quiet
again docker compose up -d
until_ok 120 "the installer answers" answers "$url/installer"

# The installer is a form in the browser. This does what it does when you
# accept every default: the same settings, the same migration, an account.
docker compose exec -T panel sh -c 'cat >>/pelican-data/.env' <<ENV
APP_NAME=Pelican
APP_URL=$url
DB_CONNECTION=sqlite
DB_DATABASE=database.sqlite
CACHE_STORE=file
QUEUE_CONNECTION=database
SESSION_DRIVER=file
ENV
artisan migrate --force --seed --no-interaction | tail -n 3
artisan p:user:make --email=admin@example.com --username=admin --password="$password" --admin=1 --no-interaction >/dev/null
docker compose exec -T panel sed -i 's/^APP_INSTALLED=.*/APP_INSTALLED=true/' /pelican-data/.env
# So that the queue worker starts with these settings, as after any reboot.
docker compose restart
until_ok 120 "the login page answers" answers "$url/login"

artisan p:node:make --name=local --description="This machine" --fqdn="$ip" --public=1 --scheme=http --proxy=0 --maintenance=0 \
	--maxMemory=0 --overallocateMemory=0 --maxDisk=0 --overallocateDisk=0 --maxCpu=0 --overallocateCpu=0 --uploadSize=256 \
	--daemonListeningPort=8080 --daemonConnectingPort=8080 --daemonSFTPPort=2022 --daemonSFTPAlias= \
	--daemonBase=/var/lib/pelican/volumes --no-interaction
artisan p:node:configuration 1 >/etc/pelican/config.yml
start_wings /etc/pelican "Wings Daemon" "https://github.com/pelican/wings/releases/download/$wings/wings_linux_amd64"

# Asks Wings through the panel, with the token of the node.
php() { artisan tinker --execute="$1" | tail -n 1; }
[ "$(php 'echo App\Models\User::all()->filter->isRootAdmin()->count();')" = 1 ] || die "There is no administrator."
echo "ok: an administrator exists"
seen=$(php 'echo (new App\Repositories\Daemon\DaemonSystemRepository())->setNode(App\Models\Node::first())->getSystemInformation()["version"] ?? "nothing";')
[ "v${seen#v}" = "$wings" ] || die "The panel does not reach Wings: $seen"
echo "ok: the node is connected, Wings $seen"

describe Pelican "$(jq -n --arg panel "$panel" --arg wings "$wings" --arg image "$(docker image inspect -f '{{index .RepoDigests 0}}' "ghcr.io/pelican/panel:$panel")" \
	--arg docker "$(docker version -f '{{.Server.Version}}'), $(docker info -f '{{.Driver}}')" \
	'{panel: $panel, wings: $wings, image: $image, docker: $docker}')" \
	"The Compose file of its documentation (one container with SQLite) and Wings as a system service" "$url/login"
