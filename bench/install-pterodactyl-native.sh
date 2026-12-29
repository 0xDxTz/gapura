#!/usr/bin/env bash
# Pterodactyl without Docker for the panel, as in
# https://docs.pterodactyl.io/v2/panel/getting-started with the choices of that
# page for Ubuntu 24.04 (PHP 8.3, NGINX, no TLS). Not part of the comparison: it
# answers what the other documented way would have cost.
# shellcheck source=bench/lib.sh
. "$(dirname "$0")/lib.sh"
panel=${PTERODACTYL_PANEL:-v2.0.0} wings=${PTERODACTYL_WINGS:-v1.13.6}
url=http://$ip db_password=$(openssl rand -hex 16)
echo php8.3-fpm nginx mariadb redis-server pteroq cron >"$STATE/units"

export DEBIAN_FRONTEND=noninteractive
packages php8.3 php8.3-{common,cli,gd,mysql,mbstring,bcmath,xml,fpm,curl,zip,intl} mariadb-server redis-server tar unzip curl nginx
systemctl enable --now mariadb redis-server
[ -x /usr/local/bin/composer ] || curl -fsSL https://getcomposer.org/installer | php -- --quiet --install-dir=/usr/local/bin --filename=composer

mkdir -p /var/www/pterodactyl
cd /var/www/pterodactyl
curl -fsSL "https://github.com/pterodactyl/panel/releases/download/$panel/panel.tar.gz" | tar -xz
chmod -R 755 storage/* bootstrap/cache/
mariadb -u root <<SQL
CREATE USER 'pterodactyl'@'127.0.0.1' IDENTIFIED BY '$db_password';
CREATE DATABASE panel;
GRANT ALL PRIVILEGES ON panel.* TO 'pterodactyl'@'127.0.0.1' WITH GRANT OPTION;
SQL
cp .env.example .env
COMPOSER_ALLOW_SUPERUSER=1 composer install --no-dev --optimize-autoloader --quiet
php artisan key:generate --force
php artisan p:environment:setup --new-salt --author=admin@example.com --url="$url" --timezone=UTC --cache=redis --session=redis --queue=redis \
	--redis-host=127.0.0.1 --redis-pass=null --redis-port=6379 --settings-ui=true --telemetry=false --no-interaction | tail -n 1
php artisan p:environment:database --host=127.0.0.1 --port=3306 --database=panel --username=pterodactyl --password="$db_password" --no-interaction | tail -n 1
sed -i 's/^MAIL_MAILER=.*/MAIL_MAILER=log/' .env
php artisan migrate --seed --force | tail -n 2
php artisan p:user:make --email=admin@example.com --username=admin --name-first=Bench --name-last=Mark --password="$password" --admin=1 --no-interaction >/dev/null
chown -R www-data:www-data /var/www/pterodactyl/*

(crontab -l 2>/dev/null || true; echo '* * * * * php /var/www/pterodactyl/artisan schedule:run >> /dev/null 2>&1') | crontab -
cat >/etc/systemd/system/pteroq.service <<'UNIT'
[Unit]
Description=Pterodactyl Queue Worker
After=redis-server.service

[Service]
User=www-data
Group=www-data
Restart=always
ExecStart=/usr/bin/php /var/www/pterodactyl/artisan queue:work --queue=high,standard,low --sleep=3 --tries=3
StartLimitInterval=180
StartLimitBurst=30
RestartSec=5s

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now redis-server pteroq.service
site pterodactyl /run/php/php8.3-fpm.sock
until_ok 60 "the login page answers" answers "$url/auth/login"

php artisan p:location:make --short=here --long="This machine" --no-interaction
php artisan p:node:make --name=local --description="This machine" --locationId=1 --fqdn="$ip" --public=1 --scheme=http \
	--proxy=0 --maintenance=0 --maxMemory=4096 --overallocateMemory=0 --maxDisk=20480 --overallocateDisk=0 --uploadSize=100 \
	--daemonListeningPort=8080 --daemonSFTPPort=2022 --daemonBase=/var/lib/pterodactyl/volumes --no-interaction
mkdir -p /etc/pterodactyl
php artisan p:node:configuration 1 >/etc/pterodactyl/config.yml
start_wings /etc/pterodactyl "Pterodactyl Wings Daemon" \
	"https://github.com/pterodactyl/wings/releases/download/$wings/wings_linux_amd64"
seen=$(php artisan tinker --execute='echo Pterodactyl\Services\Daemon\NodeClient::forNode(Pterodactyl\Models\Node::first())->systemInformation()["version"] ?? "nothing";' | tail -n 1)
[ "v${seen#v}" = "$wings" ] || die "The panel does not reach Wings: $seen"
echo "ok: the node is connected, Wings $seen"
chown -R www-data:www-data /var/www/pterodactyl/storage

describe "Pterodactyl, native" "$(jq -n --arg panel "$panel" --arg wings "$wings" --arg php "$(php -r 'echo PHP_VERSION;')" --arg db "$(mariadbd --version)" \
	'{panel: $panel, wings: $wings, php: $php, mariadb: $db}')" "PHP-FPM, NGINX, MariaDB and Redis from Ubuntu's packages; Wings as a system service" "$url/auth/login"
