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

/** What a person sees: suspension hides whatever state is underneath, and so does work on a stopped server's files.
 * A server is `closed` when the game runs, but does not listen on the port that players need. */
export type Phase = State | 'suspended' | 'restoring' | 'moving' | 'closed'

export type PowerAction = 'start' | 'stop' | 'restart' | 'kill'
