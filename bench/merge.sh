#!/usr/bin/env bash
# Merges the runs of a benchmark: writes the data of the website and prints the
# table of docs/benchmarks.md.
#
#   bench/merge.sh bench/results/2026-12-29 [site/src/data/benchmark.json]
set -euo pipefail
dir=${1:?the directory with the results}
out=${2:-$dir/benchmark.json}

mkdir -p "$(dirname "$out")"
jq -s --arg runner "${RUNNER_LABEL:-GitHub Actions, ubuntu-24.04}" '
def range_of: map(select(. != null)) | if length == 0 then null else sort as $v |
	{median: (if length % 2 == 1 then $v[length / 2 | floor] else ($v[length / 2 - 1] + $v[length / 2]) / 2 end), min: $v[0], max: $v[-1]} end;
def about:
	{
		gapura: {version: "0.1.0", setup: "Installed by its installer as a system service: panel, web interface, database (SQLite) and node in one process. Docker was off.",
			notes: ["memory_docker does not apply: Gapura does not use Docker."]},
		pterodactyl: {version: "Panel 2.0.0, Wings 1.13.6", setup: "The project\u0027s own example Compose file (panel, MariaDB, Redis), with Wings as a system service.",
			notes: ["2.0 supports MariaDB and MySQL only, so the database server cannot be left out.",
				"PHP workers start on demand here, so none are left when nobody uses the panel."]},
		pelican: {version: "Panel 1.0.1, Wings 1.0.0", setup: "The Compose file of its documentation: one container with SQLite, and Wings as a system service.",
			notes: ["The leanest of the documented Docker setups. The one-command script adds Docker Swarm and Traefik.",
				"Four PHP workers wait for visitors at all times; that is its default."]}
	};
def metric($id; $unit; $en; $id_; $explain_en; $explain_id):
	{id: $id, unit: $unit, lower_is_better: true, label: {en: $en, id: $id_}, explain: {en: $explain_en, id: $explain_id}};
. as $runs | {
	sample: false,
	measured_at: ($runs | map(.date[:10]) | max),
	runner: "\($runner): \($runs[0].machine.cpus) virtual CPUs, \($runs[0].machine.memory / 1073741824 | round) GB of memory",
	runs: ($runs | group_by(.contender) | map(length) | min),
	method_url: "docs/benchmarks.md",
	contenders: [("gapura", "pterodactyl", "pelican") as $c | ($runs | map(select(.contender == $c))) | select(length > 0) | . as $r | {
		id: $c, name: $r[0].product.name, version: about[$c].version, setup: about[$c].setup,
		metrics: ($r[0].metrics | with_entries(.key as $k | .value = ($r | map(.metrics[$k]) | range_of))),
		notes: about[$c].notes
	}],
	metrics: [
		metric("memory_idle"; "bytes"; "Memory at rest"; "Memori saat diam";
			"Memory of everything that belongs to the panel and its node while nobody uses it and no game runs: web server, database, workers and node. Docker itself is not included.";
			"Memori semua yang menjadi bagian panel dan node-nya saat tidak ada yang memakai dan tidak ada gim yang berjalan: server web, basis data, worker, dan node. Docker sendiri tidak dihitung."),
		metric("memory_docker"; "bytes"; "Memory of Docker"; "Memori Docker";
			"What the Docker engine uses in addition. If Docker already runs on your machine for something else, most of this is not extra.";
			"Tambahan memori untuk mesin Docker. Kalau Docker memang sudah berjalan di mesin Anda untuk keperluan lain, sebagian besar angka ini bukan beban baru."),
		metric("disk_added"; "bytes"; "Disk space"; "Ruang disk";
			"Space taken by the installation before the first game: programs, container images and an empty database. The Docker engine itself is not included.";
			"Ruang yang terpakai setelah pemasangan, sebelum ada gim: program, image kontainer, dan basis data yang masih kosong. Mesin Docker sendiri tidak dihitung."),
		metric("processes"; "count"; "Processes"; "Proses";
			"Processes that keep running while nothing happens, without those of Docker.";
			"Proses yang tetap berjalan saat tidak ada kegiatan, tidak termasuk proses Docker."),
		metric("containers"; "count"; "Containers"; "Kontainer";
			"Containers the panel itself needs. Game servers come on top.";
			"Kontainer yang dibutuhkan panel itu sendiri. Server gim menambah lagi."),
		metric("cpu_idle"; "percent"; "Processor time at rest"; "Pemakaian prosesor saat diam";
			"Processor time used while nobody does anything, as a share of one core. Health checks and scheduled jobs are included.";
			"Waktu prosesor yang terpakai saat tidak ada yang dikerjakan, dihitung terhadap satu inti. Pemeriksaan kesehatan dan tugas terjadwal ikut dihitung."),
		metric("login_page_bytes"; "bytes"; "First visit to the login page"; "Kunjungan pertama ke halaman masuk";
			"What a browser with an empty cache downloads to show the login page, compressed as the server sends it.";
			"Data yang diunduh browser tanpa cache untuk menampilkan halaman masuk, dalam bentuk terkompresi seperti yang dikirim server."),
		metric("login_page_requests"; "count"; "Requests for the login page"; "Permintaan untuk halaman masuk";
			"Files and answers the browser asks for during that first visit.";
			"Jumlah berkas dan jawaban yang diminta browser pada kunjungan pertama itu.")
	]
}' "$dir"/*-[0-9]*.json >"$out"

jq -r '
def show($unit): if . == null then "n/a" elif $unit == "bytes" then
	(if . >= 1e8 then . / 1e6 | round | tostring + " MB" elif . >= 1e6 then . / 1e5 | round / 10 | tostring + " MB" else . / 1e3 | round | tostring + " kB" end)
	elif $unit == "percent" then "\(.) %" else tostring end;
. as $b | "| | " + (.contenders | map(.name) | join(" | ")) + " |",
"|---|" + (.contenders | map("---:|") | add),
(.metrics[] | . as $m | "| \(.label.en) | " + ($b.contenders | map(.metrics[$m.id] as $v |
	if $v == null then "n/a" elif $v.min == $v.max then $v.median | show($m.unit)
	else "**\($v.median | show($m.unit))** (\($v.min | show($m.unit)) to \($v.max | show($m.unit)))" end) | join(" | ")) + " |")
' "$out"
