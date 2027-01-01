# What the panel costs your machine

Measured on 1 January 2027: Gapura 0.3.0, Pterodactyl 2.0.0 with Wings 1.13.6, Pelican 1.0.1 with Wings 1.0.0, and Calagopus 1.2.11 with
its own Wings of the same version, each the newest stable release that day. Panel and node on one machine, in two states: at rest, and in use with one game server. We make one of the four, so here is everything you need to check us: the method, the
[scripts](../bench), [every single run](../bench/results/2027-01-01), and what the numbers do not say.

## At rest

Nobody uses them, and no game runs.

| | Gapura | Pterodactyl | Pelican | Calagopus |
|---|---:|---:|---:|---:|
| Memory | **33.6 MB** (33.6 to 33.7) | **284 MB** (283 to 284) | **345 MB** (341 to 347) | **288 MB** (288 to 290) |
| Docker's memory, on top | not used | **159 MB** (159 to 166) | **143 MB** (142 to 146) | **161 MB** (161 to 163) |
| Disk space | **23.0 MB** | **1044 MB** (1044 to 1045) | **755 MB** (754 to 755) | **900 MB** (900 to 901) |
| Processes | **1** | **12** | **10** | **23** |
| Containers | **0** | **3** | **1** | **4** |
| Processor time, of one core | **0.02 %** (0.01 to 0.02) | **2.2 %** (1.9 to 2.6) | **3.2 %** (3.2 to 3.7) | **0.29 %** (0.24 to 0.36) |
| Login page, first visit | **137 kB** | **417 kB** | **498 kB** | **812 kB** |
| Requests for the login page | **34** | **87** | **19** | **45** |

## In use

This is a simulation, the same for all four: one Minecraft server (Paper) runs through the panel, and a script keeps its console open and, signed in, asks for the
server's page and for the API every five seconds. A person who just leaves the console open asks for less. **The game itself is not counted**: it took 976 to 1125 MB in these runs,
and [its limits were not quite the same](#how-it-was-measured) everywhere.

| | Gapura | Pterodactyl | Pelican | Calagopus |
|---|---:|---:|---:|---:|
| Memory of panel and node | **35.6 MB** (35.6 to 35.8) | **335 MB** | **391 MB** (391 to 393) | **315 MB** (315 to 316) |
| Memory of the helpers for this game | **11.1 MB** (11.1 to 11.2) | **10.0 MB** (9.9 to 10.4) | **11.9 MB** (11.7 to 12.0) | **9.7 MB** (9.5 to 9.8) |
| Memory of the rest of Docker | not used | **164 MB** (163 to 170) | **148 MB** (148 to 151) | **167 MB** (164 to 169) |
| **Memory, all of this together** | **46.7 MB** (46.7 to 47.0) | **508 MB** (508 to 515) | **552 MB** (551 to 554) | **493 MB** (489 to 495) |
| Processor time of panel and node, of one core | **0.09 %** (0.09 to 0.10) | **3.1 %** (2.6 to 3.8) | **5.1 %** (5.1 to 5.7) | **0.48 %** (0.45 to 0.52) |
| Processor time of the helpers | **less than 0.01 %** | **0.11 %** (0.08 to 0.13) | **0.09 %** (0.08 to 0.09) | **0.09 %** (0.08 to 0.09) |
| Processor time of the rest of Docker | not used | **0.76 %** (0.67 to 0.93) | **0.35 %** (0.33 to 0.36) | **0.37 %** (0.34 to 0.40) |
| **Processor time, all of this together** | **0.09 %** (0.09 to 0.10) | **4.0 %** (3.4 to 4.9) | **5.6 %** (5.5 to 6.1) | **0.93 %** (0.88 to 1.0) |
| Processes of panel and node | **1** | **14** | **10** | **23** |
| Helpers for this game | **1** | **3** | **3** | **3** |

Median of three runs in both tables, in brackets the lowest and highest where they differ. 1 MB is 1,000,000 bytes. The total is taken sample by sample, so it
can differ a little from the sum of the rows.

How much of Docker belongs to the panel depends on your machine. The same runs, counted in three ways:

| Memory in use | Gapura | Pterodactyl | Pelican | Calagopus |
|---|---:|---:|---:|---:|
| Docker is there anyway: panel, node and the helpers for the game | 46.7 MB | 345 MB | 403 MB | 325 MB |
| Only what Docker grew by since before the installation is added | 46.7 MB | 396 MB | 441 MB | 380 MB |
| All of Docker is added, as in the table above | 46.7 MB | 508 MB | 552 MB | 493 MB |

The helpers are the processes that are there because of this one game: for Gapura its own small process that starts the game and holds its console, for the others Docker's
helper for the container and two proxies for its port, for TCP and UDP. In use, that row is the one where Gapura is not ahead: Docker's helpers for a game took less memory with Pterodactyl and Calagopus. More than half of Gapura's 11 MB is its program file, which
the helper shares with the panel. What a second game adds was not measured.

## What changed since the last time

On [29 December 2026](../bench/results/2026-12-29) we measured Gapura 0.1.0, at rest only. It used 30 MB then, and 0.3.0 uses 34 MB. The versions of the other three are the same as then. Two things changed:

- **The machines.** GitHub gives public repositories larger ones: 4 virtual processors and 16 GB now, 2 and 8 GB then. So we measured
  0.1.0 [once more](../bench/results/2027-01-01/gapura-0.1.0), three times: 31 MB. On them Pterodactyl has twelve processes instead of ten, because its web server starts one for
  each processor.
- **Gapura grew**: by about 3 MB of memory and 1.3 MB of disk space from 0.1.0 to 0.3.0. At rest Pterodactyl took 9.4 times as much memory as
  Gapura in December, and 8.5 times now.

## What the numbers do not say

- **One session is not load.** The second table is one simulated session, one server and a request every 2.5 seconds on average. We did not measure many people, many servers, or large file transfers. Calagopus publishes
  [its own measurements](https://calagopus.com/docs/about/benchmarks), in which it answers many times more requests than Pterodactyl and Pelican. We did not check them, and
  Gapura is not in them.
- **A script, not a browser.** It asks for the page and for what the API says about the server. A browser would also ask for other things, different ones in each panel. Pelican builds its page on the server, the other
  three send a small shell that the browser fills.
- **Not all consoles say the same.** Wings sends the use of processor and memory every second, Gapura every two seconds.
- **It is about the panel, not the games.** A Minecraft server takes gigabytes under all four. If your machine has 32 GB, 300 MB will not
  decide anything. On a small one with 2 GB it can.
- **On a machine that only runs a node, the gap in memory is small.** Wings alone used 29 MB (Pterodactyl), 38 MB (Pelican) and 36 MB
  (Calagopus) at rest, about as much as all of Gapura, and that of Pterodactyl a little less. The difference is made by the panel, its database and its workers, and by Docker.
- **Docker may be there already.** Then most of its memory is not extra. That is why it has a row of its own. It used about 110 MB
  before anything was installed.
- **The others do more with it.** A separate database server has room to grow, Pelican keeps PHP workers and Calagopus ten database
  connections ready for the next click, and containers give each game its
  own network and file system. The [comparison](comparison.md) has the rest.
- **Disk space before the first game.** The others then download an image per kind of game; Gapura downloads Java or SteamCMD. Neither is counted.
- **A runner is not your server.** Memory and disk space barely depend on the processor. Processor time does, and the runs got different ones, so
  read that row as an order of magnitude.
- **One game, one kind.** We measured the helpers of one Minecraft server. A game with more ports has more proxies with Docker.

## Installations without containers for the panel

We used the Docker setups, because Pelican and Calagopus recommend their own and Pterodactyl supports it equally. Pterodactyl and Pelican also describe an
installation with PHP and a web server directly on the machine, Calagopus one from packages. Wings needs Docker either way. We tried each once, at rest only:

| | Pterodactyl | Pelican | Calagopus |
|---|---:|---:|---:|
| Memory at rest | 296 MB | 242 MB | 289 MB |
| Processes | 13 | 11 | 22 |
| Processor time at rest, of one core | 0.85 % | 2.7 % | 0.21 % |
| Disk space, partly calculated | about 640 MB | about 470 MB | about 410 MB |
| Login page, first visit | 1163 kB | 2404 kB | 812 kB |

So Pelican can be had with about 100 MB less memory, and all three with much less disk space. Pterodactyl does not use less memory this way, and
neither does Calagopus. Against the lowest of these numbers, Gapura still used about a seventh of the memory and an eighteenth of the disk space. The login pages of Pterodactyl and Pelican are larger because the NGINX
files in their documentation do not turn on compression for scripts. NGINX can do it. Calagopus compresses them itself.

The disk space is calculated in part, because a GitHub runner has PHP and MySQL on it. We added the installed size of the
packages a plain Ubuntu 24.04 server lacks (251 MB and 74 MB, according to `apt`), the panel's directory (164 and 307 MB), Composer's
cache (22 and 42 MB), Wings, and for Pterodactyl the size of its empty database in the container setup (174 MB).
For Calagopus it is the packages of PostgreSQL 18 and Valkey (213 MB, again according to `apt`), its program (110 MB), the copy of Wings it unpacks when
it starts (42 MB), and the database (49 MB).

## How it was measured

**Machine.** GitHub Actions, `ubuntu-24.04`: 4 virtual processors, 16 GB of memory, kernel 7.0, a new virtual machine for every run. Docker 28.0.4 with
`overlay2` is part of that image and was used as it is. On the machines for Gapura, Docker was stopped.

**Installation.** Current stable versions, default settings, no debug mode, plain HTTP on the machine's address.

- **Gapura**: the files of the v0.3.0 release, installed by [install.sh](../packaging/install.sh) as root, as a system service.
- **Pterodactyl**: the [Docker page](https://docs.pterodactyl.io/v2/panel/docker) with the project's example Compose file (panel, MariaDB 11.4, Redis 7.4), and
  [Wings](https://docs.pterodactyl.io/v2/wings/installing) as a system service.
- **Pelican**: the [Compose file](https://pelican.dev/docs/panel/install#docker-compose) of its documentation, one container with SQLite, and
  [Wings](https://pelican.dev/docs/wings/install) as a system service. The recommended one-command script would add Docker Swarm and Traefik.
- **Calagopus**: the [all-in-one Compose file](https://calagopus.com/docs/panel/installation/docker) that its documentation recommends for a single machine, installed as in
  [Your first VPS](https://calagopus.com/docs/panel/installation/first-vps) without a domain: panel and Wings in one container, PostgreSQL 19, Valkey 9.2. The "heavy" images are only for
  extensions, so we did not use them. Wings starts the fourth container itself, for firewall rules.

A run only counts if the login page answers, an administrator exists, and the panel gets an answer from its node. In the second part the game also has to answer a
command in the console before and after the window, and no request may fail.

**Procedure at rest.** Note the state of the empty machine; install; note the disk space; open the login page once in Chrome; request it 20 more times; leave everything
alone for two minutes; then look every five seconds for three minutes.

**Procedure in use**, on the same machine right after that, by [one script](../bench/use.py) for all four: sign in with name and password; create the server through the panel's API, accept the
[Minecraft EULA](https://aka.ms/MinecraftEULA), start it and wait until it runs; open the console over the panel's own WebSocket and type a command; from then on ask every five seconds
for the page of the server and for what the API says about it; after three minutes, look every three seconds for five minutes. In those five minutes there were 60 requests for
the page and 60 to the API in every run, and none failed.

**The game** was Paper 26.3, build 279, on Java 25 with a limit of 2 GB, and nobody played. Gapura used its own template. The other three got the same egg, the one that comes with Pterodactyl, so their container is the
same too. All four were told 2048 MiB, but they make different things of it: Gapura starts Java with a heap of at most 1587 MiB (`-Xmx1587M`) and lets the whole unit have 2252 MiB, the egg starts
it with `MaxRAMPercentage=95.0`. So the game does not behave exactly the same, which is one more reason to leave it out.

**What is counted.**

- *Memory* is the sum of PSS from `/proc/<pid>/smaps_rollup`, the median over the window. PSS divides shared memory among those who
  share it, so nothing counts twice. Processes are found by control group: all of a container, of the Wings service, of
  Gapura's service. That includes short-lived ones such as health checks and scheduled jobs.
- *Docker* is `dockerd`, `containerd`, and their helpers for each container and published port. In use, the helpers of the game have a row of their own.
- *The game* is everything in its container, or in the unit Gapura runs it in, except Gapura's own helper. Its processor time is left out in the same way.
- *Disk space* is what `du` finds in the directories each one uses, minus what was there before. The script that looks knows the
  directories of the first three; those of Calagopus are measured by its installation script in the same way, right before (71 MB, nearly all of it the
  database). [merge.sh](../bench/merge.sh) adds the two.
- *Processor time* is what the kernel charged to the same control groups during the window, health checks and scheduled jobs included.
- *The login page* is what Chrome 158 receives with an empty cache, headers and compressed bodies, including scripts and fonts.
  Only what the panel itself sends is in the table. Pterodactyl's page also loads Google reCAPTCHA by default: another 23 or 24 requests and 0.6 to 1.2 MB in
  our runs. We left that out, because Google sends more to a browser that looks like a robot, as ours did.

## Where we differ from the official instructions

- **Pterodactyl, in use**: its login form asks Google whether a script is at work, and ours is one. Before the second part we turned that off with the setting the panel has for it
  (`RECAPTCHA_ENABLED`), which starts the panel's container again. At rest it had the default.
- **Pterodactyl**: version tag instead of `latest`, as its page advises. Mail goes to the log and telemetry is off, because these machines have no
  mail server and should not show up in the project's statistics. The Compose network got its own address range, because Docker
  can hand out the one Wings wants.
- **Pelican**: version tag instead of `latest`. Its installer is a form in the browser; the script writes the same default settings, runs the same
  migration and creates the account on the command line, then restarts the container. No eggs were selected.
- **Calagopus**: version tag instead of `aio`, and the Compose file as it was on that day. The script answers the setup wizard through the panel's own
  interface: account, address, no egg repositories, no location, as its guide says. Telemetry is off, for the same reason as above. For the installation from packages, two names in the
  documentation did not fit Ubuntu 24.04: `valkey-server` instead of `valkey`, and the program is called `calagopus-panel-aio`.
- **Pterodactyl and Pelican**: the node was created with the panel's own command instead of the form. Wings was started, then restarted once, where the documentation has a trial run
  first.
- **Gapura**: the installer took the release files from a local directory, after their checksums were compared.

## Did we get it wrong?

What we checked before publishing:

- **Did a process escape?** The scripts list every process that is new since the start and belongs to nobody. In the twelve runs of the two tables, and in those of Gapura 0.1.0, there was none, in either state. In the one run of Pelican without containers there were 115 MB of others,
  among them a PHP 8.3 that Pelican, which used 8.5, did not need; they are not in its numbers.
- **Does another method agree?** The kernel's own accounting of memory that belongs to the processes alone (`anon` and `shmem` of the control groups)
  says 13 MB for Gapura at rest, 153 to 157 MB for Calagopus, and 216 to 217 MB for each of the other two. It leaves out program files mapped into memory, which PSS
  includes. In use, without the helpers, it says 21 MB for Gapura, 181 to 183 MB for Calagopus, 239 MB for Pterodactyl and 263 to 268 MB for Pelican. The free memory of the whole machine fell at rest by 319 to 375 MB
  with Pterodactyl, 328 to 355 MB with Pelican, 265 to 294 MB with Calagopus and 26 to 70 MB with Gapura, growth of Docker included.
- **Is the disk space right?** The free space of the file system shrank by the same amount, to within 1 MB.
- **Was something still warming up?** Between the first and the last minute of the window, memory changed by 3 % at most at rest and by 4 % in use. Nothing was swapped out.
- **Do scheduled jobs show?** Every minute Pterodactyl and Pelican start PHP for a moment. In those moments we saw up to 443 MB with Pelican at rest, and up to 354 MB with Pterodactyl and 549 MB with
  Pelican in use. The median does not show these peaks, the runs do. Calagopus stayed below 297 MB at rest and 323 MB in use.
- **Is the first table measured as before?** Yes, with the same scripts, rest and window. The second part begins when the first is written down.
- **A failed run.** One run of Pterodactyl stopped before it installed anything, because a program of GitHub's listens on port 443 of some of its machines. The scripts leave that
  program alone and give up. We repeated the run on another machine.

## What would make each look better

- **Pterodactyl**: a database server or Redis that you run anyway, or a smaller buffer for MariaDB, which is the largest single part (127 MB).
- **Pelican**: the installation without containers, or fewer waiting PHP workers (`pm.start_servers`, four by default). The largest part is
  its queue worker (about 104 MB).
- **Calagopus**: fewer waiting database connections, or a PostgreSQL that you run anyway (91 to 94 MB here). The largest part is the panel itself (148 to 151 MB); it
  unpacks its Wings at every start and may keep some of that memory. We did not let it run for days. [Its documentation](https://calagopus.com/docs/panel/overview) shows a panel with 50 servers at 88 MiB, as Docker
  counts it, which is another way.
- **Gapura**: counting only memory that belongs to it alone, 13 MB at rest. Most of the rest is the program file itself.

If you know a documented setup that is leaner, or a mistake in ours, please open an issue.

## Repeat it

On a fresh Ubuntu 24.04 machine (x86-64) that you can throw away, with `curl`, `jq`, `python3` and Google Chrome:

```sh
sudo bench/run.sh pterodactyl pterodactyl-1.json
sudo bench/run.sh pelican pelican-1.json
sudo bench/run.sh calagopus calagopus-1.json
sudo GAPURA_DIST=/path/to/release bench/run.sh gapura gapura-1.json
```

`USE=no` in front of `bench/run.sh` leaves out the second part. With it, you accept the Minecraft EULA. Use a new machine for each. `GAPURA_DIST` holds the files of a release, or what `make release-local` leaves in `dist/`. Then put the results in one
directory and run `bench/merge.sh DIRECTORY`. The workflow [Benchmark](../.github/workflows/benchmark.yml) does all of it on GitHub, in about three hours of
runner time, and about twenty minutes on the clock.
