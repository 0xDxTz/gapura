#!/usr/bin/env bash
# Merges the runs of a benchmark: writes the data of the website and prints the
# table of docs/benchmarks.md.
#
#   bench/merge.sh bench/results/2027-01-01 [site/src/data/benchmark.json]
set -euo pipefail
dir=${1:?the directory with the results}
out=${2:-$dir/benchmark.json}

mkdir -p "$(dirname "$out")"
jq -s --arg runner "${RUNNER_LABEL:-GitHub Actions, ubuntu-24.04}" '
def range_of: map(select(. != null)) | if length == 0 then null else sort as $v |
	{median: (if length % 2 == 1 then $v[length / 2 | floor] else ($v[length / 2 - 1] + $v[length / 2]) / 2 end), min: $v[0], max: $v[-1]} end;
def about($runs):
	{
		gapura: {version: ($runs | map(select(.contender == "gapura").product.versions.gapura | capture("v(?<v>[0-9.]+)").v) | unique | join(", ")), setup: "Installed by its installer as a system service: panel, web interface, database (SQLite) and node in one process. Docker was off.",
			notes: ["memory_docker does not apply: Gapura does not use Docker."]},
		pterodactyl: {version: "Panel 2.0.0, Wings 1.13.6", setup: "The project\u0027s own example Compose file (panel, MariaDB, Redis), with Wings as a system service.",
			notes: ["2.0 supports MariaDB and MySQL only, so the database server cannot be left out.",
				"PHP workers start on demand here, so none are left when nobody uses the panel.",
				"Its login page also loads Google reCAPTCHA by default. That is not counted.",
				"Without containers for the panel, its other documented way, it used 296 MB of memory at rest (one run)."]},
		pelican: {version: "Panel 1.0.1, Wings 1.0.0", setup: "The Compose file of its documentation: one container with SQLite, and Wings as a system service.",
			notes: ["The leanest of the documented Docker setups. The one-command script adds Docker Swarm and Traefik.",
				"Without containers for the panel, its other documented way, it used 242 MB of memory at rest (one run) and less disk.",
				"Four PHP workers wait for visitors at all times; that is its default."]},
		calagopus: {version: "1.2.11 (Panel and Wings)", setup: "The project\u0027s own all-in-one Compose file: one container with panel and Wings, one with PostgreSQL, one with Valkey. Wings starts a small fourth one for the firewall.",
			notes: ["The setup its documentation recommends for a single machine. The larger \"heavy\" images are only needed for extensions.",
				"The panel supports PostgreSQL only, so the database server cannot be left out.",
				"Its login page asks for the user name first and for the password on a second step, without loading the page again.",
				"Without containers for the panel, its other documented way, it used 289 MB of memory at rest (one run) and about half the disk space."]}
	};
def metric($id; $unit; $en; $id_; $explain_en; $explain_id):
	{id: $id, unit: $unit, lower_is_better: true, label: {en: $en, id: $id_}, explain: {en: $explain_en, id: $explain_id}};
# A panel can make the browser load things from elsewhere: reCAPTCHA, in the
# case of Pterodactyl. What that sends depends on who is asking, so only what
# the panel itself sends is compared. The runs have both.
def own_page: .metrics.login_page_bytes = .page.bytes - (.page.bytes_from_other_hosts // 0)
	| .metrics.login_page_requests = .page.requests - .page.from_other_hosts;
# measure.sh does not know the directories of Calagopus. Its installation script
# measured them in the same way at the same moment; the runs have both.
def all_places: .metrics.disk_added += (.product.disk_elsewhere // {} | add // 0);
map(select(.contender | IN("gapura", "pterodactyl", "pelican", "calagopus")) | own_page | all_places | .metrics += (.use.metrics // {})) as $runs | {
	sample: false,
	measured_at: ($runs | map(.date[:10]) | max),
	runner: "\($runner): \($runs[0].machine.cpus) virtual CPUs, \($runs[0].machine.memory / 1000000000 | floor) GB of memory",
	runs: ($runs | group_by(.contender) | map(length) | min),
	method_url: "docs/benchmarks.md",
	contenders: [("gapura", "pterodactyl", "pelican", "calagopus") as $c | ($runs | map(select(.contender == $c))) | select(length > 0) | . as $r | {
		id: $c, name: $r[0].product.name, version: about($runs)[$c].version, setup: about($runs)[$c].setup,
		metrics: ($r[0].metrics | with_entries(.key as $k | .value = ($r | map(.metrics[$k]) | range_of))),
		notes: about($runs)[$c].notes
	}],
	metrics: ([
		metric("memory_idle"; "bytes"; "Memory at rest"; "Memori saat diam";
			"Panel, node, database and web server while nobody uses them. Docker is not included.";
			"Panel, node, database, dan web server saat tidak dipakai. Docker tidak dihitung."),
		metric("memory_docker"; "bytes"; "Memory of Docker"; "Memori Docker";
			"The Docker engine comes on top, unless your machine already runs it for something else.";
			"Tambahan untuk mesin Docker, kecuali Docker memang sudah berjalan di mesin Anda."),
		metric("disk_added"; "bytes"; "Disk space"; "Ruang disk";
			"Programs, images and an empty database, before the first game and without Docker itself.";
			"Program, image, dan database kosong, sebelum ada game dan tanpa Docker itu sendiri."),
		metric("processes"; "count"; "Processes"; "Proses";
			"Processes that keep running while nothing happens, without those of Docker.";
			"Proses yang tetap berjalan saat tidak ada kegiatan, tanpa proses milik Docker."),
		metric("containers"; "count"; "Containers"; "Kontainer";
			"Containers the panel itself needs, before the first game server.";
			"Kontainer yang dibutuhkan panel itu sendiri, sebelum ada server game."),
		metric("cpu_idle"; "percent"; "Processor time at rest"; "Pemakaian prosesor saat diam";
			"Share of one processor core, with health checks and scheduled jobs included.";
			"Bagian dari satu inti prosesor, termasuk pemeriksaan kesehatan dan tugas terjadwal."),
		metric("login_page_bytes"; "bytes"; "First visit to the login page"; "Kunjungan pertama ke halaman masuk";
			"What the panel sends, compressed, to a browser that has never been there.";
			"Yang dikirim panel, terkompresi, ke browser yang belum pernah membukanya."),
		metric("login_page_requests"; "count"; "Requests for the login page"; "Permintaan untuk halaman masuk";
			"How often the browser asks the panel for something during that first visit.";
			"Berapa kali browser meminta sesuatu ke panel pada kunjungan pertama itu."),
		metric("memory_use"; "bytes"; "Memory in use: panel and node"; "Memori saat dipakai: panel dan node";
			"While one Minecraft server runs and a script keeps its console open and asks for its page. The game itself is not included.";
			"Saat satu server Minecraft berjalan, dan sebuah skrip membuka konsolnya serta meminta halamannya. Gamenya sendiri tidak dihitung."),
		metric("memory_use_helper"; "bytes"; "Memory in use: helpers of this game"; "Memori saat dipakai: proses pendamping game ini";
			"What runs next to each game: the shim of Gapura, or the shim and port proxies of Docker.";
			"Yang berjalan di samping tiap game: shim milik Gapura, atau shim dan proxy port milik Docker."),
		metric("memory_use_docker"; "bytes"; "Memory in use: the rest of Docker"; "Memori saat dipakai: Docker selebihnya";
			"The Docker engine without the helpers of this game.";
			"Mesin Docker tanpa proses pendamping game ini."),
		metric("memory_use_total"; "bytes"; "Memory in use, all together"; "Memori saat dipakai, semuanya";
			"Panel, node, helpers and Docker, without the game.";
			"Panel, node, proses pendamping, dan Docker, tanpa gamenya."),
		metric("cpu_use"; "percent"; "Processor time in use: panel and node"; "Pemakaian prosesor saat dipakai: panel dan node";
			"Share of one processor core, in the same five minutes.";
			"Bagian dari satu inti prosesor, dalam lima menit yang sama."),
		metric("cpu_use_helper"; "percent"; "Processor time in use: helpers of this game"; "Pemakaian prosesor saat dipakai: proses pendamping game ini";
			"Share of one processor core."; "Bagian dari satu inti prosesor."),
		metric("cpu_use_docker"; "percent"; "Processor time in use: the rest of Docker"; "Pemakaian prosesor saat dipakai: Docker selebihnya";
			"Share of one processor core."; "Bagian dari satu inti prosesor."),
		metric("cpu_use_total"; "percent"; "Processor time in use, all together"; "Pemakaian prosesor saat dipakai, semuanya";
			"Panel, node, helpers and Docker, without the game. Share of one processor core.";
			"Panel, node, proses pendamping, dan Docker, tanpa gamenya. Bagian dari satu inti prosesor."),
		metric("processes_use"; "count"; "Processes in use, without helpers"; "Proses saat dipakai, tanpa pendamping";
			"Processes of panel and node in the same five minutes."; "Proses panel dan node dalam lima menit yang sama."),
		metric("processes_use_helper"; "count"; "Helpers of this game"; "Proses pendamping game ini";
			"Processes that run next to each game."; "Proses yang berjalan di samping tiap game.")
	] | map(select(.id as $id | $runs | any(.metrics | has($id)))))
}' "$dir"/*-[0-9]*.json >"$out"

jq -r '
def show($unit): if . == null then "n/a" elif $unit == "bytes" then
	(if . >= 1e8 then . / 1e6 | round | tostring + " MB" elif . >= 1e6 then . / 1e5 | round / 10 | tostring + " MB" else . / 1e3 | round | tostring + " kB" end)
	elif $unit == "percent" then "\(. * 100 | round / 100) %" else tostring end;
. as $b | "| | " + (.contenders | map(.name) | join(" | ")) + " |",
"|---|" + (.contenders | map("---:|") | add),
(.metrics[] | . as $m | "| \(.label.en) | " + ($b.contenders | map(.metrics[$m.id] as $v |
	if $v == null then "n/a" else ([$v.median, $v.min, $v.max] | map(show($m.unit))) as [$median, $min, $max] |
	"**\($median)**" + if $min == $max then "" else " (\($min) to \($max))" end end) | join(" | ")) + " |")
' "$out"
