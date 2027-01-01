/**
 * Every word on the English page. Strings may contain `code`, [links](address)
 * and **bold**; "repo:" points into this repository, "compare:" to the page that compares.
 * Facts must match README.md and docs/. Resource numbers live in data/benchmark.json only.
 */
export const en = {
  lang: 'en',
  name: 'English',

  meta: {
    title: 'Gapura: game servers for your friends',
    description: (systems: string) =>
      `Install a game server from your browser, on the computer you already have, and see when it is up. Invite friends shows how to join. Minecraft on ${systems}, most other games on Linux. Free, open source, first alpha.`,
    social: ['Game servers', 'for your friends,', 'on the computer', 'you already have.'],
  },

  skip: 'Skip to the content',
  nav: { label: 'Main', compare: 'Compare', install: 'Install', source: 'Source code', other: 'Bahasa Indonesia' },

  hero: {
    title: 'Game servers for your friends, on the computer you already have.',
    lead: 'Install a game server from your browser, and see when it is up. “Invite friends” shows how to join from the same Wi-Fi or from elsewhere, and what may still need checking.',
    demo: 'Try the live demo',
    /** Only on a phone, which has one of the two. */
    send: { share: 'Send this page to your computer', link: 'Copy the link for your computer' },
    note: 'Free and open source. A first alpha.',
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
    phone: { text: 'Gapura runs on a computer. Open this page there:', share: 'Share', link: 'Copy link' },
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
        note: 'The widest choice of games, above all on x86-64, isolated from your files with the package `bubblewrap`. [Ubuntu needs a profile for it](repo:docs/install.md#normal-user-or-root)',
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
    running: 'Running', installing: 'Installing', sleeping: 'Sleeping', online: 'Online',
    setup: 'Set up Gapura', code: 'Setup code', filled: 'filled in', user: 'Username', create: 'Create admin account',
    choose: 'Choose a game', players: (n: number, max: number) => `${n} of ${max} players`, sendThis: 'Send this', copyMessage: 'Copy message',
    saved: 'Saved', unsaved: 'Not saved', update: 'Update to', nightly: 'Nightly backup', command: 'Type a command',
    now: 'just now', yesterday: 'yesterday', address: 'Address',
  },

  steps: {
    title: 'Three steps, and only the first one in a terminal',
    list: [
      ['Install', 'Paste one command, then open the panel in your browser.'],
      ['Choose a game', 'Name your server. Gapura downloads and starts it.'],
      ['Invite friends', 'Send the message that Gapura wrote for you.'],
    ],
    server: 'Friday server',
    reply: 'on my way',
    joined: 'joined the game',
  },

  tools: {
    title: 'The daily work, in one place',
    console: ['Console', 'Live. Go on, type `list`.'],
    files: ['Files', 'In your browser, or over SFTP.'],
    plugins: ['Plugins and mods', 'From Modrinth and Hangar.'],
    backups: ['Backups', 'On your machine or in S3 storage.'],
    page: ['A page for your players', 'Who is on, and how to join.'],
    schedules: ['Schedules', 'Done while you sleep.'],
    update: ['Update while people play', 'The panel restarts, the game goes on. Not with Docker.'],
    more: 'Also: members with permissions, databases, quotas, two-factor sign-in, webhooks, an API.',
    log: [
      'Bayu_ joined the game', '<Ujang> who moved the lighthouse?', '<Anouk> it was in the way', 'cendol joined the game',
      '<Bayu_> we need more copper', 'Ujang was blown up by Creeper', '<Ujang> that was me, sorry', '<Anouk> bridge is done',
      'Anouk has made the advancement [Eye Spy]', '<Bayu_> on my way', 'Ujang fell from a high place', '<Anouk> not that way',
    ],
    answers: {
      list: 'There are 4 of a max of 20 players online: Ujang, Anouk, cendol, Bayu_',
      time: 'Set the time to 1000',
      stop: 'Not this one, people are playing. In the demo you may.',
      unknown: 'Unknown or incomplete command. Try list, say hello or time set day',
    },
    hello: 'say hello',
    jobs: [['04:00', 'Backup'], ['06:00', 'Restart'], ['19:45', 'say Game night in 15 minutes']],
    restart: 'restart',
    lanes: ['Panel', 'Game'],
  },

  friends: {
    title: 'Three ways in for your friends',
    lead: '“Invite friends” writes the message, and says which way fits your connection.',
    label: 'Way in',
    ways: {
      home: ['Same Wi-Fi', 'They join with the address at home.'],
      port: ['Opened port', 'Gapura can ask your router to let players in.'],
      relay: ['Your own relay', 'You run it on a rented machine with a public address, which may cost money. Not for Bedrock.'],
    },
    permission: '**An invitation tells how to join, but gives no permission.** A new Minecraft server lets in everybody who has the address, unless “Only invited players” is on. [Friends cannot join?](repo:docs/friends-cannot-join.md)',
    outside: 'Internet', inside: 'Your home', friend: 'Friend', router: 'Your router', computer: 'Your computer', relay: 'Relay',
  },

  games: {
    title: (games: number) => `${games} games, and how far we tested each`,
    lead: 'Choose a game, name your server, and see the batik you will know it by.',
    pick: 'Game',
    name: 'Name of your server',
    initial: 'Friday server',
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
    more: 'Tested on Linux, without account checks: [the details](repo:docs/status.md#games). Something else? [Import its egg](repo:docs/templates.md#importing-pterodactyl-and-pelican-eggs) from Pterodactyl or Pelican, or [write one YAML file](repo:docs/templates.md).',
    motifs: {
      kawung: 'Sugar palm fruit cut open, four ovals meeting at a point.',
      parang: 'Slanting rows of S-curves, like blades or waves.',
      ceplok: 'A rosette in every square, tied to its neighbours at the corners.',
      truntum: 'Stars in the night sky. Legend says a queen drew them while she waited.',
      nitik: 'Small squares, drawn to look like woven cloth.',
      gringsing: 'Dragon scales, one of the oldest patterns.',
    },
  },

  light: {
    title: (memory: string) => `${memory} at rest. The rest is for your games.`,
    figure: (version: string) => `Memory of panel and node of v${version}, with nobody using them.`,
    method: 'No game running, Docker not counted. [Every number](compare:#measured)',
    sleep: 'Empty servers can sleep',
    sleepText: 'If sleeping is turned on, Minecraft: Java Edition stops when nobody plays. The first player wakes it, and may have to try again.',
    toggle: 'Sleep when nobody plays',
    total: 'Memory in use',
    playing: (n: number) => `${n} playing`,
    empty: 'nobody there',
    servers: ['Survival', 'Creative plots', 'Weekend world'],
    example: 'Made-up figures.',
  },

  honest: {
    title: 'Know this before you start',
    lead: 'Gapura is a first alpha, and **nobody has audited the code.** Use it for servers you can afford to lose, and keep your own backups.',
    instead: 'For paying customers, take [another panel](compare:).',
    head: ['Runs on', 'Games', 'Each game in a sandbox'],
    rows: [
      ['Linux', 'the widest choice on x86-64, less on ARM64', 'yes, except in Docker'],
      ['Windows', 'Minecraft: Java and Bedrock Edition', 'no'],
      ['macOS', 'Minecraft: Java Edition only', 'no'],
    ],
    compare: 'Compare with six others',
    status: 'What was tried so far',
  },

  closing: { title: 'Open your gate', guide: 'Installation guide' },

  comparePage: {
    title: 'Gapura compared with other panels',
    description: 'Gapura beside MCSManager, Crafty Controller, PufferPanel, Pterodactyl, Pelican and Calagopus: when to take which, what each needs, and what four of them cost your machine at rest.',
    lead: 'All six have been out longer than Gapura, which is a first alpha. Doing without Docker is nothing special either: MCSManager, Crafty Controller and PufferPanel can do it too.',
    contents: 'On this page',
    links: [['compare', 'One by one'], ['measured', 'Measured'], ['parts', 'What has to run'], ['home-node', 'Machines at home'], ['moving', 'Moving in']],
  },

  compare: {
    title: 'What else there is, and when to take it instead',
    pick: 'Compare Gapura with',
    groups: { few: 'For a few friends', many: 'For many servers' },
    caption: (name: string) => `Gapura and ${name} compared`,
    aspect: 'Aspect',
    theirs: (name: string) => `Take ${name} if`,
    ours: 'Take Gapura if',
    aspects: ['Maturity', 'Games run on', 'What it needs', 'Docker for the games', 'Without root', 'Isolation of games', 'More than one machine', 'Ready-made games', 'Minecraft plugins and mods', 'Sign-in', 'Languages', 'Licence'],
    gapura: ['first alpha', 'Linux, with the widest choice on x86-64; Windows: Minecraft, Java and Bedrock; macOS: Java only', 'systemd; bubblewrap without root', 'not used', 'yes', 'systemd sandbox or bubblewrap; the network is shared with the machine; in the Docker image games are not isolated from each other', 'yes; the node calls the panel', '{games} games: test players were in {joined}, {answered} more only answered; {voice} voice servers; imports eggs, with limits', 'built in, from Modrinth and Hangar', 'password, two-factor', 'English, Indonesian', 'MIT'],
    others: {
      mcsmanager: {
        theirs: ['your computer runs Windows, where we are new and they are not', 'you want something that has been in use for years', 'you need mods from CurseForge or plugins from SpigotMC', 'you want to run any program or Docker image beside your games'],
        ours: ['you want games locked in without setting up Docker', 'you do not want to install or run a panel as root', 'you need SFTP or backups, which we did not find in MCSManager'],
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
        ],
      },
      crafty: {
        theirs: ['your computer runs Windows or macOS, where we are new and they are not', 'you only want Minecraft, or Hytale', 'you want something that has been in use for years', 'you use Unraid or CasaOS, where it is in the app store', 'you want to sign in with a passkey'],
        ours: ['you want to play other games than Minecraft and Hytale', 'you want each game locked in', 'your games should run on more than one machine', 'you want to install plugins from the panel, which we did not find in Crafty'],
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
        ],
      },
      pufferpanel: {
        theirs: ['you want something that has been in use for years', 'you want to choose for each server whether it runs in Docker', 'your game is among its Steam templates', 'you want to sign in with a passkey'],
        ours: ['you want to install single plugins from Modrinth or Hangar in the panel', 'your spare machine stands behind a home router: here it calls the panel, there the panel has to reach it', 'you want backups in S3 storage', 'you do not want to install a panel as root'],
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
        ],
      },
      pterodactyl: {
        theirs: ['you host for paying customers', 'you want games in containers with a network of their own', 'you need extensions, from an [SDK](https://docs.pterodactyl.io/v2/extensions/building) and a [marketplace](https://pterodactyl.io/marketplace)', 'you want help from a large community'],
        ours: ['you do not want to look after Docker, a database and Redis for a few servers', 'you do not want to run a daemon as root', 'your spare machine stands behind a home router'],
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
        ],
      },
      pelican: {
        theirs: ['you host for paying customers', 'you want games in containers with a network of their own', 'you need [plugins for the panel](https://pelican.dev/docs/panel/advanced/plugins), passkeys or OAuth', 'you want help from a large community'],
        ours: ['you do not want to look after Docker for a few servers', 'you do not want to run a daemon as root', 'your spare machine stands behind a home router'],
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
        ],
      },
      calagopus: {
        theirs: ['you host for many users at once, which it is built for', 'you want games in containers with a network of their own', 'you need [extensions](https://calagopus.com/docs/panel/extensions/), passkeys or OAuth', 'you want [backups with Restic, Kopia and more](https://calagopus.com/docs/wings/advanced/backup-configurations)'],
        ours: ['you do not want to look after Docker, PostgreSQL and Valkey for a few servers', 'you do not want to run a daemon as root', 'your spare machine stands behind a home router'],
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
    behind: (items: string) => `Gapura does not win every row: ${items}.`,
    behindItem: (metric: string, name: string) => `${metric}, ${name}`,
    ahead: 'Gapura has the lowest value in every row here.',
    limitsTitle: 'What this does not say',
    limits: (pelican: string) => [
      'Nothing about speed or heavy load, which is what Calagopus [is built for](https://calagopus.com/docs/about/benchmarks), or what a panel adds per running game: we did not measure that. The game itself needs the same memory under all four.',
      'Docker is extra only if you do not run it already.',
      'On a machine that is only a node, little is gained: the Wings of Pterodactyl or Pelican alone is about as light as Gapura.',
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
    title: (least: number, most: number) => `One program to run. Panels made for many servers need ${least === most ? least : `${least} to ${most}`} parts.`,
    lead: 'What has to run on one machine for the panel and its games. For the other three, this is a setup with Docker from their documentation. PufferPanel, like Gapura, is a single program; [more about it above](#compare).',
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
    title: 'One computer is enough. More can join.',
    text: 'Usually the panel and the games run on the same computer. They can also run apart: the panel on a small rented server, for example, and the games on the spare computer at home.',
    commands: [
      ['`gapura serve`', 'the panel, and games on the same machine'],
      ['`gapura serve --no-local-node`', 'only the panel'],
      ['`gapura node`', 'only games, for a panel elsewhere. Such a machine is called a node'],
    ],
    reach: 'The node calls the panel. For that, your home needs no domain and no open port, also behind carrier-grade NAT.',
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

  moving: {
    title: 'Bring users, servers and files from Pterodactyl or Pelican',
    text: 'Gapura reads your running panel and proposes a plan before it copies anything. The old panel is only read, apart from a temporary archive for each server, so you can try it with one.',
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
