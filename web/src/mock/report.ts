/** What internal/report would write about the world of the demo, with the same keys in the same order. */
import type * as T from '$lib/api'
import { causeOf, type Cause } from '$lib/console/causes'

const REASONS: Record<Cause, string> = { port: 'port-in-use', memory: 'out-of-memory', java: 'wrong-java', eula: 'eula-not-accepted', disk: 'disk-full' }

const list = (words: string[]) => words.join(', ') || 'none'
const gb = (mb: number) => `${mb < 10_240 ? (mb / 1024).toFixed(1) : mb < 102_400 ? Math.round(mb / 1024) : Math.round(mb / 10_240) * 10} GB`
const limit = (n: number, unit: string) => (n ? `${n} ${unit}` : 'unlimited')
/** As `roughly` there. */
function about(seconds: number): string {
  const [n, unit] = seconds < 3600 ? [seconds / 60, 'minute'] : seconds < 172_800 ? [seconds / 3600, 'hour'] : [seconds / 86_400, 'day']
  return n < 1 ? 'less than a minute' : `about ${Math.floor(n)} ${unit}${Math.floor(n) === 1 ? '' : 's'}`
}
/** What a visitor typed as a version is checked as strictly as there: a visitor may paste the report into a real issue. */
export function gameVersion(v: string, template: string): string {
  if (!v || !template) return 'not known'
  if (['minecraft-bedrock', 'terraria', 'terraria-tshock'].includes(template)) v = v.replace(/^(1(\.\d{1,3}){2})\.\d{1,3}$/, '$1')
  return /^\d{1,4}(\.\d{1,5}){1,2}(-(pre|rc)-?\d{1,2})?$/.test(v) ? v : 'other'
}
const COMMIT = '5ddf392'

const section = (title: string, lines: Record<string, string | number>) =>
  `**${title}**\n\n${Object.entries(lines).map(([key, value]) => `- ${key}: ${value}\n`).join('')}`

const system = (i: T.NodeInfo) => `${i.os}, ${i.arch}, kernel ${/^\d+\.\d+(\.\d+)?/.exec(i.kernel)?.[0] ?? 'not known'}`
const installation = (i: T.NodeInfo) => (i.driver === 'systemd-system' ? 'root service' : 'user service')

export function panelReport(version: string, local: T.Node, node: T.Node): string {
  const i = node.info
  return `${section('Gapura report', {
    Gapura: `${version} (${COMMIT})`, System: system(local.info!), Installation: installation(local.info!), Database: 'schema 4',
  })}\n${section('Node', {
    Kind: `${node.local ? 'built in' : 'remote'}, connected: ${node.online ? 'yes' : 'no'}`, Gapura: `${i?.version ?? 'not known'}, same build as the panel: ${i ? (i.version === version ? 'yes' : 'no') : 'not known'}`,
    System: i ? system(i) : 'not known', Installation: i ? installation(i) : 'not known', Isolation: i ? `${i.isolation}, ${i.driver}` : 'not known, not known',
    Warnings: i?.warnings.length ? 'limits-not-enforced' : 'none',
    'Free memory': i && node.stats ? `about ${gb(i.memory_mb - node.stats.memory_used_mb)} of ${gb(i.memory_mb)}` : 'not known',
    'Free disk': i && node.stats ? `about ${gb(i.disk_mb - node.stats.disk_used_mb)} of ${gb(i.disk_mb)}` : 'not known',
    Router: node.network?.router.state ?? 'not known', Servers: node.server_count,
  })}`
}

export const memberReport = (version: string) =>
  section('Gapura report', { Gapura: version, 'Machine and node': 'not shown, only an admin sees it' })

export function serverReport(d: T.ServerDetail, invite: T.Invite, perms: string[], builtin: boolean, lines: T.ConsoleLine[]): string {
  const write = perms.includes('settings.write')
  const settings = write || perms.includes('settings.read')
  const hidden = 'not shown, this needs the permission to read the settings'
  const changed = d.template.variables.filter((v) => (d.variables[v.key] ?? v.default) !== v.default && (v.type !== 'secret' || write)).map((v) => v.key)
  const up = d.stats?.uptime_seconds
  const cause = causeOf(lines)
  const code = /\(exit code (\d+)\)/.exec(lines.findLast((l) => l.stream === 'sys' && l.text.includes('ended by itself'))?.text ?? '')?.[1]
  const failed = d.state === 'crashed' || d.state === 'install_failed'
  return section('Server', {
    Template: builtin ? `${d.template_id}, built-in` : 'custom',
    'Game version': gameVersion(invite.version, builtin ? d.template_id : ''),
    State: d.state + (d.state === 'running' && up ? `, for ${about(up)}` : ''),
    'Last end': d.state === 'install_failed' ? 'installation, exit code 1, by itself' : failed ? `game, ${code ? `exit code ${code}` : 'SIGABRT'}, by itself` : 'not recorded',
    Reason: d.state === 'install_failed' ? 'script-failed' : !failed ? 'none' : cause ? REASONS[cause] : 'not known',
    'Install error': d.install_error ? 'script-failed' : 'none',
    'Ports before the start': 'free',
    'Ports after the start': d.closed_port ? 'check-finished, closed port found' : d.state === 'running' ? 'check-finished, no closed port found' : 'check-not-begun',
    'Closed port': d.closed_port ? `${d.closed_port}, protocol ${d.template.ports.find((p) => p.name === d.ports.find((q) => q.port === d.closed_port)?.name)?.listens ?? 'not known'}` : 'none',
    Friends: `way: ${invite.way}, reach: ${invite.reach}, problem: ${invite.problem ?? 'none'}`,
    Sleeps: d.sleep_minutes ? `after ${d.sleep_minutes} minutes` : 'never',
    Limits: `${limit(d.limits.memory_mb, 'MB')} memory, ${limit(d.limits.cpu_percent, '%')} processor, ${limit(d.limits.disk_mb, 'MB')} disk`,
    'Changed settings': !settings ? hidden : builtin ? list(changed.sort()) : `${changed.length} of a custom template`,
    'Start command': settings ? (!d.start || d.start === d.start_default ? 'unchanged' : 'changed') : hidden,
    'Restarts after a crash': d.crash_restart ? 'yes' : 'no',
    'Waits for a restart': d.restart_needed ? 'yes' : 'no',
  })
}
