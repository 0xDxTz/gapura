#!/bin/sh
# Builds the files of a release into dist/: what .github/workflows/release.yml
# publishes and packaging/install.sh downloads. Needs `make web` first.
set -eu
cd "$(dirname "$0")/.."
: "${VERSION:?set VERSION, or use make release-local}"
[ -f web/dist/index.html ] || { echo "The web interface is not built; run make web." >&2; exit 1; }

mkdir -p dist/files/systemd
cp packaging/*.service dist/files/systemd/
mkdir -p dist/files/systemd/user
cp packaging/user/*.service dist/files/systemd/user/
cp LICENSE dist/files/
sh packaging/notices.sh >dist/files/THIRD_PARTY_NOTICES.txt

# Same input, same archive: no build times, users or file order.
when=$(git log -1 --format=%ct)
for arch in ${ARCHS:-amd64 arm64}; do
	GOARCH=$arch GOOS=linux make --no-print-directory go VERSION="$VERSION" OUT=dist/files/gapura
	tar -C dist/files --sort=name --owner=0 --group=0 --numeric-owner --mode='u+w,go-w' --mtime="@$when" -cf - \
		LICENSE THIRD_PARTY_NOTICES.txt gapura systemd | gzip -9n >"dist/gapura_linux_$arch.tar.gz"
done
cp packaging/install.sh dist/
cd dist
sha256sum gapura_linux_*.tar.gz install.sh >checksums.txt
cat checksums.txt
