/** Lifecycle of a server as the API reports it; see ServerState in internal/api/types.go. */
export type State =
  | 'installing'
  | 'install_failed'
  | 'offline'
  | 'starting'
  | 'running'
  | 'stopping'
  | 'crashed'
  | 'unknown'

/** What a person sees: suspension hides whatever state is underneath. */
export type Phase = State | 'suspended'

export type PowerAction = 'start' | 'stop' | 'restart' | 'kill'
