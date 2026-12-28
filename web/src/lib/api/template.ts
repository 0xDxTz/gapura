/**
 * The template types as they arrive over JSON. tygo reads the YAML tags of
 * internal/template, where these fields may be left out; the API always sends them.
 */
import type * as Gen from './template.gen'

type Always<T, K extends keyof T> = Omit<T, K> & Required<Pick<T, K>>

export type Limits = Required<Gen.Limits>
export type Variable = Always<Gen.Variable, 'default' | 'required' | 'admin_only' | 'reinstall'>
export type ConfigFile = Required<Gen.ConfigFile>
export type Stop = Always<Gen.Stop, 'timeout_seconds'>
export type Template = Omit<
  Always<Gen.Template, 'verified' | 'runtime' | 'tty' | 'ready'>,
  'variables' | 'limits' | 'files' | 'stop'
> & { variables: Variable[]; limits: Limits; files: ConfigFile[]; stop: Stop }

export type { Addons, Install, Port, Query, Ready, Runtime } from './template.gen'
