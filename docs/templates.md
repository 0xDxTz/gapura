# Game templates

A template is one YAML file that tells Gapura how to install, start, watch and stop one kind of game
server. If you can run your game's server by hand on Linux, you can write its template. You do not need
Go, Docker or the source code of the panel.

1. [Write one in ten minutes](#write-one-in-ten-minutes)
2. [A full example, line by line](#a-full-example-line-by-line)
3. [Install scripts](#install-scripts)
4. [Start, stop and ready](#start-stop-and-ready)
5. [Changing config files](#changing-config-files)
6. [Plugins and mods](#plugins-and-mods)
7. [Field reference](#field-reference)
8. [Importing Pterodactyl and Pelican eggs](#importing-pterodactyl-and-pelican-eggs)
9. [Contributing a template](#contributing-a-template)

## Write one in ten minutes

First run the server by hand once, in an empty directory, and note four things: how you got the files,
the command that starts it, the console line that says it is ready, and how it stops cleanly.

Then copy [`templates/generic.yaml`](../templates/generic.yaml) or the template of a similar game, fill in
what you noted, and try it:

1. In the panel, open **Templates**, choose **Import**, and paste the file. Mistakes are reported with
   their line number.
2. Create a server from it. The console shows the output of the install script.
3. Check the list in [Contributing a template](#contributing-a-template).

After a change, raise `version`, import the file again and use **Reinstall** on the test server.

## A full example, line by line

```yaml
id: example-game                 # unique, lower case, words joined by dashes
name: Example                    # what people pick from the list
game: Example Game               # groups variants of the same game (Paper, Fabric, ...)
category: survival
description: A small survival game with a server you can download.
website: https://example.com/server
version: 1                       # raise it with every change
color: "#3c8f5a"                 # tints the emblem of the server
systems: [linux]                 # where it runs; also macos and windows, if you tried it there

variables:                       # what people can set, in this order
  - key: VERSION                 # the name in scripts and placeholders
    name: Version
    description: latest, or a release such as 1.4.2.
    type: string
    default: latest
    required: true
    pattern: latest|[0-9]+(\.[0-9]+)*
    reinstall: true              # only takes effect after a reinstall
  - key: SLOTS
    name: Player slots
    description: How many people can play at once.
    type: int
    default: "8"                 # defaults are always text, so quote numbers
    min: 1
    max: 64
  - key: WORLD_SIZE
    name: World size
    description: Large worlds need more memory.
    type: select
    options: ["1", "2"]          # what the game wants to read
    labels: { "1": Small, "2": Large }   # what people see
    default: "1"
  - key: ADMIN_PASSWORD
    name: Admin password
    description: Gives full control inside the game.
    type: secret
    required: true               # no default: a shared default password is worse than none

ports:
  - { name: game, protocol: udp, default: 7777 }               # the first one is what players connect to
  - { name: query, protocol: udp, default: 7778, offset: 1 }   # always the first port + 1
limits: { memory_mb: 2048, disk_mb: 5120 }                     # recommended, people can change it

install:
  script: |
    releases=$(curl -fsSL https://example.com/api/releases)
    if [ "$VERSION" = latest ]; then
      [[ $releases =~ \"latest\":\"([^\"]+)\" ]] || { echo "The list of releases has changed."; exit 1; }
      VERSION=${BASH_REMATCH[1]}
    fi
    echo "Downloading Example $VERSION."
    curl -fsSL -o server.tar.gz "https://example.com/download/$VERSION.tar.gz"
    curl -fsSL "https://example.com/download/$VERSION.sha256" | sha256sum -c --quiet
    tar -xzf server.tar.gz
    rm server.tar.gz

start: exec ./example-server -port {{PORT}} -name "$SERVER_NAME"
stop: { command: quit, timeout_seconds: 60 }
ready: { regex: 'Listening on port \d+' }

files:                           # changed before every start
  - path: config/server.json
    format: json
    create: true
    set:
      slots: "{{SLOTS}}"
      world.size: "{{WORLD_SIZE}}"
      admin_password: '"{{ADMIN_PASSWORD}}"'   # inner quotes: always text, even if it is 1234

query: { type: source, port: query }           # shows how many players are online
notices:
  - The first start creates the world and can take a few minutes.
```

### Names you can use

Every variable, plus these:

| Name | Value |
|---|---|
| `SERVER_ID`, `SERVER_NAME` | id and name of the server in the panel |
| `MEMORY_MB`, `CPU_PERCENT`, `DISK_MB` | its limits; CPU and disk are 0 when unlimited |
| `BIND_IP` | the address to listen on, usually `0.0.0.0` |
| `PORT` | the first port |
| `PORT_QUERY`, `PORT_RCON`, … | every port, by its name in upper case |

There are two ways to use them:

- **As a placeholder**, `{{SLOTS}}`, in `start`, `env`, `files[].set` and `runtime.java`. The text is inserted
  as it is. A name that does not exist is an error when the template is loaded.
- **As an environment variable**, `"$SLOTS"`, in `install.script` and `start`; the game process sees them too.

Use the environment variable, in double quotes, for anything a person types freely: a server called
`Bob's "best" server` breaks a command that contains `"{{SERVER_NAME}}"`, but not one with `"$SERVER_NAME"`.
Install scripts are never filled in with placeholders, so `{{SLOTS}}` in a script is an error.

## Install scripts

The script runs with `bash -euo pipefail` in the server directory: it stops at the first command that
fails, and at any variable that is not set. A non-zero exit code means the installation failed, and the
console shows why, so end your own checks with a sentence and `exit 1`.

It runs in the same sandbox as the game:

- It is not root, and there is no `apt`. The whole system is read-only except the server directory.
- The server directory is `$HOME`, and appears as `/home/container`.
- `/tmp` is in memory and counts toward the memory limit. Download into the server directory and delete
  archives afterwards.
- You can rely on bash, coreutils, grep, sed, `curl`, `tar`, gzip and `unzip`. Nearly every machine also has
  `xz` and `bzip2`. **Do not use `jq` or `python`.**
- With `runtime: { java: "21" }`, `java` is in the path. With `runtime: { steamcmd: true }`, `"$STEAMCMD"` is the
  program to call. Nothing else is provided.

**On macOS and Windows** there is no sandbox: the server directory is where it really is, so use `$HOME` or relative paths, never
`/home/container`. On Windows the script runs in the bash of [MSYS2](https://www.msys2.org) with the tools listed above, `unzip` only with `-q`, `-o`,
`-p`, `-x` and `-d`. `$OS` is `Windows_NT` there and `uname -s` says `Darwin` on macOS, whose bash is version 3.2 and whose `sed -i` wants an argument.
`ln -s` makes a copy on Windows.

**It must be able to run again.** Reinstall is how people update, and it runs the script in the same
directory. Replace the program, but keep worlds and edited settings:

```bash
[ -e server.cfg ] || cp server.example.cfg server.cfg
```

**Download first, then replace.** When a download breaks off, the old server still works:

```bash
curl -fsSL -o server.jar.new "$url"
echo "$sha256  server.jar.new" | sha256sum -c --quiet
mv server.jar.new server.jar
```

Always use `-f`, or curl saves the error page and reports success. Check a checksum whenever the vendor
publishes one. Resolve `latest` in the script, never write today's version into the template.

**Reading JSON without jq.** Bash can match a regular expression and give you the parts in brackets. This is
enough for the APIs of nearly all games:

```bash
info=$(curl -fsSL https://example.com/api/latest)
[[ $info =~ \"version\":\ *\"([^\"]+)\" ]] || { echo "The answer of example.com has changed."; exit 1; }
version=${BASH_REMATCH[1]}
```

It takes the first match. For all matches, use `grep -o`. Avoid `| head -1`: with `pipefail` it can fail
when the list is long; use `| sed -n 1p`.

**Steam games** install without an account when Valve allows it. SteamCMD sometimes fails on its first run, so
try more than once:

```bash
for try in 1 2 3; do
  "$STEAMCMD" +force_install_dir "$PWD" +login anonymous +app_update 896660 validate +quit && break
  [ "$try" -lt 3 ] || { echo "Steam did not deliver the game."; exit 1; }
done
```

## Start, stop and ready

`start` is one command line for `/bin/sh` (not bash), run in the server directory. Begin it with `exec`, so that
signals reach the game and not a shell in between.

`stop` is either `command`, which is typed into the console, or `signal` (`SIGINT`, `SIGTERM` or `SIGQUIT`). Choose
what saves the world. After `timeout_seconds` the game is killed, so be generous: large worlds take time.

`ready.regex` moves the server from *starting* to *running* when a console line matches. Pick the last line
before players can join, and leave out parts that change, such as times. Without it, the server counts as
running at once. A game that ends by itself with exit code 0 counts as stopped once it was ready, and as
crashed before that.

Some programs hide their output or ignore commands unless they run in a terminal. Try `tty: true` for those.

**Memory of Java servers.** A server is killed when it uses more than its memory limit plus 10%. Java needs a
few hundred MB besides its heap, so `-Xmx{{MEMORY_MB}}M` sooner or later ends in a killed server. All templates here use
the same rule, computed by the shell:

```yaml
start: exec java -Xmx$((MEMORY_MB * 9 / 10 - 256))M -jar server.jar
```

That is 1587 MB of heap for a 2 GB server and 7116 MB for 8 GB.

## Changing config files

Entries in `files` are applied before every start. Only the keys you name are changed; comments, order and all
other settings stay as people left them. So name only what the panel must control (ports) and what you offer
as a variable, because edits to those keys in the file are overwritten.

Some of those settings also have a command in the game, such as `whitelist on` in Minecraft. Name their keys in
`keep`, or the next start undoes what someone did there:

```yaml
files:
  - path: server.properties
    format: properties
    keep: [white-list]
    set:
      white-list: "{{WHITELIST}}"
      server-port: "{{PORT}}"
```

A kept key is written when its setting was changed in the panel since the last start, and when the file or the key
does not exist yet. Otherwise the file is right. The last change wins, wherever it was made. The panel goes on
showing its own setting, not what the file says.

A missing file is skipped unless `create: true`. If the game writes its config on the first start, that first
start does not know your settings. Then create the file, or let the install script copy the example that comes
with the game.

| `format` | A key is | Notes |
|---|---|---|
| `properties` | `server-port` | Java's format, including its escapes for accents and symbols. Only for Java programs. |
| `ini` | `Section.Key`, or `Key` without a section | The key is the part after the last dot. Use it for any plain `key=value` file. |
| `json` | `network.port`, `listeners.0.host` | Dots go deeper, numbers pick from a list. Comments in the file are not supported. |
| `yaml` | as in `json` | Comments are kept. |
| `text` | the beginning of a line | The whole line is replaced, its indentation is kept. For everything else. |

In JSON and YAML, a value takes the type that is already in the file. For a new key, `true`, `false` and numbers are
recognised. Put double quotes inside the value to force text: `'"{{PASSWORD}}"'`.

In `text`, the new line has to begin with the key, or it could not be found again at the next start. A line that does
not exist is not added, except to an empty file:

```yaml
set:
  "bind =": 'bind = "{{BIND_IP}}:{{PORT}}"'
```

## Plugins and mods

With `addons`, the server gets a tab where people search [Modrinth](https://modrinth.com) and
[Hangar](https://hangar.papermc.io) and install plugins or mods that fit, with everything those need:

```yaml
addons:
  kind: plugin                      # or mod
  dir: plugins                      # where the .jar files go
  loaders: [paper, spigot, bukkit]  # as Modrinth names them, best first
  hangar: PAPER                     # PAPER, VELOCITY or WATERFALL; leave it out for anything else
  version_file: .game-version       # written by your install script
```

What fits depends on the exact version of the game, and the setting may say `latest`. So let the install script write the
version it really installed into `version_file`, as the last thing it does: `echo "$v" > .game-version`. Without
that file the panel looks at the variable `VERSION`; when that is no number either, people have to pick versions themselves.

## Field reference

| Field | Meaning |
|---|---|
| `id` | Unique name: lower-case letters, digits and dashes. Never change it later. |
| `name`, `game` | Name of this variant, and of the game itself. |
| `category` | `minecraft`, `survival`, `shooter`, `sandbox`, `racing`, `voice` or `generic`. |
| `description` | One or two short sentences, at most 160 characters: what is it, who is it for. |
| `author`, `website` | Optional. The website should help people run the server. |
| `version` | Whole number. Raise it with every change. |
| `color` | `"#rrggbb"`, in quotes. |
| `systems` | What the server runs on: `linux`, `macos`, `windows`. Without it only `linux`. SteamCMD and Wine are for Linux only, and on Windows there is no `tty`, and no way to stop a server but a command or `SIGINT` (Ctrl+C). |
| `verified` | Only for templates that were really installed, started and stopped, by a person or by the workflow *Verify templates*. |
| `evidence` | How far that went: `starts`, `answers` (the game answered a question over the network), `joined` (test clients were in the world) or `played` (people outside the project played on it). In doubt the lower one. Needs `verified: true`. [Project status](status.md#games) has to say the same in words; a test compares them. |
| `runtime.java` | Java major version: `"21"`, or `"{{JAVA_VERSION}}"`. Downloaded when needed. |
| `runtime.steamcmd` | `true` provides `$STEAMCMD`. |
| `runtime.wine` | `true` when the server is a Windows program. Wine must be installed on the machine. |
| `variables` | See below. |
| `ports` | At least one. See below. |
| `limits.memory_mb` | Recommended memory. Required. |
| `limits.cpu_percent` | 100 is one core. 0 or missing is unlimited. |
| `limits.disk_mb` | 0 or missing is unlimited. |
| `install.script` | See [Install scripts](#install-scripts). May be empty. |
| `start`, `tty`, `stop`, `ready` | See [Start, stop and ready](#start-stop-and-ready). |
| `stop.timeout_seconds` | Seconds until the game is killed. Default 30, at most 3600. |
| `env` | More environment variables for the script and the game. Values may use placeholders. |
| `files` | See [Changing config files](#changing-config-files). |
| `query` | How to ask for the number of players. `type` is `minecraft` (Java Edition), `bedrock` or `source` (Steam games); `port` is the name of a port. |
| `addons` | See [Plugins and mods](#plugins-and-mods). |
| `notices` | Shown before the server is created: licences, keys people need, opening a port in a router. |

Unknown fields are errors, so that a typo cannot go unnoticed.

### Variables

| Field | Meaning |
|---|---|
| `key` | Upper-case letters, digits and `_`. Names from the table above, `PATH`, `HOME`, `PORT_…` and `LD_…` are reserved. |
| `name`, `description` | What people read. Say what it does and when they need it, not how it works. |
| `type` | `string`, `int`, `bool`, `select` or `secret`. A `bool` becomes `true` or `false`. A `secret` is hidden from members who may not change settings. |
| `default` | Text, so quote numbers and booleans. |
| `options` | For `select`: the values the game understands. |
| `labels` | For `select`: a readable name for some or all options. |
| `required` | May not be empty. For a `bool` it means the box must be ticked, which is meant for licences. |
| `pattern` | Regular expression ([RE2](https://github.com/google/re2/wiki/Syntax)) that the whole value must match. |
| `min`, `max` | Limits of the number for `int`, of the length for `string` and `secret`. |
| `admin_only` | Only administrators can change it. |
| `reinstall` | The panel tells people that the change needs a reinstall. |

Every value is a single line of at most 4096 bytes.

If a game has a licence that people must accept, add a required `bool` with the default `"false"` and a notice.
Never accept it for them.

### Ports

| Field | Meaning |
|---|---|
| `name` | Lower-case letters, digits and `_`. Becomes `PORT_<NAME>`. |
| `protocol` | `tcp`, `udp` or `both`. |
| `default` | The port the game normally uses. The panel picks another one when it is taken. |
| `offset` | Ties the port to the first one: it always is the first port plus this number. For games that count their other ports themselves. `default` must match. Not allowed on the first port. |
| `internal` | `true` for ports that run the server instead of the game: rcon, telnet, web admin. They are never opened on the router or published through a relay. Not allowed on the first port. |

| `listens` | `tcp`, `udp` or `both`: what of the protocol is open as soon as the server is ready. The node then looks, and the console and the panel say so when nobody can join. Leave it out when you are not sure. Needs `ready`. |
| `must_be_free` | `true` when the game cannot open a TCP port on which somebody was connected a moment ago. The start then waits until it can. |

**How to find out.** While the server runs, `ss -lntu` lists what it listens on. Some games open a port only when somebody joins, or
not at all: Bedrock does so with its UDP port and Valheim with its game port. Do not promise those in `listens`.
On macOS and Windows only TCP is looked at.

When a server that had a connection stops, the system remembers that connection for a minute (`TIME_WAIT`). Most games ask for the port with
`SO_REUSEADDR` and get it regardless. A game that does not may fail with "address already in use", or start without saying a word and
let nobody in. To find out, join, restart the server at once, and look whether it listens again. Or run
`strace -f -e trace=setsockopt,bind` on it. Set `must_be_free` only then, because its players wait up to a minute for a restart.

The node tries the ports of every game before a start, with `SO_REUSEADDR` unless `must_be_free` is set, and waits up to three minutes for old connections
to expire. When a running program has the port that players need, the start fails at once and the console says why. Other ports that are taken are
only mentioned.

Name every port the game opens to the outside, even if people rarely need it, or two servers on one machine
will fight over it.

## Importing Pterodactyl and Pelican eggs

Paste an egg (JSON or YAML) into **Templates → Import**. The panel converts it, shows the result as a template and
lists in plain words what you should look at. Nothing is saved until you confirm.

What is converted: variables and their rules, the start command, stop, the text that marks the server as started,
config files, the Java version, the EULA question, and paths such as `/mnt/server`.

Eggs are written for Docker images with a root shell, so some need a hand:

- **Packages.** `apt install` is removed. The packages are listed; the machine must have them.
- **`jq`, `wget`, `python`** in the install script work only if the machine has them. Rewriting the script
  [without jq](#install-scripts) is better.
- **Special images**, for instance for .NET or Node.js, contain programs that are missing here.
- **Update on start** (`AUTO_UPDATE`) is done by the image. Use **Reinstall** instead.
- **XML files and rules with `*`** are not supported.
- **Memory and default port** are not part of an egg. Correct the guesses.
- Extra ports such as `QUERY_PORT` become real ports of the server.

Always create one test server before you give the template to others.

## Contributing a template

Put the file in [`templates/`](../templates), named after its `id`, and run:

```sh
go test ./internal/template     # needs only Go; checks every template, script syntax included
```

Before you open the pull request, go through this on a real panel:

- [ ] A fresh server installs with the default settings, and with one older version if you offer versions.
- [ ] It turns to *running* when players can really join, not earlier.
- [ ] It listens on the port the panel shows. Try one that is not the default.
- [ ] After somebody was on, a quick restart lets them in again; if not, see `must_be_free` under [Ports](#ports).
- [ ] *Stop* ends it cleanly, well before the timeout, and the world is still there afterwards.
- [ ] *Reinstall* keeps the world and changed settings.
- [ ] The recommended memory is enough for a few players.
- [ ] The number of players appears, if you set `query`.
- [ ] Texts are short, plain and free of marketing.

The part of this that a script can do also runs on GitHub's machines: a maintainer starts the workflow
[*Verify templates*](../.github/workflows/verify-templates.yml), which installs the game for real, starts it, comes in as a player where
a program can ([how](../tests/joins/README.md)), types a command where the game has a console, stops it, checks that the world was saved, starts it at once and comes in again. Ask for it in the pull request, above all for
games that are too large for your own machine. A new game needs a few lines in
[`tests/joins/join`](../tests/joins/join/main.go). Where a program cannot get in, a person has to try.

If all of that is true, set `verified: true` and the [`evidence`](#field-reference) you have, and say in the pull request which version you tested. If you could not test
everything, leave it out and say so. An honest unverified template is welcome.
