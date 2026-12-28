#!/bin/sh
# Prints the licences of everything that ends up in the binary: Go modules,
# the npm packages in the bundle, fonts and icons. Goes into every release.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Gapura contains the following third-party software. Each part is distributed"
echo "under its own licence, printed below; its source is at the address given."

section() { # title directory
	files=$(find "$2" -maxdepth 1 -type f \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' \) | sort)
	if [ -z "$files" ]; then
		echo "no licence file for $1 in $2" >&2
		exit 1
	fi
	printf '\n%s\n%s\n' "================================================================================" "$1"
	printf '%s\n' "$files" | while IFS= read -r f; do
		printf '\n'
		cat "$f"
	done
}

section "The Go standard library, https://go.dev" "$(go env GOROOT)"
GOOS=linux go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/gapura | sort -u >"$tmp/go"
while read -r path version dir; do
	section "$path $version, https://pkg.go.dev/$path@$version" "$dir"
done <"$tmp/go"

# The source maps know what the bundler really used; fonts are not in them.
(cd web && npx vite build --sourcemap --logLevel error --emptyOutDir --outDir "$tmp/ui") >&2
{
	grep -ohE 'node_modules/(@[a-z0-9._-]+/)?[a-z0-9][a-z0-9._-]*' "$tmp"/ui/assets/*.map | cut -d / -f 2-
	(cd web/node_modules && ls -d @fontsource-variable/*)
} | sort -u >"$tmp/npm"
while read -r name; do
	version=$(node -p 'require(process.argv[1]).version' "$PWD/web/node_modules/$name/package.json")
	section "$name $version, https://www.npmjs.com/package/$name/v/$version" "web/node_modules/$name"
done <"$tmp/npm"
