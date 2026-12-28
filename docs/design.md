# Design

The product is named after the gapura, the gate at the entrance of a Javanese or Balinese compound.
The interface should feel like that: calm, stately, carved from few materials. Grand through
proportion and one rich detail, never through glow, glass or gradients.

**Users.** Someone running three servers for friends from a phone, and a host running three hundred.
Both mostly want: is it up, who is on, what did the console say, do the thing now.

## Palette (OKLCH-tuned hexes; tokens in `web/src/styles/tokens.css`)

Dark is moss-black stone with gold leaf; light is pale andesite. Both are first class
(`system | light | dark`, stored per browser).

| Token | Dark | Light | Use |
|---|---|---|---|
| `--bg` | `#0e1412` | `#edf0ec` | page |
| `--surface` | `#151d1a` | `#ffffff` | panels |
| `--raised` | `#1d2723` | `#f3f6f2` | hover, inputs |
| `--press` | `#26322d` | `#e6ebe5` | pressed, chosen segment |
| `--line` | `#2a3631` | `#d3dad4` | 1px separators |
| `--edge` | `#5d6e66` | `#87958d` | borders of inputs (3:1) |
| `--ink` | `#eaf0ea` | `#12201a` | text |
| `--ink-2` | `#a3b2a9` | `#4b5d54` | secondary (≥ 4.5:1) |
| `--ink-3` | `#84958b` | `#5b6c63` | hints (still AA) |
| `--gold` | `#dcb25a` | `#d9a93f` | primary action fill, with `#1a1408` text |
| `--gold-ink` | `#e6c274` | `#7a5a10` | links, selected text |
| `--ok` | `#5fc58c` | `#1a7748` | running |
| `--warn` | `#ee9a55` | `#a4520c` | starting, stopping, installing |
| `--bad` | `#ee7566` | `#b3301f` | crashed, destructive |
| `--idle` | `#84958b` | `#5b6c63` | offline |

Gold means "act here" or "you are here"; nothing decorative is gold except the logo.
State is never colour alone: always a word or a distinct shape with it.

## Type

Plus Jakarta Sans (variable, self-hosted) for everything; JetBrains Mono for console, code, addresses,
ids. Scale 12 / 13 / 14 (base) / 16 / 20 / 28 / 40. Page titles 28/650 with -0.02em. Sentence case
everywhere. No all-caps labels. Numbers that change use `tabular-nums`.

## Signature: the emblem

Every server carries an emblem: an SVG of batik geometry (kawung, parang, ceplok, truntum, nitik,
gringsing) generated from a hash of its id and tinted with its template's colour. It is how you find a
server at a glance. Small (32–40px tile) in lists and the switcher; as a wide, quiet band on the
server page. There the title stands on plain stone whose edge steps down over the cloth like the side of
the gate. Nowhere else. It is the only ornament in the product.

Sign-in and setup are the gate itself: the two halves of a candi bentar in `--surface` with carved
1px lines, the form standing in the opening.

## Layout

- Left rail 232px: logo, server switcher (search, `/`), then navigation. Under 900px it becomes a top
  bar with a drawer; server sub-navigation becomes a horizontally scrolling tab row.
- Home for a normal user **is** their server list. Rows, not cards: emblem, name + address (click to
  copy), state, players, CPU and memory with 60-point sparklines, power button. Grouping by node when
  there is more than one. Admins get a one-line fleet summary above it, not a grid of stat tiles.
- Server page: band with emblem pattern, name, state, address, power controls; tabs Console, Files,
  Backups, Schedules, Members, Settings, Activity. Console tab: console takes the space, a narrow
  column shows CPU, memory, disk, players.
- Power: one main button that fits the state (Start, Stop, …) plus a menu for restart and kill.
- Radius 10 panels, 8 controls, 6 small. Depth by surface step and 1px line; shadow only for things
  that float (menu, dialog, toast). Never nest panel in panel.
- Motion 120–180ms, only for state change and floating things; none under `prefers-reduced-motion`.

## Behaviour

- Realtime everywhere (`/api/events`, server `ws`); no refresh buttons. When the connection drops, say
  so in one quiet bar and reconnect.
- Command palette `Ctrl/⌘ K`: jump to server, page, or run power actions.
- Destructive: a dialog naming the thing and what is lost; deleting a server requires typing its name.
- Loading: keep layout, skeleton only after 200ms. Empty: one sentence and the action that fixes it.
- Errors say what happened and what to do; show `api.Error.message`, map `fields` to inputs.
- Keyboard reachable, visible focus (2px gold-ink ring), labelled controls, targets ≥ 40px on touch,
  WCAG AA contrast.
- UI strings live in `web/src/lib/i18n/{en,id}.ts` (typed, same keys). English and Indonesian ship.

## Copy

Plain, short, specific. Buttons are verbs ("Create server", "Restore"), the toast repeats it
("Backup restored"). No exclamation marks, no "successfully", no blame.

## Weight budget

First load ≤ 90 kB of JS+CSS gzip (fonts excluded); the public status page, which strangers open on a
phone, ≤ 30 kB. Editor and charts load on demand. No UI kit, no
CSS framework, no CDN: the panel must work on a LAN without internet.
