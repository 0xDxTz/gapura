# What the panel costs your machine

Measured on 29 December 2026: Gapura 0.1.0, Pterodactyl 2.0.0 with Wings 1.13.6, and Pelican 1.0.1 with Wings 1.0.0. Panel and node on
one machine, nobody using them, no game server. We make one of the three, so here is everything you need to check us: the method, the
[scripts](../bench), [every single run](../bench/results/2026-12-29), and what the numbers do not say.

| | Gapura | Pterodactyl | Pelican |
|---|---:|---:|---:|
| Memory at rest | **30 MB** (29.9 to 30.4) | **282 MB** (282 to 283) | **342 MB** (333 to 343) |
| Docker's memory, on top | not used | **158 MB** (157 to 159) | **142 MB** (141 to 143) |
| Disk space | **21.7 MB** | **1045 MB** (1044 to 1045) | **755 MB** |
| Processes | **1** | **10** | **10** |
| Containers | **0** | **3** | **1** |
| Processor time at rest, of one core | **0.01 %** (0.01 to 0.02) | **1.9 %** (1.7 to 2.0) | **4.2 %** (3.6 to 4.7) |
| Login page, first visit | **135 kB** | **417 kB** | **498 kB** |
| Requests for the login page | **34** | **87** | **19** |

Median of three runs, in brackets the lowest and highest where they differ. 1 MB is 1,000,000 bytes.

## What the numbers do not say

- **Rest is not load.** We did not measure people clicking, many servers, or large file transfers.
- **It is about the panel, not the games.** A Minecraft server takes the same gigabytes under all three. If your machine has 32 GB, 300 MB will not
  decide anything. On a small one with 2 GB it can.
- **On a machine that only runs a node, the gap in memory is small.** Wings alone used 29 MB (Pterodactyl) and 38 MB (Pelican), about as much
  as all of Gapura. The difference is made by the panel, its database and its workers, and by Docker.
- **Docker may be there already.** Then most of its memory is not extra. That is why it has a row of its own. It used about 110 MB
  before anything was installed.
- **The others do more with it.** A separate database server has room to grow, Pelican keeps PHP workers ready for the next click, and containers give each game its
  own network and file system. [Comparison](comparison.md) lists where they are ahead.
- **Disk space before the first game.** The others then download an image per kind of game; Gapura downloads Java or SteamCMD. Neither is counted.
- **A runner is not your server.** Memory and disk space barely depend on the processor. Processor time does, and the runs got different ones, so
  read that row as an order of magnitude.
- **We did not measure what each running game server adds**: a container with its helper process there, a helper process here.

## Installations without containers for the panel

We used the Docker setups, because Pelican recommends its own and Pterodactyl supports it equally. Both projects also describe an installation with PHP and a web
server directly on the machine. Wings needs Docker either way. We tried each once, with a shorter rest (one minute) and window (two minutes):

| | Pterodactyl | Pelican |
|---|---:|---:|
| Memory at rest | 293 MB | 241 MB |
| Processes | 11 | 9 |
| Processor time at rest, of one core | 1.0 % | 2.3 % |
| Disk space, partly calculated | about 640 MB | about 470 MB |
| Login page, first visit | 1163 kB | 2404 kB |

So Pelican can be had with about 100 MB less memory, and both with much less disk space. Pterodactyl does not use less memory this way. Against the lowest of
these numbers, Gapura still used about an eighth of the memory and a twentieth of the disk space. The login page is larger because the NGINX files on both pages do not
turn on compression for scripts. NGINX can do it.

The disk space is calculated in part, because a GitHub runner has PHP and MySQL on it. We added the installed size of the
packages a plain Ubuntu 24.04 server lacks (251 MB and 74 MB, according to `apt`), the panel's directory (164 and 307 MB), Composer's
cache (22 and 42 MB), Wings, and for Pterodactyl the size of its empty database in the container setup (174 MB).

## How it was measured

**Machine.** GitHub Actions, `ubuntu-24.04`: 2 virtual processors, 8 GB of memory, kernel 7.0, a new virtual machine for every run. Docker 28.0.4 with
`overlay2` is part of that image and was used as it is. On the machines for Gapura, Docker was stopped.

**Installation.** Current stable versions, default settings, no debug mode, plain HTTP on the machine's address.

- **Gapura**: the files of the v0.1.0 release, installed by [install.sh](../packaging/install.sh) as root, as a system service.
- **Pterodactyl**: the [Docker page](https://docs.pterodactyl.io/v2/panel/docker) with the project's example Compose file (panel, MariaDB 11.4, Redis 7.4), and
  [Wings](https://docs.pterodactyl.io/v2/wings/installing) as a system service.
- **Pelican**: the [Compose file](https://pelican.dev/docs/panel/install#docker-compose) of its documentation, one container with SQLite, and
  [Wings](https://pelican.dev/docs/wings/install) as a system service. The recommended one-command script would add Docker Swarm and Traefik.

A run only counts if the login page answers, an administrator exists, and the panel gets an answer from its node.

**Procedure.** Note the state of the empty machine; install; note the disk space; open the login page once in Chrome; request it 20 more times; leave everything
alone for two minutes; then look every five seconds for three minutes.

**What is counted.**

- *Memory* is the sum of PSS from `/proc/<pid>/smaps_rollup`, the median over the window. PSS divides shared memory among those who
  share it, so nothing counts twice. Processes are found by control group: all of a container, of the Wings service, of
  Gapura's service. That includes short-lived ones such as health checks and scheduled jobs.
- *Docker* is `dockerd`, `containerd`, and their helpers for each container and published port.
- *Disk space* is what `du` finds in the directories each one uses, minus what was there before.
- *Processor time* is what the kernel charged to the same control groups during the window, health checks and scheduled jobs included.
- *The login page* is what Chrome 158 receives with an empty cache, headers and compressed bodies, including scripts and fonts.
  Only what the panel itself sends is in the table. Pterodactyl's page also loads Google reCAPTCHA by default: another 24 or 25 requests and 0.6 to 1.2 MB in
  our runs. We left that out, because Google sends more to a browser that looks like a robot, as ours did.

## Where we differ from the official instructions

- **Pterodactyl**: version tag instead of `latest`, as its page advises. Mail goes to the log and telemetry is off, because these machines have no
  mail server and should not show up in the project's statistics. The Compose network got its own address range, because Docker
  can hand out the one Wings wants.
- **Pelican**: version tag instead of `latest`. Its installer is a form in the browser; the script writes the same default settings, runs the same
  migration and creates the account on the command line, then restarts the container. No eggs were selected.
- **Both**: the node was created with the panel's own command instead of the form. Wings was started, then restarted once, where the documentation has a trial run
  first.
- **Gapura**: the installer took the release files from a local directory, because the repository was still private.

## Did we get it wrong?

What we checked before publishing:

- **Did a process escape?** The scripts list every process that is new since the start and belongs to nobody. In the nine runs there was none.
- **Does another method agree?** The kernel's own accounting of memory that belongs to the processes alone (`anon` and `shmem` of the control groups)
  says 11 to 12 MB for Gapura and 210 to 216 MB for each of the others. It leaves out program files mapped into memory, which PSS
  includes. With this method Pelican and Pterodactyl are equal, and the distance to Gapura is larger. The free memory of the whole machine fell by 305 to 311 MB
  with Pterodactyl and 310 to 351 MB with Pelican, growth of Docker included. For Gapura that figure is lost in the noise (from 34 MB less to 5 MB more).
- **Is the disk space right?** The free space of the file system shrank by the same amount, to within 1 MB.
- **Was something still warming up?** Between the first and the last minute of the window, memory changed by 2 % at most. Nothing was swapped out.
- **Do scheduled jobs show?** Every minute both others start PHP for a moment. In those moments we saw up to 321 MB with Pterodactyl and 495 MB with
  Pelican. The median does not show these peaks, the runs do.
- **Are these the scripts that ran?** The nine runs used commit `223110b`. Later changes added the wait for the ports and the installations without
  containers, and changed how the runs are merged, not how they are measured.
- **A failed run.** One run of Pelican stopped during installation because port 443 of the new machine was taken; we do not know by what. It
  had measured nothing yet. We repeated it on another machine, and the scripts now wait for the ports.

## What would make each look better

- **Pterodactyl**: a database server or Redis that you run anyway, or a smaller buffer for MariaDB, which is the largest single part (128 MB).
- **Pelican**: the installation without containers, or fewer waiting PHP workers (`pm.start_servers`, four by default). The largest part is
  its queue worker (about 100 MB).
- **Gapura**: counting only memory that belongs to it alone, 11 MB. Most of the rest is the program file itself.

If you know a documented setup that is leaner, or a mistake in ours, please open an issue.

## Repeat it

On a fresh Ubuntu 24.04 machine (x86-64) that you can throw away, with `curl`, `jq`, `python3` and Google Chrome:

```sh
sudo bench/run.sh pterodactyl pterodactyl-1.json
sudo bench/run.sh pelican pelican-1.json
sudo GAPURA_DIST=/path/to/release bench/run.sh gapura gapura-1.json
```

Use a new machine for each. `GAPURA_DIST` holds the files of a release, or what `make release-local` leaves in `dist/`. Then put the results in one
directory and run `bench/merge.sh DIRECTORY`. The workflow [Benchmark](../.github/workflows/benchmark.yml) does all of it on GitHub, in about an hour of
runner time.
