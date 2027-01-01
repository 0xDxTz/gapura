/**
 * Every word on the English page. Strings may contain `code`, [links](address)
 * and **bold**; "repo:" points into this repository, "compare:" to the page that compares.
 * Facts must match README.md and docs/. Resource numbers live in data/benchmark.json only.
 */
export const en = {
  lang: 'en',
  name: 'English',

  meta: {
    title: 'Gapura: the game server panel, rebuilt',
    description: 'A complete game server panel in one program, without Docker, PHP or a database server: console, files, backups, schedules, team permissions and nodes. For Linux, and for Minecraft on Windows and macOS too. Imports from Pterodactyl and Pelican. Free, open source, alpha.',
    /** Two lines for the picture that chats show, and a small one below. */
    social: ['The game server', 'panel, rebuilt.', 'One program. No Docker, no PHP.'],
  },

  skip: 'Skip to the content',
  nav: { label: 'Main', compare: 'Compare', install: 'Install', source: 'Source code', other: 'Bahasa Indonesia' },

  hero: {
    title: 'The game server panel, rebuilt.',
    lead: 'One program instead of Docker, PHP and a database server. Run Minecraft, Valheim, Terraria and more on your VPS, home server or PC, with console, files, backups, schedules and team permissions in one place.',
    demo: 'Try the live demo',
    /** Only on a phone, which has one of the two. */
    send: { share: 'Send this page to your computer', link: 'Copy the link for your computer' },
    note: 'Free and open source. Alpha.',
    noteSoon: 'Preview: the commands work once the repository is public.',
  },

  demo: {
    title: 'The real interface, with made-up servers',
    use: 'Use it here',
    full: 'Open the demo',
    frame: 'Gapura demo with made-up data',
    straight: 'Go straight to',
    places: [
      { path: '/servers/survival', label: 'Console' },
      { path: '/servers/survival/files', label: 'Files' },
      { path: '/servers/survival/addons', label: 'Plugins' },
      { path: '/servers/new', label: 'New server' },
      { path: '/servers/survival?invite', label: 'Invite friends' },
    ],
  },

  install: {
    label: 'Your system',
    copy: 'Copy the command',
    copied: 'Copied',
    /** Only on a phone. The address of the page follows. */
    phone: { text: 'Gapura runs on a server or PC. Open this page there:', share: 'Share', link: 'Copy link' },
    /** `steps` stand only in the last box of the page, `note` in the first. */
    ways: {
      windows: {
        note: 'Paste it into PowerShell. Runs Minecraft, Java and Bedrock Edition, not isolated from your files. [What is different](repo:docs/install.md#windows)',
        steps: [
          'Open PowerShell from the start menu, not as administrator.',
          'Paste the command and press Enter.',
          'Your browser opens with the setup code filled in. Create your account.',
        ],
        after: 'When the first game starts, let Windows allow it through the firewall. [More about Windows](repo:docs/install.md#windows)',
      },
      mac: {
        note: 'Paste it into the Terminal. Runs Minecraft: Java Edition, not isolated from your files. [What is different](repo:docs/install.md#macos)',
        steps: [
          'Open the Terminal: press ⌘ and Space, then type its name.',
          'Paste the command and press Enter. It needs no `sudo`.',
          'Your browser opens with the setup code filled in. Create your account.',
        ],
        after: 'A Mac that sleeps takes its games along. [More about macOS](repo:docs/install.md#macos)',
      },
      linux: {
        note: 'All templates on x86-64, each game in its own sandbox with the package `bubblewrap`. [Ubuntu needs a profile for it](repo:docs/install.md#normal-user-or-root)',
        steps: [
          'Install the package `bubblewrap`, and on Ubuntu [its profile](repo:docs/install.md#normal-user-or-root).',
          'Paste the command. With `sudo sh` at the end it serves the whole system.',
          'Open the address it prints, and enter the setup code.',
        ],
        after: 'Needs systemd. On ARM64 it depends on the game whether it runs. [More about Linux](repo:docs/install.md#one-machine)',
      },
      docker: {
        note: 'For a NAS. Games are not isolated from each other, and an update stops them. [What to know first](repo:docs/install.md#docker-nas-unraid-casaos-and-mac)',
        steps: [
          'Put the address of your machine into the second line.',
          'Run both lines, then `docker compose logs` for the setup code.',
          'Open port 8420 of that address, and enter the code.',
        ],
        after: 'Take the installer where you can: it isolates games better. [More about Docker](repo:docs/install.md#docker-nas-unraid-casaos-and-mac)',
      },
    },
  },

  motion: { pause: 'Pause the animations', play: 'Continue the animations' },

  /** Words of the panel itself, for the pieces of it that the page shows. The same as in web/src/lib/i18n. */

  ui: {
    running: 'Running', sleeping: 'Sleeping', online: 'Online', players: (n: number, max: number) => `${n} of ${max} players`, sendThis: 'Send this',
    saved: 'Saved', unsaved: 'Not saved', update: 'Update to', nightly: 'Nightly backup', command: 'Type a command',
    now: 'just now', yesterday: 'yesterday',
  },

  why: {
    title: 'A new foundation',
    lead: 'A complete panel that asks much less of the machines it runs on.',
    memory: {
      title: (own: string, other: string) => [`${own}.`, `Pterodactyl takes ${other}.`],
      text: 'Panel, web interface, database and node are one program. There is no PHP, no Redis and no database server to maintain.',
      figure: (version: string) => `Memory of panel and node at rest, with no game running, measured with Gapura ${version}.`,
      method: 'Docker, which the other three need as well, is not counted. [How it was measured](compare:#measured)',
    },
    sandbox: {
      title: 'Every game in its own sandbox. No Docker, no root.',
      text: 'Gapura runs as a normal user and locks each game in with `bubblewrap`. Installed as root, it uses systemd and a user id for each server.',
      note: 'On Linux, with the installer and the package `bubblewrap`. The optional Docker image does not separate games.',
      own: 'its own files',
      base: 'runs as a normal user',
    },
    nodes: {
      title: 'Nodes behind any router, with no open port for management',
      text: 'Each node calls the panel. A VPS, a home server and a PC join the same way, without a domain or a certificate of their own.',
      note: 'Players connect to the game itself, through an open port or a [relay](repo:docs/relay.md) you run.',
      alt: 'Three nodes connect to the panel: a VPS, and a home server and a PC behind a router.',
      panel: 'Panel', list: ['VPS', 'Home server', 'PC'], router: 'router',
    },
    systems: {
      title: 'Linux, Windows and macOS',
      text: 'One panel for all three. Wings, the node of Pterodactyl, needs Linux.',
      head: ['Runs on', 'Games', 'Sandbox for each game'],
      rows: [
        ['Linux', 'all templates on x86-64, fewer on ARM64', 'yes, except in Docker'],
        ['Windows', 'Minecraft: Java and Bedrock Edition', 'not yet'],
        ['macOS', 'Minecraft: Java Edition', 'not yet'],
      ],
    },
  },

  built: {
    title: 'Built in, with nothing to add',
    lead: 'What is often left to extensions, separate tools or yourself.',
    plugins: ['Plugins and mods', 'Find, install and update them from Modrinth and Hangar.'],
    sleep: ['Servers that sleep', 'If sleeping is turned on, a Minecraft: Java Edition server stops when nobody plays. The first player wakes it, and may have to try again.'],
    invite: ['Invitations', 'The message with address and steps, and what still blocks the way.'],
    page: ['Public status pages', 'Who is on and how to join, for each server.'],
    permission: 'A new Minecraft server lets in everybody who has the address, until “Only invited players” is on. [When someone cannot join](repo:docs/friends-cannot-join.md)',
    server: 'Survival',
    toggle: 'Sleep when nobody plays',
    total: 'Memory in use',
    playing: (n: number) => `${n} playing`,
    empty: 'nobody there',
    servers: ['Survival', 'Creative', 'Events'],
    example: 'Example figures.',
  },

  move: {
    title: 'Coming from Pterodactyl or Pelican?',
    text: 'Bring your users, servers, eggs and files. Gapura reads the running panel, shows you a plan, and copies the servers you choose.',
    from: 'Pterodactyl or Pelican',
    items: ['Users', 'Servers', 'Most eggs', 'Files'],
    note: 'Passwords, members, schedules and the contents of databases are set up again. Tried on small installations so far.',
    link: 'How the import works',
  },

  tools: {
    title: 'Run every server from one place',
    console: ['Console', 'Live and searchable. Try `list`.'],
    files: ['Files', 'Edit in the browser, or use SFTP.'],
    team: ['Members and permissions', 'Each person gets exactly what they need.'],
    rights: ['Console', 'Files', 'Backups', 'Settings'],
    backups: ['Backups', 'On the node or in S3 storage.'],
    schedules: ['Schedules', 'Backups, restarts and commands on time.'],
    update: ['Updates', 'The panel restarts, games keep running. Not with Docker.'],
    more: 'Also: several nodes, transfers between them, databases, quotas, activity log, two-factor sign-in, webhooks and an API.',
    log: [
      'Bayu_ joined the game', '<Ujang> who moved the lighthouse?', '<Anouk> it was in the way', 'cendol joined the game',
      '<Bayu_> we need more copper', 'Ujang was blown up by Creeper', '<Ujang> that was me, sorry', '<Anouk> bridge is done',
      'Anouk has made the advancement [Eye Spy]', '<Bayu_> on my way', 'Ujang fell from a high place', '<Anouk> not that way',
    ],
    answers: {
      list: 'There are 4 of a max of 20 players online: Ujang, Anouk, cendol, Bayu_',
      time: 'Set the time to 1000',
      stop: 'Players are online here. Stopping a server works in the demo.',
      unknown: 'Unknown or incomplete command. Try list, say hello or time set day',
    },
    hello: 'say hello',
    jobs: [['04:00', 'Backup'], ['06:00', 'Restart'], ['19:45', 'say Event in 15 minutes']],
    restart: 'restart',
    lanes: ['Panel', 'Game'],
  },

  games: {
    title: (templates: number) => `${templates} templates, each with its test result`,
    lead: 'Most Pterodactyl and Pelican eggs can be imported, and a template is one YAML file. Every server gets a batik of its own: type a name.',
    pick: 'Game',
    name: 'Name of your server',
    initial: 'Survival',
    /** How far a template was tested: the field `evidence`, explained in docs/status.md. */
    evidence: {
      played: '**Played** by people outside the project',
      joined: '**Two automated players joined**',
      answers: '**The server answers**; nobody has joined yet',
      starts: '**Starts**, nothing more',
      none: '**Not tried** yet',
    },
    voice: 'voice',
    other: 'Anything else',
    more: 'Tested on Linux, without account checks: [the details](repo:docs/status.md#games). More: [importing eggs](repo:docs/templates.md#importing-pterodactyl-and-pelican-eggs), [writing a template](repo:docs/templates.md).',
    motifs: {
      kawung: 'Sugar palm fruit cut open, four ovals meeting at a point.',
      parang: 'Slanting rows of S-curves, like blades or waves.',
      ceplok: 'A rosette in every square, tied to its neighbours at the corners.',
      truntum: 'Stars in the night sky. Legend says a queen drew them while she waited.',
      nitik: 'Small squares, drawn to look like woven cloth.',
      gringsing: 'Dragon scales, one of the oldest patterns.',
    },
  },

  state: {
    title: 'Project status',
    text: 'Gapura is in **alpha**. The code has not been audited from outside yet, so keep backups of what matters.',
    links: [['repo:docs/status.md', 'What has been tested'], ['compare:#missing', 'What is not in Gapura yet'], ['repo:docs/roadmap.md', 'Roadmap']],
  },

  closing: { title: 'Installed with one command', guide: 'Installation guide' },

  comparePage: {
    title: 'Gapura compared with Pterodactyl, Pelican and other panels',
    description: 'Gapura, Pterodactyl, Pelican, Calagopus, PufferPanel, MCSManager and Crafty Controller in one table: requirements, isolation, nodes, systems and games, with sources and measured memory.',
    lead: 'Seven game server panels in one table, with links to the sources. Below it: how to move over, measured memory, and what has to run.',
    contents: 'On this page',
    links: [['compare', 'Comparison'], ['moving', 'Coming from Pterodactyl or Pelican'], ['measured', 'Measured'], ['parts', 'What has to run'], ['home-node', 'Nodes'], ['missing', 'Not in Gapura yet']],
  },

  compare: {
    title: 'Gapura and other panels, fact by fact',
    caption: 'Seven game server panels compared',
    scroll: 'The table scrolls sideways.',
    aspect: 'Aspect',
    aspects: ['Maturity', 'Games run on', 'What it needs', 'Docker for the games', 'Without root', 'Isolation of games', 'More than one machine', 'Ready-made games', 'Minecraft plugins and mods', 'Sign-in', 'Languages', 'Licence', 'Backups', 'Extensions'],
    gapura: ['alpha, since December 2026', 'Linux, with the widest choice on x86-64; Windows: Minecraft, Java and Bedrock; macOS: Java only', 'systemd; bubblewrap without root', 'not used', 'yes', 'a sandbox for each game on Linux, with systemd or bubblewrap; the network is shared with the machine; none between games in the Docker image, none on Windows and macOS', 'yes; the node calls the panel, without an open port', '{templates} templates for {games} games and {voice} voice servers; test players were in {joined} of the games, {answered} more answered; imports eggs, with limits', 'built in, from Modrinth and Hangar', 'password, two-factor', 'English, Indonesian', 'MIT', 'on the node or in S3, with MinIO tested', 'none'],
    others: {
      mcsmanager: {
        cells: [
          '[releases since 2017](https://github.com/MCSManager/MCSManager/releases), 10.22 stable',
          '[Windows and Linux; steps for macOS](https://github.com/MCSManager/MCSManager/blob/v10.22.3/README.md#installation)',
          '[Node.js, no database](https://github.com/MCSManager/MCSManager/blob/v10.22.3/README.md#runtime-environment); the download for Windows is ready to run',
          '[optional, on Linux](https://docs.mcsmanager.com/advanced/docker.html)',
          '[installed as root](https://docs.mcsmanager.com/); runs as root or as [a user of its own](https://github.com/MCSManager/Script/blob/master/setup.sh)',
          '[Docker container](https://docs.mcsmanager.com/advanced/docker.html); without Docker none, but a game can run as [another user](https://github.com/MCSManager/MCSManager/blob/v10.22.3/daemon/src/tools/system_user.ts)',
          '[yes](https://docs.mcsmanager.com/advanced/distributed.html); [panel and browsers connect to it](https://docs.mcsmanager.com/ops/mcsm_network.html), or only the panel',
          '[about 100 packages](https://script.mcsmanager.com/market.json), most of them Minecraft; also any program',
          '[built in](https://github.com/MCSManager/MCSManager/blob/v10.22.3/panel/src/app/service/mod_manager_service.ts), from Modrinth, CurseForge and SpigotMC',
          'password, [two-factor](https://github.com/MCSManager/MCSManager/blob/v10.22.3/panel/src/app/service/passport_service.ts), [single sign-on](https://docs.mcsmanager.com/ops/sso.html)',
          '[12](https://github.com/MCSManager/MCSManager/tree/v10.22.3/languages)',
          '[Apache-2.0](https://github.com/MCSManager/MCSManager/blob/v10.22.3/LICENSE)',
          'not found',
          'not checked',
        ],
      },
      crafty: {
        cells: [
          '[version 4 since 2022](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/CHANGELOG.md), 4.11 stable',
          '[Windows, macOS, Linux](https://docs.craftycontrol.com/pages/getting-started/compatibility/)',
          '[Python](https://docs.craftycontrol.com/pages/getting-started/installation/linux/); the [download for Windows](https://docs.craftycontrol.com/pages/getting-started/installation/windows/) is ready to run',
          '[not used](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/app/classes/shared/server.py)',
          '[yes, it refuses to run as root](https://docs.craftycontrol.com/pages/user-guide/faq/)',
          'none found; a game is [a process of the same user](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/app/classes/shared/server.py)',
          'not found',
          '[Minecraft: Java and Bedrock](https://docs.craftycontrol.com/pages/user-guide/server-creation/minecraft/), [Hytale; Steam games as an experiment](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/CHANGELOG.md)',
          'not found',
          'password, [two-factor](https://docs.craftycontrol.com/pages/user-guide/user-authentication/totp-configuration/), [passkeys](https://docs.craftycontrol.com/pages/user-guide/user-authentication/passkey-configuration/)',
          '[more than 20](https://gitlab.com/crafty-controller/crafty-4/-/tree/v4.11.2/app/translations), some only in part',
          '[GPL-3.0](https://gitlab.com/crafty-controller/crafty-4/-/blob/v4.11.2/LICENSE)',
          '[in a directory you choose, by schedule](https://docs.craftycontrol.com/pages/user-guide/backup-manager/)',
          'not checked',
        ],
      },
      pufferpanel: {
        cells: [
          '[public since 2013](https://github.com/PufferPanel/PufferPanel), [3.0 stable since January 2026](https://github.com/PufferPanel/PufferPanel/releases/tag/v3.0.0)',
          '[Linux](https://docs.pufferpanel.com/en/latest/installing.html); [no longer Windows](https://docs.pufferpanel.com/en/latest/release-notes/3.0.0.html)',
          '[nothing else, it is one program](https://docs.pufferpanel.com/en/latest/about/about.html), with SQLite built in',
          '[optional, and strongly recommended](https://docs.pufferpanel.com/en/latest/installing.html#securing-servers)',
          '[yes, as a user of its own](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/systemd/servicefiles/pufferpanel.service); installed as root',
          'Docker container; without Docker [`unshare`, which it calls not perfect](https://docs.pufferpanel.com/en/latest/release-notes/3.0.0.html)',
          '[yes](https://docs.pufferpanel.com/en/latest/guides/create-node.html); [the panel connects to it](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/services/node.go)',
          '[about 35 templates](https://github.com/PufferPanel/templates)',
          '[modpacks from CurseForge](https://github.com/PufferPanel/templates/tree/v3/minecraft-curseforge); single plugins not found',
          'password, [two-factor](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/web/auth/login.go), [passkeys](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/models/webauthncredential.go)',
          '[more than 30](https://github.com/PufferPanel/PufferPanel/tree/v3.0.9/client/frontend/src/lang), some only in part',
          '[Apache-2.0](https://github.com/PufferPanel/PufferPanel/blob/v3.0.9/LICENSE)',
          '[in a directory you choose](https://docs.pufferpanel.com/en/latest/release-notes/3.0.0.html)',
          'not checked',
        ],
      },
      pterodactyl: {
        cells: [
          '[public since 2015](https://github.com/pterodactyl/panel), 2.0 stable',
          '[Linux](https://docs.pterodactyl.io/v2/wings/installing)',
          '[PHP, MariaDB or MySQL, Redis, a web server, a queue worker and cron](https://docs.pterodactyl.io/v2/panel/requirements)',
          '[required](https://docs.pterodactyl.io/v2/wings/installing)',
          '[the documented setup is a root service](https://docs.pterodactyl.io/v2/wings/installing)',
          'Docker container with a network of its own',
          '[yes; panel and browsers connect to it](https://docs.pterodactyl.io/v2/project/how-it-works)',
          '[hundreds of eggs](https://eggs.pterodactyl.io/)',
          'not built in; add-ons from others exist',
          'password, two-factor',
          'English',
          'MIT',
          'also off the node, in [S3](https://docs.pterodactyl.io/v2/panel/additional-configuration)',
          '[SDK](https://docs.pterodactyl.io/v2/extensions/building) and a [marketplace](https://pterodactyl.io/marketplace)',
        ],
      },
      pelican: {
        cells: [
          '[1.0 stable](https://github.com/pelican/panel/releases/tag/v1.0.0), based on Pterodactyl',
          '[Linux](https://pelican.dev/docs/wings/install)',
          '[Docker](https://pelican.dev/docs/panel/install), or [PHP, a web server, a queue worker and cron](https://pelican.dev/docs/panel/standalone/getting-started)',
          '[required](https://pelican.dev/docs/wings/install), or [Podman](https://pelican.dev/docs/wings/optional-config)',
          '[the documented setup is a root service](https://pelican.dev/docs/wings/install)',
          'Docker container with a network of its own',
          '[yes; panel and browsers connect to it](https://pelican.dev/docs/panel/first-server)',
          '[hundreds of eggs](https://pelican.dev/eggs/)',
          '[with a plugin](https://github.com/pelican/plugins), from Modrinth',
          'also passkeys and OAuth',
          '[more than 30](https://github.com/pelican/panel/releases/tag/v1.0.0)',
          'AGPL-3.0 (panel), MIT (Wings)',
          'also off the node, in [S3](https://github.com/pelican/panel/releases/tag/v1.0.0)',
          '[plugins](https://pelican.dev/docs/panel/advanced/plugins)',
        ],
      },
      calagopus: {
        cells: [
          '[1.2 stable, 1.0 in March 2026](https://github.com/calagopus/panel/releases), written from scratch in Rust',
          '[Linux](https://calagopus.com/docs/wings/overview)',
          '[PostgreSQL and Valkey or Redis](https://calagopus.com/docs/about/architecture), in Docker or [from packages](https://calagopus.com/docs/panel/installation/pkgmanager)',
          '[required](https://calagopus.com/docs/wings/overview), or [Podman](https://calagopus.com/docs/wings/advanced/running-wings-with-podman)',
          '[usually root](https://calagopus.com/docs/about/security), possible with [rootless Podman](https://calagopus.com/docs/wings/advanced/running-wings-with-podman)',
          'Docker container with a network of its own',
          '[yes; panel and browsers connect to it](https://calagopus.com/docs/wings/next-steps/configure-node), or only the panel',
          '[reads the eggs of Pterodactyl and Pelican](https://calagopus.com/compare/calagopus-vs-pelican)',
          'not built in',
          'also [passkeys](https://calagopus.com/docs/panel/features/dashboard/security-keys) and [OAuth or OpenID Connect](https://calagopus.com/docs/panel/features/admin/oauth-providers)',
          '[20](https://calagopus.com/docs/about/features), some only in part',
          'MIT; Wings also contains the [UnRAR library](https://calagopus.com/docs/about/licenses), which is not free software',
          'also off the node, in [S3, Restic, Kopia and Proxmox Backup Server](https://calagopus.com/docs/wings/advanced/backup-configurations)',
          '[yes](https://calagopus.com/docs/panel/extensions/), with the larger “heavy” Docker image',
        ],
      },
    },
    source: 'MCSManager 10.22.3, Crafty Controller 4.11.2 and PufferPanel 3.0.9 were checked on 31 December 2026, in their documentation and source code; we did not install them. Pterodactyl 2.0.0, Pelican 1.0.1 and Calagopus 1.2.11 were checked on 29 December 2026. “Not found” means that we looked in both. [The full comparison](repo:docs/comparison.md) has more rows and every source. Tell us if something is wrong.',
  },

  measured: {
    title: (gapura: string) => `${gapura} at rest.`,
    others: (list: string) => `${list}.`,
    other: (name: string, value: string, first: boolean) => (first ? `${name} takes ${value}` : `${name}\u00a0${value}`),
    lead: 'Memory of panel and node on one machine, with nobody using them and no game running. Each was installed as its own documentation describes, on a fresh machine of the same kind. MCSManager, Crafty Controller and PufferPanel were not measured.',
    own: 'Panel, node, database and web server',
    docker: 'Docker, unless you run it anyway',
    dockerShort: 'Docker',
    total: (value: string) => `${value} with Docker`,
    limitsTitle: 'How to read the numbers',
    limits: (pelican: string) => [
      'These are values at rest. Speed, heavy load and what each running game adds were not measured. The game itself needs the same memory under all four.',
      'Docker is extra only if you do not run it already.',
      'On a machine that is only a node, the Wings of Pterodactyl or Pelican alone is about as light as Gapura. The difference is made by the panel.',
      `Without containers for the panel, the other three take much less disk, and Pelican ${pelican} of memory. For Pterodactyl and Calagopus memory hardly changes. Tried once each.`,
    ],
    missing: 'not measured',
    unused: 'not used',
    none: 'none',
    method: (date: string, runner: string, runs: number) => `Median of ${runs} runs on ${runner}, ${date}. Lower is better, and every scale starts at zero.`,
    runner: (host: string, cpus: string, memory: string) => `${host} with ${cpus} virtual processors and ${memory}\u00a0GB of memory`,
    more: '[How it was measured](repo:docs/benchmarks.md), with the script to repeat it.',
    small: 'The rest, at rest too',
    table: 'All numbers, with the lowest and highest run',
    metric: 'Measured',
    range: (min: string, max: string) => `${min} to ${max}`,
    setups: 'What was installed',
    setup: {} as Record<string, string>,
    sample: 'These numbers are placeholders. They have not been measured, and a public build refuses them.',
    unit: { seconds: 's', percent: '%' },
  },

  parts: {
    title: (least: number, most: number) => `One program to run, instead of ${least === most ? least : `${least} to ${most}`} parts`,
    lead: 'What has to run on one machine for the panel and its games. For the other three, this is a setup with Docker from their documentation.',
    count: (n: number) => (n === 1 ? 'One part' : `${n} parts`),
    stacks: [
      {
        name: 'Gapura',
        parts: [{ name: 'gapura', what: 'panel, web interface, database and node' }],
        note: 'It uses systemd, which most Linux systems already run. Without root it also needs the small package `bubblewrap`.',
      },
      {
        name: 'Pelican',
        parts: [
          { name: 'Panel', what: 'a container, with SQLite' },
          { name: 'Wings', what: 'the node' },
          { name: 'Docker', what: 'for the panel and every game' },
        ],
        note: 'Its [one-command installer](https://pelican.dev/docs/panel/install) sets all of this up when you add `--wings`. It also runs Traefik, which takes care of HTTPS once you give it a domain.',
      },
      {
        name: 'Pterodactyl',
        parts: [
          { name: 'Panel', what: 'a container' },
          { name: 'Redis', what: 'cache, sessions, queue' },
          { name: 'MariaDB', what: 'or MySQL, the database' },
          { name: 'Wings', what: 'the node' },
          { name: 'Docker', what: 'for the panel and every game' },
        ],
        note: 'Without a container for the panel, [PHP, a web server, a queue worker and cron](https://docs.pterodactyl.io/v2/panel/requirements) take its place.',
      },
      {
        name: 'Calagopus',
        parts: [
          { name: 'Panel', what: 'a container' },
          { name: 'Valkey', what: 'cache, sign-in, limits' },
          { name: 'PostgreSQL', what: 'the database' },
          { name: 'Wings', what: 'the node' },
          { name: 'Docker', what: 'for the panel and every game' },
        ],
        note: 'In the [all-in-one setup](https://calagopus.com/docs/panel/installation/docker) it recommends for one machine, panel and Wings share a container. Panel and database can also be [installed from packages](https://calagopus.com/docs/panel/installation/pkgmanager); the games still need Docker.',
      },
    ],
    source: 'Read in the documentation of Pterodactyl 2.0.0, Pelican 1.0.1 and Calagopus 1.2.11 on 29 December 2026.',
  },

  home: {
    title: 'One machine is enough. Any number can join.',
    text: 'Panel and games can share one machine or run apart: the panel on a VPS, for example, and the games on servers at home or in a data centre.',
    commands: [
      ['`gapura serve`', 'the panel, and games on the same machine'],
      ['`gapura serve --no-local-node`', 'only the panel'],
      ['`gapura node`', 'only games, for a panel elsewhere. Such a machine is called a node'],
    ],
    reach: 'The node calls the panel. It needs no domain and no open port for that, also behind carrier-grade NAT.',
    limit: 'Players still have to reach the game itself. Under “Invite friends” you can have your router open its port, or publish it through a [relay](repo:docs/relay.md) you run.',
    figure: 'Who opens the connection',
    ours: 'Gapura',
    theirs: 'Pterodactyl and Pelican',
    browser: 'Your browser',
    panel: 'Panel',
    node: 'Node',
    oursNote: 'Only the panel needs an address.',
    theirsNote: 'The node needs an address and an open port, with a domain and a certificate if the panel uses HTTPS.',
    relay: 'Calagopus connects like this too. Its panel can also [pass on what the browser sends](https://calagopus.com/docs/wings/next-steps/configure-node); then only the panel has to reach the node, except for SFTP.',
    oursAlt: 'The browser connects to the panel. The node connects to the panel as well, from behind the router.',
    theirsAlt: 'The browser connects to the panel and to the node. The panel and the node connect to each other.',
    router: 'home router',
  },

  missing: {
    title: 'Not in Gapura yet',
    list: [
      'Extensions and themes for the panel',
      'Sign-in with passkeys, OAuth or single sign-on',
      'Mods from CurseForge and plugins from SpigotMC',
      'More languages than English and Indonesian',
      'Sandboxes for games on Windows and macOS',
      'A network of its own for each game',
      'An audit of the code from outside',
    ],
    more: '[Roadmap](repo:docs/roadmap.md) and [what has been tested](repo:docs/status.md)',
  },

  moving: {
    title: 'Coming from Pterodactyl or Pelican',
    text: 'Bring users, servers, eggs and files. Gapura reads your running panel and shows a plan before it copies anything. The old panel is only read, apart from a temporary archive for each server, so you can try it with one.',
    comes: 'Comes along',
    comesList: ['Users', 'Servers and their files', 'Eggs, mostly; what could not be converted is listed'],
    stays: 'Stays behind',
    staysList: ['Passwords, two-factor codes, SSH and API keys', 'Admin rights', 'Members and schedules', 'Old backups', 'Contents of databases'],
    limit: 'Tried with real panels, but with a stand-in for Wings and with small installations. [The steps](repo:docs/install.md#coming-from-pterodactyl-or-pelican)',
  },

  footer: {
    label: 'Footer',
    meaning: 'A gapura is the gate at the entrance of a Javanese or Balinese compound.',
    licence: '[MIT licence](repo:LICENSE)',
    docs: 'Documentation',
    contributing: 'Contributing',
    changelog: 'Changelog',
    security: 'Report a security problem',
    trademark: 'Pterodactyl is a registered trademark of its owner. Gapura is not affiliated with MCSManager, Crafty Controller, PufferPanel, Pterodactyl, Pelican, Calagopus or the makers of any game.',
    theme: 'Theme',
    themes: { system: 'System', light: 'Light', dark: 'Dark' },
    language: 'Language',
  },

  notFound: { title: 'There is nothing at this address', text: 'The link may be old, or mistyped.', home: 'Go to the start page' },
}
