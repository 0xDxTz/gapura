#!/bin/sh
# Builds the files of a release into dist/: what .github/workflows/release.yml
# publishes and the installers download. Needs `make web` first. ARCHS builds
# for Linux only, TARGETS for whatever it names.
set -eu
cd "$(dirname "$0")/.."
: "${VERSION:?set VERSION, or use make release-local}"
[ -f web/dist/index.html ] || { echo "The web interface is not built; run make web." >&2; exit 1; }

if [ -n "${ARCHS:-}" ]; then
	TARGETS=
	for arch in $ARCHS; do TARGETS="$TARGETS linux/$arch"; done
fi

mkdir -p dist/files/systemd
cp packaging/*.service dist/files/systemd/
mkdir -p dist/files/systemd/user
cp packaging/user/*.service dist/files/systemd/user/
cp LICENSE dist/files/
sh packaging/notices.sh >dist/files/THIRD_PARTY_NOTICES.txt

# Same input, same archive: no build times, users or file order.
when=$(git log -1 --format=%ct)
files=
for target in ${TARGETS:-linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64}; do
	os=${target%/*} arch=${target#*/} name=gapura_${target%/*}_${target#*/}
	case $os in
	windows)
		GOARCH=$arch GOOS=$os make --no-print-directory go VERSION="$VERSION" OUT=dist/files/gapura.exe
		rm -f "dist/$name.zip"
		(
			cd dist/files
			find LICENSE THIRD_PARTY_NOTICES.txt gapura.exe -exec touch -d "@$when" {} +
			TZ=UTC zip -9 -q -X "../$name.zip" LICENSE THIRD_PARTY_NOTICES.txt gapura.exe
		)
		files="$files $name.zip"
		;;
	*)
		extra=
		[ "$os" != linux ] || extra=systemd
		GOARCH=$arch GOOS=$os make --no-print-directory go VERSION="$VERSION" OUT=dist/files/gapura
		# shellcheck disable=SC2086 # nothing at all when it is empty
		tar -C dist/files --sort=name --owner=0 --group=0 --numeric-owner --mode='u+w,go-w' --mtime="@$when" -cf - \
			LICENSE THIRD_PARTY_NOTICES.txt gapura $extra | gzip -9n >"dist/$name.tar.gz"
		files="$files $name.tar.gz"
		;;
	esac
done
cp packaging/install.sh packaging/install.ps1 dist/
cd dist
# shellcheck disable=SC2086 # a list of names without spaces
sha256sum $files install.sh install.ps1 >checksums.txt
cat checksums.txt
