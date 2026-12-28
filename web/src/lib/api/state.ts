/** Lifecycle of a server as the API reports it; see ServerState in internal/api/types.go. */
export type State =
  | 'installing'
  | 'install_failed'
  | 'offline'
  | 'starting'
  | 'running'
  | 'stopping'
  | 'crashed'
  /** Nobody was on for a while: stopped, but it wakes when somebody joins. */
  | 'sleeping'
  | 'unknown'

/** What a person sees: suspension hides whatever state is underneath, and so does work on a stopped server's files. */
export type Phase = State | 'suspended' | 'restoring' | 'moving'

export type PowerAction = 'start' | 'stop' | 'restart' | 'kill'
