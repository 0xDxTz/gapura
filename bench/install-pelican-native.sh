#!/usr/bin/env bash
# Pelican without Docker for the panel, as in
# https://pelican.dev/docs/panel/standalone/getting-started (PHP 8.5, NGINX, no
# TLS, SQLite). Not part of the comparison: it answers what the other
# documented way would have cost.
# shellcheck source=bench/lib.sh
. "$(dirname "$0")/lib.sh"
panel=${PELICAN_PANEL:-v1.0.1} wings=${PELICAN_WINGS:-v1.0.0}
url=http://$ip
echo php8.5-fpm nginx pelican-queue cron >"$STATE/units"

export DEBIAN_FRONTEND=noninteractive
curl -fsSL https://packages.sury.org/php/README.txt | bash >/dev/null
packages php8.5 php8.5-{gd,mysql,mbstring,bcmath,xml,curl,zip,intl,sqlite3,fpm} tar unzip curl nginx
update-alternatives --set php /usr/bin/php8.5 >/dev/null # a runner brings an older one
[ -x /usr/local/bin/composer ] || curl -fsSL https://getcomposer.org/installer | php -- --quiet --install-dir=/usr/local/bin --filename=composer

mkdir -p /var/www/pelican
cd /var/www/pelican
curl -fsSL "https://github.com/pelican/panel/releases/download/$panel/panel.tar.gz" | tar -xz
COMPOSER_ALLOW_SUPERUSER=1 composer install --no-dev --optimize-autoloader --quiet
php artisan p:environment:setup --url="$url" --no-interaction | tail -n 1
# What the installer in the browser writes when every default is accepted.
cat >>.env <<'ENV'
DB_CONNECTION=sqlite
DB_DATABASE=database.sqlite
CACHE_STORE=file
QUEUE_CONNECTION=database
SESSION_DRIVER=file
ENV
php artisan migrate --force --seed --no-interaction | tail -n 2
php artisan p:user:make --email=admin@example.com --username=admin --password="$password" --admin=1 --no-interaction >/dev/null
sed -i '/^APP_INSTALLED=/d' .env && echo APP_INSTALLED=true >>.env
chmod -R 755 storage/* bootstrap/cache/
chown -R www-data:www-data /var/www/pelican
(crontab -l -u www-data 2>/dev/null || true; echo '* * * * * php /var/www/pelican/artisan schedule:run >> /dev/null 2>&1') | crontab -u www-data -
php artisan p:environment:queue-service --service-name=pelican-queue --user=www-data --group=www-data --no-interaction
site pelican /run/php/php8.5-fpm.sock
until_ok 60 "the login page answers" answers "$url/login"

php artisan p:node:make --name=local --description="This machine" --fqdn="$ip" --public=1 --scheme=http --proxy=0 --maintenance=0 \
	--maxMemory=0 --overallocateMemory=0 --maxDisk=0 --overallocateDisk=0 --maxCpu=0 --overallocateCpu=0 --uploadSize=256 \
	--daemonListeningPort=8080 --daemonConnectingPort=8080 --daemonSFTPPort=2022 --daemonSFTPAlias= \
	--daemonBase=/var/lib/pelican/volumes --no-interaction
mkdir -p /etc/pelican /var/run/wings
php artisan p:node:configuration 1 >/etc/pelican/config.yml
start_wings /etc/pelican "Wings Daemon" "https://github.com/pelican/wings/releases/download/$wings/wings_linux_amd64"
seen=$(php artisan tinker --execute='echo (new App\Repositories\Daemon\DaemonSystemRepository())->setNode(App\Models\Node::first())->getSystemInformation()["version"] ?? "nothing";' | tail -n 1)
[ "v${seen#v}" = "$wings" ] || die "The panel does not reach Wings: $seen"
echo "ok: the node is connected, Wings $seen"
chown -R www-data:www-data /var/www/pelican

describe "Pelican, native" "$(jq -n --arg panel "$panel" --arg wings "$wings" --arg php "$(php -r 'echo PHP_VERSION;')" \
	'{panel: $panel, wings: $wings, php: $php}')" "PHP-FPM and NGINX from packages, SQLite; Wings as a system service" "$url/login"
