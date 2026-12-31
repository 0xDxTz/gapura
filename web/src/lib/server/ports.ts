import type { ServerPort } from '$lib/api'

const WORDS: Record<string, string> = { tcp: 'TCP', udp: 'UDP', both: 'TCP + UDP' }

/** "19132 TCP + UDP, 2457 UDP", as routers and firewalls want to know it. */
export const portWords = (ports: readonly ServerPort[]): string => ports.map((p) => `${p.port} ${WORDS[p.protocol] ?? ''}`.trim()).join(', ')
