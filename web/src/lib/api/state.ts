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

/** What a person sees: suspension hides whatever state is underneath, and so does work on a stopped server's files. */
export type Phase = State | 'suspended' | 'restoring'

export type PowerAction = 'start' | 'stop' | 'restart' | 'kill'
