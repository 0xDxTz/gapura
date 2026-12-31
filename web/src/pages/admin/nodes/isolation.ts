import type { NodeInfo } from '$lib/api'
import type { PlainKey } from '$lib/i18n'

export type Isolation = 'strong' | 'sandbox' | 'none'

export const isolationOf = (info: NodeInfo): Isolation =>
  info.isolation === 'strong' || info.isolation === 'sandbox' ? info.isolation : 'none'

/** What the isolation of a node means for the person who answers for it. */
export function promises(info: NodeInfo): { kept: boolean; text: PlainKey }[] {
  const level = isolationOf(info)
  // The node says so in a sentence when systemd cannot enforce limits for it.
  // Windows needs no systemd for that, it has job objects.
  const limited = (info.driver !== 'process' || info.system === 'windows') && !info.warnings.some((w) => /limits are not enforced/i.test(w))
  return [
    level === 'none' ? { kept: false, text: 'nodes.promise.files.no' } : { kept: true, text: 'nodes.promise.files' },
    level === 'strong' ? { kept: true, text: 'nodes.promise.users' } : { kept: false, text: 'nodes.promise.users.no' },
    limited ? { kept: true, text: 'nodes.promise.limits' } : { kept: false, text: 'nodes.promise.limits.no' },
  ]
}

export interface Warning {
  text: string
  command?: string
  /** What to do after the command. */
  then?: string
}

/** Splits "Something is wrong. To fix it run: <command>, then log in again." */
export function readWarning(sentence: string): Warning {
  const found = /^(.*?)\s*To fix it run: (.+?)(?:, (then [^&|]+?))?$/s.exec(sentence.trim())
  if (!found) return { text: sentence }
  return { text: found[1]!, command: found[2]!, then: found[3]?.replace(/\.$/, '') }
}
