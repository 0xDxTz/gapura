#!/bin/sh
# Puts site/dist on the server and switches to it in one step.
#
#   SITE_URL=https://gapura.dxtz.dev make site && sh site/deploy/deploy.sh SSH_HOST
#
# The last five versions stay in releases/; to go back, point "current" at one.
set -eu
host=${1:?usage: deploy.sh SSH_HOST}
root=/var/www/gapura.dxtz.dev
cd "$(dirname "$0")/../dist"
[ -f index.html ] && [ -f demo/index.html ] || { echo "site/dist is not complete; run make site" >&2; exit 1; }
release=$(date -u +%Y%m%d-%H%M%S)
find . -name '*.gz' -delete
find . -type f \( -name '*.html' -o -name '*.css' -o -name '*.js' -o -name '*.svg' -o -name '*.xml' -o -name '*.txt' \) -exec gzip -9kn {} +
tar -cf - . | ssh "$host" "set -eu
	mkdir -p $root/releases/$release
	tar -xf - -C $root/releases/$release
	chmod -R a+rX $root/releases/$release
	ln -s releases/$release $root/next
	mv -T $root/next $root/current
	cd $root/releases && ls -1 | sort | head -n -5 | while read -r old; do rm -r \"./\$old\"; done"
echo "Live: $release"
