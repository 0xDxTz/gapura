import type { Route } from '$lib/router/router.svelte'

/** Every page of the panel. Link with href('name', params); see web/README.md to add one. */
export const routes = {
  home: { path: '/', page: () => import('./pages/Home.svelte'), frame: 'app' },
  'server.create': { path: '/servers/new', page: () => import('./pages/CreateServer.svelte'), frame: 'app', texts: ['games', 'world'] },

  'server.console': { path: '/servers/:id', page: () => import('./pages/server/Console.svelte'), frame: 'server' },
  'server.files': { path: '/servers/:id/files', page: () => import('./pages/server/Files.svelte'), frame: 'server' },
  'server.files.edit': { path: '/servers/:id/files/edit', page: () => import('./pages/server/files/Open.svelte'), frame: 'server' },
  'server.addons': { path: '/servers/:id/addons', page: () => import('./pages/server/Addons.svelte'), frame: 'server' },
  'server.backups': { path: '/servers/:id/backups', page: () => import('./pages/server/Backups.svelte'), frame: 'server' },
  'server.schedules': { path: '/servers/:id/schedules', page: () => import('./pages/server/Schedules.svelte'), frame: 'server' },
  'server.schedules.edit': { path: '/servers/:id/schedules/:schedule', page: () => import('./pages/server/schedules/Edit.svelte'), frame: 'server' },
  'server.databases': { path: '/servers/:id/databases', page: () => import('./pages/server/Databases.svelte'), frame: 'server' },
  'server.members': { path: '/servers/:id/members', page: () => import('./pages/server/Members.svelte'), frame: 'server' },
  'server.settings': { path: '/servers/:id/settings', page: () => import('./pages/server/Settings.svelte'), frame: 'server', texts: ['games'] },
  'server.activity': { path: '/servers/:id/activity', page: () => import('./pages/server/Activity.svelte'), frame: 'server' },

  // From a link an admin passed on; works without being signed in.
  password: { path: '/password', page: () => import('./pages/Password.svelte'), frame: 'bare' },

  account: { path: '/account', page: () => import('./pages/account/Account.svelte'), frame: 'app' },
  'account.security': { path: '/account/security', page: () => import('./pages/account/Security.svelte'), frame: 'app' },
  'account.keys': { path: '/account/keys', page: () => import('./pages/account/Keys.svelte'), frame: 'app' },

  'admin.nodes': { path: '/admin/nodes', page: () => import('./pages/admin/Nodes.svelte'), frame: 'app', admin: true },
  'admin.node': { path: '/admin/nodes/:id', page: () => import('./pages/admin/Node.svelte'), frame: 'app', admin: true },
  'admin.users': { path: '/admin/users', page: () => import('./pages/admin/Users.svelte'), frame: 'app', admin: true },
  'admin.user': { path: '/admin/users/:id', page: () => import('./pages/admin/User.svelte'), frame: 'app', admin: true },
  'admin.templates': { path: '/admin/templates', page: () => import('./pages/admin/Templates.svelte'), frame: 'app', admin: true },
  'admin.template': { path: '/admin/templates/:id', page: () => import('./pages/admin/Template.svelte'), frame: 'app', admin: true },
  'admin.activity': { path: '/admin/activity', page: () => import('./pages/admin/Activity.svelte'), frame: 'app', admin: true, texts: ['activity'] },
  'admin.webhooks': { path: '/admin/webhooks', page: () => import('./pages/admin/Webhooks.svelte'), frame: 'app', admin: true, texts: ['activity'] },

  'admin.import': { path: '/admin/import', page: () => import('./pages/admin/Import.svelte'), frame: 'app', admin: true },
  'admin.import.run': { path: '/admin/import/:id', page: () => import('./pages/admin/ImportRun.svelte'), frame: 'app', admin: true },
  'admin.settings': { path: '/admin/settings', page: () => import('./pages/admin/Storage.svelte'), frame: 'app', admin: true },
  'admin.settings.relay': { path: '/admin/settings/relay', page: () => import('./pages/admin/Relay.svelte'), frame: 'app', admin: true },
  'admin.settings.databases': { path: '/admin/settings/databases', page: () => import('./pages/admin/DatabaseHosts.svelte'), frame: 'app', admin: true },

  // Removed from production builds together with the page itself.
  ...(__KIT__ ? { kit: { path: '/_kit', page: () => import('./pages/Kit.svelte'), frame: 'bare' } } : {}),
} as const satisfies Record<string, Route>

export type RouteName = Exclude<keyof typeof routes, 'kit'>
