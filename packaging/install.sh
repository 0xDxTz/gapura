#!/bin/sh
# Installs, upgrades or removes Gapura. Reads nothing from standard input, so
# it can be piped:
#
#   curl -fsSL https://github.com/0xDxTz/game-panel/releases/latest/download/install.sh | sh
#
# As root it installs to /usr/local/bin with a system service; as anyone else
# to ~/.local/bin with a user service. Running it again upgrades. Games keep
# running during an upgrade, data and settings are never touched.
set -eu
umask 022

repo=https://github.com/0xDxTz/game-panel

usage() {
	cat <<'EOF'
Usage: install.sh [options]

  --public-host HOST   name or IP address players connect to. Needed when the
                       machine only knows a private one, as at most cloud
                       providers. For a node it is set in the panel
  --node               install a node that connects to a panel elsewhere,
                       instead of the panel
  --panel URL          address of that panel; needed once
  --token TOKEN        token of the node, shown by the panel; needed once.
                       The environment variable GAPURA_TOKEN works too and does
                       not show up in the process list
  --version VERSION    a release such as v0.1.0; the newest one if left out
  --uninstall          stop games, remove the program and service, keep the data
  --dry-run            only say what would be done
  --help

GAPURA_DOWNLOAD_URL replaces the address of the release files, for a mirror or
a local build (make release-local).
EOF
}

say() { printf '%s\n' "$*"; }
warn() { printf 'Note: %s\n' "$*" >&2; }
fail() {
	printf 'Error: %s\n' "$*" >&2
	exit 1
}

# run does something to the machine, or only says so with --dry-run.
run() {
	if [ "$dry" = 0 ]; then
		"$@"
	elif [ "$1" = ctl ]; then
		shift
		say "would run: $sys $*"
	else
		say "would run: $*"
	fi
}

need() {
	command -v "$1" >/dev/null 2>&1 || fail "$1 is needed but not installed."
}

ctl() {
	if [ "$root" = 1 ]; then systemctl "$@"; else systemctl --user "$@"; fi
}

logs() {
	if [ "$root" = 1 ]; then journalctl "$@"; else journalctl --user "$@"; fi
}

has_systemd() {
	command -v systemctl >/dev/null 2>&1 || return 1
	if [ "$root" = 1 ]; then
		[ -d /run/systemd/system ]
	else
		systemctl --user show --property=Version >/dev/null 2>&1
	fi
}

choose_paths() {
	if [ "$(id -u)" = 0 ]; then
		root=1
		bin=/usr/local/bin/gapura
		units=/etc/systemd/system
		config=/etc/gapura
		data=/var/lib/gapura
		sys='systemctl'
	else
		root=0
		[ -n "${HOME:-}" ] || fail "HOME is not set."
		bin=$HOME/.local/bin/gapura
		config=${XDG_CONFIG_HOME:-$HOME/.config}/gapura
		units=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user
		data=$HOME/.local/share/gapura
		sys='systemctl --user'
	fi
	if [ "$node" = 1 ]; then
		service=gapura-node other=gapura env=$config/node.env
	else
		service=gapura other=gapura-node env=$config/gapura.env
	fi
}

detect_arch() {
	[ "$(uname -s)" = Linux ] || fail "Gapura runs on Linux only, this is $(uname -s)."
	case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) fail "there is no build for $(uname -m). Building from source may work: $repo" ;;
	esac
}

fetch() {
	# Plain http only for an address somebody chose on purpose.
	if [ -n "${GAPURA_DOWNLOAD_URL:-}" ]; then
		curl -fsSL --retry 3 -o "$2" "$1"
	else
		curl -fsSL --retry 3 --proto '=https' -o "$2" "$1"
	fi || fail "could not download $1"
}

# download leaves the unpacked, verified release in $tmp. The checksum finds
# broken downloads; docs/install.md shows how to check who built the file.
download() {
	if [ -n "${GAPURA_DOWNLOAD_URL:-}" ]; then
		from=${GAPURA_DOWNLOAD_URL%/}
	elif [ -n "$version" ]; then
		from=$repo/releases/download/$version
	else
		from=$repo/releases/latest/download
	fi
	archive=gapura_linux_$arch.tar.gz
	if [ "$dry" = 1 ]; then
		say "would download $from/$archive and check its SHA-256"
		return
	fi
	need curl
	need tar
	need sha256sum
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	trap 'exit 1' HUP INT TERM
	say "Downloading $from/$archive"
	fetch "$from/$archive" "$tmp/$archive"
	fetch "$from/checksums.txt" "$tmp/checksums.txt"
	want=$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/checksums.txt")
	got=$(sha256sum "$tmp/$archive" | cut -d ' ' -f 1)
	[ -n "$want" ] || fail "checksums.txt does not mention $archive."
	[ "$want" = "$got" ] || fail "the checksum of $archive is wrong. It was not installed."
	tar -xzf "$tmp/$archive" -C "$tmp" gapura systemd
	"$tmp/gapura" version >/dev/null || fail "the downloaded program does not run on this machine."
}

# replace puts a file in place in one step, so that nobody ever sees half of
# it and a running program can be replaced. It sets changed=1 if it did.
replace() { # source target mode
	if [ "$dry" = 1 ]; then
		say "would install $2"
	elif ! cmp -s "$1" "$2"; then
		mkdir -p "$(dirname "$2")"
		cp "$1" "$2.new"
		chmod "$3" "$2.new"
		mv -f "$2.new" "$2"
		changed=1
	fi
}

write_settings() {
	case $host in *[!A-Za-z0-9.:-]*) fail "--public-host must be a host name or IP address without a port." ;; esac
	if [ "$node" = 1 ]; then
		[ -z "$host" ] || fail "--public-host of a node is set in the panel, under Nodes."
		if [ -z "$panel$token" ]; then
			[ -f "$env" ] || fail "--node needs --panel and --token the first time; the panel shows both when you add a node."
			return 0
		fi
		if [ -z "$panel" ] || [ -z "$token" ]; then fail "--panel and --token belong together."; fi
		case $panel in http://* | https://*) ;; *) fail "--panel must look like https://panel.example.com" ;; esac
		case $panel$token in *[!A-Za-z0-9._~:/@%=+-]*) fail "--panel or --token contains a character that does not belong there." ;; esac
	elif [ -f "$env" ] && [ -z "$host" ]; then
		return 0
	fi
	if [ "$dry" = 1 ]; then
		say "would write $env"
		return 0
	fi
	mkdir -p "$config"
	old=$(umask)
	umask 077
	if [ "$node" = 1 ]; then
		printf 'GAPURA_PANEL=%s\nGAPURA_TOKEN=%s\n' "$panel" "$token" >"$env.new"
	elif [ -f "$env" ]; then
		grep -v '^GAPURA_PUBLIC_HOST=' "$env" >"$env.new" || true
	else
		cat >"$env.new" <<'EOF'
# Settings of "gapura serve". Every flag has a variable: --public-url is
# GAPURA_PUBLIC_URL. "gapura serve --help" lists them. Restart to apply.
#GAPURA_LISTEN=:8420
#GAPURA_SFTP_LISTEN=:2022
#GAPURA_PUBLIC_URL=https://panel.example.com
#GAPURA_PUBLIC_HOST=play.example.com
EOF
	fi
	[ -z "$host" ] || printf 'GAPURA_PUBLIC_HOST=%s\n' "$host" >>"$env.new"
	mv -f "$env.new" "$env"
	umask "$old"
	changed=1
}

# The settings can hold a token or the key of a certificate. Every run repairs
# this, also for files somebody made by hand.
protect_settings() {
	[ "$dry" = 0 ] && [ -d "$config" ] || return 0
	chmod 700 "$config"
	for f in "$config/gapura.env" "$config/node.env"; do
		[ ! -f "$f" ] || chmod 600 "$f"
	done
}

keep_running_after_logout() {
	[ "$root" = 0 ] || return 0
	user=$(id -un)
	[ "$(loginctl show-user "$user" --property=Linger --value 2>/dev/null)" != yes ] || return 0
	say "Your services end when you log out, and games with them. Enabling lingering for"
	say "$user so that they keep running and start at boot (undo: loginctl disable-linger)."
	run loginctl --no-ask-password enable-linger "$user" ||
		warn "that was not allowed. Ask an administrator to run: loginctl enable-linger $user"
}

start() {
	since=$(date '+%Y-%m-%d %H:%M:%S')
	run ctl daemon-reload
	run ctl enable --quiet "$service.service"
	if [ "$changed" = 1 ] || ! ctl is-active --quiet "$service.service"; then
		run ctl restart "$service.service"
	else
		say "Nothing to do: this version is installed and running."
		return 0
	fi
	[ "$dry" = 0 ] || return 0
	see="${sys%systemctl*}journalctl${sys#systemctl} -u $service"
	tries=0
	while [ "$tries" -lt 20 ]; do
		sleep 0.5
		out=$(logs --unit="$service" --since="$since" --output=cat --no-pager 2>/dev/null || true)
		case $out in *'is running at'* | *'onnected to the panel'*) break ;; esac
		tries=$((tries + 1))
	done
	if ! ctl is-active --quiet "$service.service"; then
		printf '%s\n' "$out" | tail -n 5 >&2
		fail "$service does not start. Its log: $see"
	fi
	printf '%s\n' "$out" | grep -E 'is running at|create the first admin|Setup code|onnected to the panel|level=ERROR' ||
		warn "it is not ready yet. The address and the setup code will be in: $see"
	if [ "$node" = 0 ] && ! grep -q '^GAPURA_PUBLIC_HOST=' "$env"; then
		case $out in *'is running at http://'10.* | *'is running at http://'192.168.* | *'is running at http://'172.1[6-9].* | *'is running at http://'172.2[0-9].* | *'is running at http://'172.3[01].*)
			warn "this is a private address. If players come from the internet, run this again with --public-host and the public name or IP address."
			;;
		esac
	fi
}

# Without root, bubblewrap keeps games away from the files of the user. It can
# be missing, and Ubuntu 24.04 does not let it work without a profile.
check_isolation() {
	if ! command -v bwrap >/dev/null 2>&1; then
		warn "bubblewrap is not installed, so games are NOT isolated from your files. Install the package bubblewrap, then run: $sys restart $service"
	elif ! bwrap --unshare-user --unshare-pid --ro-bind / / true >/dev/null 2>&1; then
		warn "bubblewrap does not work on this machine, so games are NOT isolated from your files. Do not run games you do not trust until it does. What to do, on Ubuntu for example: $repo/blob/main/docs/install.md#normal-user-or-root"
	fi
}

install_gapura() {
	detect_arch
	if [ -f "$units/$other.service" ]; then
		fail "$other is installed here, and one machine runs either the panel or a node. Run --uninstall first; it keeps the data."
	fi
	write_settings
	protect_settings
	download
	replace "${tmp:-}/gapura" "$bin" 755
	if ! has_systemd; then
		warn "systemd was not found, so no service was set up. Start it with: $bin ${service#gapura-}"
		return 0
	fi
	if [ "$root" = 1 ]; then unit=$service.service; else unit=user/$service.service; fi
	replace "${tmp:-}/systemd/$unit" "$units/$service.service" 644
	keep_running_after_logout
	start
	[ "$root" = 1 ] || check_isolation
	say
	if [ "$dry" = 0 ]; then say "Installed: $("$bin" version)"; fi
	say "  settings   $env"
	say "  data       $data"
	say "  restart    $sys restart $service"
	case :$PATH: in *":${bin%/*}:"*) ;; *) warn "${bin%/*} is not in your PATH." ;; esac
}

uninstall() {
	[ -f "$bin" ] || fail "Gapura is not installed in ${bin%/*}."
	if has_systemd; then
		for s in gapura gapura-node; do
			[ -f "$units/$s.service" ] || continue
			run ctl disable --now "$s.service"
			run rm -f "$units/$s.service"
		done
		# The games are units of their own, all in this slice.
		if ctl is-active --quiet gapura.slice; then
			say "Stopping games. Large worlds can take a few minutes to save."
			run ctl stop gapura.slice
		fi
		run ctl daemon-reload
	fi
	run rm -f "$bin"
	for f in "$config/gapura.env" "$config/node.env"; do
		[ -f "$f" ] || continue
		moved=$(sed -n 's/^GAPURA_DATA=//p' "$f")
		[ -z "$moved" ] || data=$moved
	done
	say "The program is removed. Worlds, backups and accounts are still there:"
	say "  data       $data"
	say "  settings   $config"
	say "Delete both directories if you do not need them any more."
	[ "$root" = 1 ] || say "Lingering was left as it is; to turn it off: loginctl disable-linger"
}

main() {
	node=0 dry=0 remove=0 panel='' token='' version='' host='' tmp='' changed=0
	while [ $# -gt 0 ]; do
		case $1 in
		--panel | --token | --version | --public-host)
			[ $# -ge 2 ] || fail "$1 needs a value."
			case $1 in
			--panel) panel=$2 ;;
			--token) token=$2 ;;
			--version) version=$2 ;;
			--public-host) host=$2 ;;
			esac
			shift
			;;
		--node) node=1 ;;
		--uninstall) remove=1 ;;
		--dry-run) dry=1 ;;
		-h | --help)
			usage
			return 0
			;;
		*) fail "unknown option $1; see --help" ;;
		esac
		shift
	done
	if [ "$node" = 1 ] && [ -n "$panel" ]; then token=${token:-${GAPURA_TOKEN:-}}; fi
	choose_paths
	if [ "$remove" = 1 ]; then uninstall; else install_gapura; fi
}

# Last line on purpose: a download that breaks off runs nothing.
main "$@"
