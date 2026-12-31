import type { Phase, PowerAction } from '$lib/api'
import { confirm } from '$lib/confirm.svelte'
import { t } from '$lib/i18n'
import type { LiveServer } from '$lib/live/servers.svelte'

/** What makes sense in each phase. The node has the last word (409). */
const ALLOWED: Record<Phase, PowerAction[]> = {
  offline: ['start'],
  crashed: ['start'],
  starting: ['stop', 'restart', 'kill'],
  running: ['stop', 'restart', 'kill'],
  closed: ['stop', 'restart', 'kill'],
  stopping: ['kill'],
  installing: [],
  restoring: [],
  moving: [],
  // Stopping it keeps it from waking when somebody joins.
  sleeping: ['start', 'stop'],
  install_failed: [],
  unknown: [],
  suspended: [],
}

export const allowed = (server: LiveServer): PowerAction[] => (server.can('power') ? ALLOWED[server.phase] : [])

/** Runs a power action, asking first when someone would notice: players online, or a kill. */
export async function power(server: LiveServer, action: PowerAction) {
  const name = server.info.name
  const players = server.stats?.players?.online ?? 0
  if (action === 'kill') {
    const yes = await confirm({
      title: t('power.kill.title', { name }),
      body: t('power.kill.body'),
      action: t('power.kill'),
      danger: true,
    })
    if (!yes) return
  } else if (action !== 'start' && server.state === 'running' && players > 0) {
    const yes = await confirm({
      title: t(action === 'stop' ? 'power.stop.title' : 'power.restart.title', { name }),
      body: t('power.players', { n: players }),
      action: t(`power.${action}`),
    })
    if (!yes) return
  }
  await server.power(action)
}
