/** One typed function per route of docs/architecture.md. */
import { request, send, settle, url } from './client'
import type { PowerAction } from './state'
import type { Template } from './template'
import { transport, type UploadOptions } from './transport'
import type * as T from './types.gen'

export { ApiError, type ErrorCode } from './client'
export type * from './state'
export type * from './template'
export type * from './types.gen'

type Paging = { cursor?: string; limit?: number }
/** `event` is a name or the start of one: 'file.' is everything about files. */
type ActivityQuery = Paging & { event?: string }

const get = <R>(path: string, query?: Record<string, string | number | boolean | undefined>) =>
  request<R>('GET', path, { query })
const post = <R = void>(path: string, json?: unknown) => request<R>('POST', path, { json })
const put = <R = void>(path: string, json?: unknown) => request<R>('PUT', path, { json })
const patch = <R = void>(path: string, json?: unknown) => request<R>('PATCH', path, { json })
const del = (path: string) => request<void>('DELETE', path)
const at = (id: string) => `/api/servers/${id}`

export const api = {
  bootstrap: () => get<T.Bootstrap>('/api/bootstrap'),
  setup: (r: T.SetupRequest) => post<T.User>('/api/setup', r),
  login: (r: T.LoginRequest) => post<T.User>('/api/auth/login', r),
  logout: () => post('/api/auth/logout'),
  overview: () => get<T.Overview>('/api/overview'),
  activity: (p?: ActivityQuery) => get<T.Page<T.Activity>>('/api/activity', p),
  placements: () => get<T.Node[]>('/api/placements'),
  /** The one-time link by which a person chooses a password, before signing in. */
  passwordLink: (token: string) => get<T.PasswordLinkInfo>('/api/auth/password-link', { token }),
  usePasswordLink: (r: T.UsePasswordLinkRequest) => post('/api/auth/password-link', r),

  account: {
    get: () => get<T.User>('/api/account'),
    update: (r: Pick<T.UpdateUserRequest, 'username' | 'email'>) => patch<T.User>('/api/account', r),
    password: (r: T.ChangePasswordRequest) => post('/api/account/password', r),
    totpSetup: () => post<T.TOTPSetup>('/api/account/totp'),
    totpEnable: (r: T.TOTPEnableRequest) => post<T.RecoveryCodes>('/api/account/totp/enable', r),
    totpDisable: (r: T.TOTPDisableRequest) => post('/api/account/totp/disable', r),
    sessions: () => get<T.Session[]>('/api/account/sessions'),
    endSession: (id: string) => del(`/api/account/sessions/${id}`),
    keys: () => get<T.APIKey[]>('/api/account/keys'),
    createKey: (r: T.CreateAPIKeyRequest) => post<T.CreatedAPIKey>('/api/account/keys', r),
    deleteKey: (id: string) => del(`/api/account/keys/${id}`),
    sshKeys: () => get<T.SSHKey[]>('/api/account/ssh-keys'),
    addSshKey: (r: T.CreateSSHKeyRequest) => post<T.SSHKey>('/api/account/ssh-keys', r),
    removeSshKey: (id: string) => del(`/api/account/ssh-keys/${id}`),
  },

  users: {
    list: () => get<T.User[]>('/api/users'),
    get: (id: string) => get<T.User>(`/api/users/${id}`),
    create: (r: T.CreateUserRequest) => post<T.User>('/api/users', r),
    update: (id: string, r: T.UpdateUserRequest) => patch<T.User>(`/api/users/${id}`, r),
    remove: (id: string) => del(`/api/users/${id}`),
    passwordLink: (id: string) => post<T.PasswordLink>(`/api/users/${id}/password-link`),
  },

  nodes: {
    list: () => get<T.Node[]>('/api/nodes'),
    get: (id: string) => get<T.Node>(`/api/nodes/${id}`),
    create: (r: T.CreateNodeRequest) => post<T.NodeJoin>('/api/nodes', r),
    update: (id: string, r: T.UpdateNodeRequest) => patch<T.Node>(`/api/nodes/${id}`, r),
    remove: (id: string) => del(`/api/nodes/${id}`),
    rotateToken: (id: string) => post<T.NodeJoin>(`/api/nodes/${id}/token`),
    /** About the panel and this node. */
    report: (id: string) => get<T.Report>('/api/report', { node: id }),
  },

  /** The panel as a way in for nodes that players cannot reach. */
  relay: {
    get: () => get<T.Relay>('/api/relay'),
    save: (r: T.Relay) => put<T.Relay>('/api/relay', r),
  },

  webhooks: {
    list: () => get<T.Webhook[]>('/api/webhooks'),
    create: (r: T.SaveWebhookRequest) => post<T.CreatedWebhook>('/api/webhooks', r),
    update: (id: string, r: T.SaveWebhookRequest) => patch<T.Webhook>(`/api/webhooks/${id}`, r),
    remove: (id: string) => del(`/api/webhooks/${id}`),
    test: (id: string) => post<T.Webhook>(`/api/webhooks/${id}/test`),
  },

  storage: {
    get: () => get<T.BackupStorage>('/api/backup-storage'),
    save: (r: T.SaveBackupStorageRequest) => put<T.BackupStorage>('/api/backup-storage', r),
    remove: () => del('/api/backup-storage'),
    /** Writes, reads and deletes a small object. */
    test: (r: T.SaveBackupStorageRequest) => post('/api/backup-storage/test', r),
  },

  databaseHosts: {
    list: () => get<T.DatabaseHost[]>('/api/database-hosts'),
    create: (r: T.SaveDatabaseHostRequest) => post<T.DatabaseHost>('/api/database-hosts', r),
    update: (id: string, r: T.SaveDatabaseHostRequest) => patch<T.DatabaseHost>(`/api/database-hosts/${id}`, r),
    remove: (id: string) => del(`/api/database-hosts/${id}`),
  },

  /** From Pterodactyl or Pelican. */
  imports: {
    list: () => get<T.Import[]>('/api/imports'),
    /** Reads the other panel and plans; nothing is changed yet. */
    create: (r: T.CreateImportRequest) => post<T.Import>('/api/imports', r),
    get: (id: string) => get<T.Import>(`/api/imports/${id}`),
    run: (id: string, r: T.RunImportRequest) => post(`/api/imports/${id}/run`, r),
    remove: (id: string) => del(`/api/imports/${id}`),
  },

  /** A world of Minecraft: Java Edition for a new server. Everybody has room for one. */
  world: {
    get: () => get<T.World>('/api/world'),
    upload: async (file: Blob, opts: UploadOptions) =>
      (await (await settle(transport.upload('/api/world', file, opts), '/api/world')).json()) as T.World,
    /** Cancels an upload or a run, and otherwise deletes what was uploaded. */
    remove: (revision = '') => request<void>('DELETE', '/api/world', { query: { revision: revision || undefined } }),
    /** Takes minutes: ask with get how far it is. */
    bring: (r: T.BringWorldRequest) => post<T.World>('/api/world/server', r),
  },

  templates: {
    list: () => get<T.TemplateSummary[]>('/api/templates'),
    get: (id: string) => get<Template>(`/api/templates/${id}`),
    import: (r: T.ImportTemplateRequest) => post<T.ImportTemplateResult>('/api/templates/import', r),
    remove: (id: string) => del(`/api/templates/${id}`),
  },

  servers: {
    list: (all = false) => get<T.Server[]>('/api/servers', { all }),
    get: (id: string) => get<T.ServerDetail>(at(id)),
    create: (r: T.CreateServerRequest) => post<T.ServerDetail>('/api/servers', r),
    update: (id: string, r: T.UpdateServerRequest) => patch<T.ServerDetail>(at(id), r),
    /** `force` drops the record of a server whose node is away; admins only. */
    remove: (id: string) => del(at(id)),
    power: (id: string, action: PowerAction) => post(`${at(id)}/power`, { action } satisfies T.PowerRequest),
    command: (id: string, command: string) => post(`${at(id)}/command`, { command } satisfies T.CommandRequest),
    transfer: (id: string, r: T.TransferRequest) => post(`${at(id)}/transfer`, r),
    /** Stops a move, or forgets one that failed. */
    cancelTransfer: (id: string) => del(`${at(id)}/transfer`),
    reinstall: (id: string, wipe: boolean) => post(`${at(id)}/reinstall`, { wipe } satisfies T.ReinstallRequest),
    activity: (id: string, p?: ActivityQuery) => get<T.Page<T.Activity>>(`${at(id)}/activity`, p),
    invite: (id: string) => get<T.Invite>(`${at(id)}/invite`),
    /** The panel tries the address itself, which takes up to four seconds. Only when the invite is `checkable`. */
    checkInvite: (id: string) => post<T.Invite>(`${at(id)}/invite/check`),
    report: (id: string) => get<T.Report>(`${at(id)}/report`),
  },

  addons: {
    /** `updates` also asks the sources for newer versions, which takes a moment. */
    list: (id: string, updates = false) => get<T.AddonList>(`${at(id)}/addons`, { updates }),
    search: (id: string, q: { q?: string; source?: string; sort?: string; cursor?: string }) =>
      get<T.Page<T.AddonProject>>(`${at(id)}/addons/search`, q),
    project: (id: string, source: string, project: string) =>
      get<T.AddonProjectDetail>(`${at(id)}/addons/projects/${source}/${encodeURIComponent(project)}`),
    install: (id: string, r: T.InstallAddonRequest) => post<T.AddonChange>(`${at(id)}/addons`, r),
    update: (id: string, addon: string, r: T.UpdateAddonRequest) => patch<T.AddonChange>(`${at(id)}/addons/${addon}`, r),
    remove: (id: string, addon: string) => del(`${at(id)}/addons/${addon}`),
  },

  databases: {
    list: (id: string) => get<T.DatabaseList>(`${at(id)}/databases`),
    create: (id: string, r: T.CreateDatabaseRequest) => post<T.Database>(`${at(id)}/databases`, r),
    remove: (id: string, database: string) => del(`${at(id)}/databases/${database}`),
    renewPassword: (id: string, database: string) => post<T.Database>(`${at(id)}/databases/${database}/password`),
  },

  members: {
    list: (id: string) => get<T.Member[]>(`${at(id)}/members`),
    add: (id: string, r: T.SaveMemberRequest) => post<T.Member>(`${at(id)}/members`, r),
    update: (id: string, user: string, r: T.SaveMemberRequest) => patch<T.Member>(`${at(id)}/members/${user}`, r),
    remove: (id: string, user: string) => del(`${at(id)}/members/${user}`),
  },

  files: {
    list: (id: string, path: string) => get<T.FileList>(`${at(id)}/files`, { path }),
    /** The raw response: read it as text, blob or stream. */
    read: (id: string, path: string) => send('GET', `${at(id)}/files/content`, { query: { path } }),
    /** For <a href download>; a directory arrives as .tar.gz. */
    downloadUrl: (id: string, path: string) => url(`${at(id)}/files/content`, { path, download: true }),
    /** Pass the entry's `modified` to get a 409 conflict instead of overwriting someone else's edit. */
    write: async (id: string, path: string, file: Blob | string, opts: UploadOptions & { unmodifiedSince?: string } = {}) => {
      const target = url(`${at(id)}/files/content`, { path })
      const headers: Record<string, string> = { ...opts.headers }
      if (opts.unmodifiedSince) headers['If-Unmodified-Since-Ms'] = String(Date.parse(opts.unmodifiedSince))
      const body = typeof file === 'string' ? new Blob([file]) : file
      const res = await settle(transport.upload(target, body, { ...opts, headers }), target)
      return (await res.json()) as T.FileEntry
    },
    op: (id: string, op: T.FileOp) => post(`${at(id)}/files/ops`, op),
  },

  backups: {
    list: (id: string) => get<T.Backup[]>(`${at(id)}/backups`),
    create: (id: string, r: T.CreateBackupRequest) => post<T.Backup>(`${at(id)}/backups`, r),
    update: (id: string, backup: string, r: T.UpdateBackupRequest) =>
      patch<T.Backup>(`${at(id)}/backups/${backup}`, r),
    remove: (id: string, backup: string) => del(`${at(id)}/backups/${backup}`),
    restore: (id: string, backup: string, wipe: boolean) =>
      post(`${at(id)}/backups/${backup}/restore`, { wipe } satisfies T.RestoreBackupRequest),
    downloadUrl: (id: string, backup: string) => `${at(id)}/backups/${backup}/download`,
  },

  schedules: {
    list: (id: string) => get<T.Schedule[]>(`${at(id)}/schedules`),
    create: (id: string, r: T.SaveScheduleRequest) => post<T.Schedule>(`${at(id)}/schedules`, r),
    update: (id: string, schedule: string, r: T.SaveScheduleRequest) =>
      put<T.Schedule>(`${at(id)}/schedules/${schedule}`, r),
    remove: (id: string, schedule: string) => del(`${at(id)}/schedules/${schedule}`),
    run: (id: string, schedule: string) => post(`${at(id)}/schedules/${schedule}/run`),
  },
}
