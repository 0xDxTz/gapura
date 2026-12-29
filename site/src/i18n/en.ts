/**
 * Every word on the English page. Strings may contain `code`, [links](address)
 * and **bold**; addresses that start with "repo:" point into this repository.
 * Facts must match README.md and docs/. Resource numbers live in data/benchmark.json only.
 */
export const en = {
  lang: 'en',
  name: 'English',
  meta: {
    title: 'Gapura: a game server panel in one file',
    description:
      'Run Minecraft, Terraria, Factorio and other game servers on your own Linux machines. One program, without Docker, PHP or a database server. Open source, first alpha.',
    social: ['A game server panel', 'in one file.'],
  },
  skip: 'Skip to the content',
  nav: { label: 'Main', compare: 'Compare', install: 'Install', source: 'Source code', other: 'Bahasa Indonesia' },

  hero: {
    title: ['A game server panel', 'in one file.'],
    lead: 'Run Minecraft, Terraria, Factorio and other servers on your own Linux machines. No Docker, no PHP, no database server, and root only if you want it.',
    demo: 'Try the live demo',
    install: 'Install',
    note: 'Open source under the MIT licence. This is a first alpha.',
  },

  demo: {
    title: 'The real interface, with a made-up panel',
    text: 'Start a server, type into the console, edit a file. The servers and players are invented, and everything happens in your browser.',
    use: 'Use it here',
    full: 'Open it full page',
    frame: 'Gapura demo with made-up data',
    straight: 'Go straight to',
    places: [
      { path: '/servers/survival', label: 'the console' },
      { path: '/servers/survival/files', label: 'files' },
      { path: '/servers/survival/addons', label: 'plugins' },
      { path: '/servers/new', label: 'a new server' },
      { path: '/admin/nodes', label: 'nodes' },
      { path: '/status/survival', label: 'the page for players' },
    ],
  },

  parts: {
    title: 'What you do not have to install',
    lead: 'What has to run on one machine that is both panel and node. For the other two, this is the setup with Docker from their documentation.',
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
        note: 'Its [one-command installer](https://pelican.dev/docs/panel/install) sets this up for you and adds Traefik, which takes care of HTTPS.',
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
    ],
    source: 'Read in the documentation of Pterodactyl 2.0.0 and Pelican 1.0.1 on 29 December 2026.',
  },

  measured: {
    title: 'What the panel takes for itself',
    lead: 'Each was installed as its own documentation describes, on a fresh machine of the same kind, with one panel and one node, and then left alone.',
    headline: (gapura: string, others: string) => `Idle, Gapura uses ${gapura} of memory, ${others}.`,
    other: (name: string, value: string) => `${name} ${value}`,
    and: ' and ',
    behind: (items: string) => `Gapura is not the lowest in every row: ${items}.`,
    behindItem: (metric: string, name: string) => `${metric} (${name})`,
    ahead: 'Gapura has the lowest value in every row here.',
    limits:
      'These are panels at rest; speed and load were not measured. A game needs the same memory under all three. On a machine that only runs a node, the difference is small. Installed without containers for the panel, both others take much less disk space, and Pelican less memory.',
    missing: 'not measured',
    unused: 'not used',
    none: 'none',
    method: (date: string, runner: string, runs: number) =>
      `Median of ${runs} runs on ${runner}, ${date}. Lower is better, and every scale starts at zero.`,
    more: '[How it was measured](repo:docs/benchmarks.md), with the script to repeat it.',
    table: 'All numbers as a table',
    metric: 'Measured',
    range: (min: string, max: string) => `${min} to ${max}`,
    setups: 'What was installed',
    sample: 'These numbers are placeholders. They have not been measured, and a public build refuses them.',
    unit: { seconds: 's', percent: '%' },
  },

  daily: {
    title: 'What is different in daily use',
    home: {
      title: 'A node at home',
      text: 'The node calls the panel, so its management needs no domain, no certificate and no open port. A home router or carrier-grade NAT is not in the way.',
      limit: 'Players still have to reach the game itself: forward its port, or use a VPN or tunnel for games.',
      figure: 'Who opens the connection',
      ours: 'Gapura',
      theirs: 'Pterodactyl and Pelican',
      browser: 'Your browser',
      panel: 'Panel',
      node: 'Node',
      oursNote: 'Only the panel needs an address.',
      theirsNote: 'The node needs an address and an open port, with a domain and a certificate if the panel uses HTTPS.',
      oursAlt: 'The browser connects to the panel. The node connects to the panel as well, from behind the router.',
      theirsAlt: 'The browser connects to the panel and to the node. The panel connects to the node.',
      router: 'home router',
    },
    restart: {
      title: 'Update while people play',
      text: 'Every game runs in its own systemd unit, next to a small helper that holds its console. The panel and the node can go away and come back without the players noticing.',
      figure: 'An update, as the processes see it',
      panel: 'Panel and node',
      game: 'Game',
      update: 'restart',
      alt: 'The line of the panel and node is interrupted while they restart. The line of the game has no gap.',
    },
    sleep: {
      title: 'Empty servers sleep',
      text: 'A Minecraft: Java Edition server can stop when nobody has played for a while, and start again when somebody joins. Until then its memory is free for the others.',
      playing: 'played',
      empty: 'empty',
      asleep: 'asleep',
      joins: 'somebody joins',
      memory: 'Memory of one server',
      alt: 'Memory stays level while people play and for some time after they left, drops to almost nothing while the server sleeps, and rises when somebody joins.',
      schematic: 'A drawing of the principle, without measured values.',
    },
    plugins: {
      title: 'Plugins and mods',
      text: 'For Minecraft, search Modrinth and Hangar in the panel, install what you find, and see which ones have an update.',
    },
    page: {
      title: 'A page for your players',
      text: 'Each server can have a public page with its address and who is on, and a badge for other websites. News can also go to Discord and Telegram.',
    },
    moving: {
      title: 'Moving in from Pterodactyl or Pelican',
      text: 'Gapura reads your running panel and proposes a plan before it copies anything. The old panel is only read, apart from a temporary archive for each server, so you can try it with one.',
      comes: 'Comes along',
      comesList: ['Users', 'Servers and their files', 'Eggs, mostly; what could not be converted is listed'],
      stays: 'Stays behind',
      staysList: ['Passwords', 'Members and schedules', 'Old backups', 'Contents of databases'],
      limit: 'Tried with real panels, but with a stand-in for Wings and with small installations. [The steps](repo:docs/install.md#coming-from-pterodactyl-or-pelican)',
    },
  },

  emblem: {
    title: 'Every server gets a cloth of its own',
    text: 'In a long list you find a server by its batik before you have read its name. The pattern is computed from the server, the colour comes from the game.',
    label: 'Name a server',
    initial: 'Friday server',
    game: 'Game',
    note: 'The panel uses the id of a server instead of its name, so renaming it does not change the cloth. You can also pick another pattern.',
    motifs: {
      kawung: 'Sugar palm fruit cut open, four ovals meeting at a point.',
      parang: 'The broken blade, a slanting row of S-curves.',
      ceplok: 'A rosette in every square, tied to its neighbours at the corners.',
      truntum: 'Stars in the night sky, drawn by a queen while she waited.',
      nitik: 'Small squares, drawn to look like woven cloth.',
      gringsing: 'Dragon scales, one of the oldest patterns.',
    },
  },

  compare: {
    title: 'Next to the other two',
    lead: 'Pterodactyl and Pelican are proven, have large communities and can do more. Gapura needs far less around it.',
    caption: 'Gapura, Pterodactyl and Pelican compared',
    aspect: 'Aspect',
    columns: ['Gapura', 'Pterodactyl', 'Pelican'],
    rows: [
      ['Maturity', 'first alpha', '[public since 2015](https://github.com/pterodactyl/panel), 2.0 stable', '[1.0 stable](https://github.com/pelican/panel/releases/tag/v1.0.0), based on Pterodactyl'],
      ['The panel needs', 'nothing else, SQLite is built in', '[PHP, MariaDB or MySQL, Redis, a web server, a queue worker and cron](https://docs.pterodactyl.io/v2/panel/requirements)', '[Docker](https://pelican.dev/docs/panel/install), or PHP and a web server'],
      ['A node needs', 'systemd; bubblewrap without root', '[Docker](https://docs.pterodactyl.io/v2/wings/installing)', '[Docker](https://pelican.dev/docs/wings/install)'],
      ['Runs without root', 'yes', 'the documented setup is a root service', '[Wings runs as root](https://pelican.dev/docs/wings/optional-config)'],
      ['Connection to nodes', 'the node calls the panel', '[panel and browsers connect to the node](https://docs.pterodactyl.io/v2/project/how-it-works)', '[panel and browsers connect to the node](https://pelican.dev/docs/panel/first-server)'],
      ['Isolation of games', 'systemd sandbox or bubblewrap; the network is shared with the machine', 'Docker container with a network of its own', 'Docker container with a network of its own'],
      ['Ready-made games', 'more than twenty, most of them verified; imports eggs, with limits', '[hundreds of eggs](https://eggs.pterodactyl.io/)', '[hundreds of eggs](https://pelican.dev/eggs/)'],
      ['Minecraft plugins and mods', 'built in, from Modrinth and Hangar', 'not built in', '[with a plugin](https://github.com/pelican-dev/plugins), from Modrinth'],
      ['Extensions for the panel', 'no', '[SDK](https://docs.pterodactyl.io/v2/extensions) and [marketplace](https://pterodactyl.io/marketplace)', '[plugins](https://pelican.dev/docs/panel/advanced/plugins)'],
      ['Sign-in', 'password, two-factor', 'password, two-factor', 'also passkeys and OAuth'],
      ['Languages', 'English, Indonesian', 'English', '[more than 30](https://github.com/pelican/panel/releases/tag/v1.0.0)'],
      ['Licence', 'MIT', 'MIT', 'AGPL-3.0 (panel), MIT (Wings)'],
    ],
    source: 'Checked on 29 December 2026 against Pterodactyl 2.0.0 and Pelican 1.0.1. [The full comparison](repo:docs/comparison.md) has every row and source. Tell us if something is wrong.',
    theirs: {
      title: 'Choose Pterodactyl or Pelican if',
      list: ['you host for paying customers', 'you want games in containers with a network of their own', 'you need extensions, passkeys or a game that only exists as a Docker image', 'you want help from people who have had your problem before'],
    },
    ours: {
      title: 'Choose Gapura if',
      list: ['you run servers for yourself and friends', 'you do not want to look after Docker, PHP and a database for that', 'you have no root on the machine, or do not want to hand it out', 'your spare machine stands behind a home router'],
    },
  },

  status: {
    title: 'What is proven, and what is not',
    lead: 'This is a first alpha, and all of it is new. **Nobody has audited the code.** This is how far it was tried.',
    head: ['Part', 'Tried with', 'Not yet'],
    rows: [
      ['Root mode', 'an automatic test on Ubuntu 24.04 and 26.04: isolation, limits, upgrade while a game runs', 'other distributions, months of use'],
      ['Games', 'real installations; the panel marks each template that passed', 'the unmarked ones, which may need a fix'],
      ['Backups in S3', 'MinIO', 'AWS, Cloudflare R2, Backblaze'],
      ['Databases', 'MariaDB 10.11 and 11.8, MySQL 8.0 and 8.4', ''],
      ['Moving a server', 'two nodes on one machine, interrupted at every step', 'slow or unreliable lines between nodes'],
      ['Import', 'Pterodactyl 1.15.3 and 2.0.0, Pelican 1.0.1, with a stand-in for their node software', 'a complete installation that has been in use'],
      ['Sleeping servers', 'Minecraft: Java Edition', 'behind a proxy such as Velocity'],
      ['Telegram', 'an imitation of its interface', 'the real service'],
    ],
    missing: 'Not there: extensions for the panel, sign-in with passkeys or OAuth, a network of its own for each game, and nodes on Windows or macOS.',
    model: 'The [security model](repo:docs/architecture.md#security-model) says what we aim for, and the [roadmap](repo:docs/roadmap.md) what comes next.',
  },

  install: {
    title: 'Install it',
    warning: 'Use this alpha for servers you can afford to lose, and keep your own backups.',
    user: { title: 'For your user, without root', text: 'Needs the package `bubblewrap`, which keeps games away from your files.' },
    system: { title: 'For the whole system', text: 'As root, each server gets a user id of its own. This isolates more strongly.' },
    needs: 'Linux on x86-64 or arm64 with systemd, and `curl`.',
    then: 'The installer checks the SHA-256 of the download, sets up a service, and prints an address and a setup code. Open the address, enter the code, choose a game.',
    dry: 'To see first what it would do:',
    source: 'From source',
    sourceText: 'With Go 1.26.12 or newer and Node.js 22 or newer:',
    docs: 'Read the installation guide',
    copy: 'Copy',
    copied: 'Copied',
  },

  contribute: {
    title: 'A game is one YAML file',
    text: 'How to install it, how to start and stop it, when it is ready, and what people may change in the panel. No image to build.',
    excerpt: (file: string) => `From \`${file}\`, shortened`,
    test: (names: string) =>
      `You can help without writing code. ${names} have a template that nobody has confirmed yet: install one, play, and tell us what happened.`,
    and: ' and ',
    tested: 'Every template has been confirmed by now. A second look on another distribution still helps.',
    templates: 'How templates work',
    contributing: 'Contributing, on one page',
  },

  footer: {
    label: 'Footer',
    meaning: 'A gapura is the gate at the entrance of a Javanese or Balinese compound.',
    licence: '[MIT licence](repo:LICENSE)',
    docs: 'Documentation',
    changelog: 'Changelog',
    security: 'Report a security problem',
    trademark: 'Pterodactyl is a registered trademark of its owner. Gapura is not affiliated with Pterodactyl, Pelican or the makers of any game.',
    theme: 'Theme',
    themes: { system: 'System', light: 'Light', dark: 'Dark' },
    language: 'Language',
  },

  notFound: { title: 'There is nothing at this address', text: 'The link may be old, or mistyped.', home: 'Go to the start page' },
}
