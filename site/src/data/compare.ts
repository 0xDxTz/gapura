/** Who stands beside Gapura in the comparison. The words are in src/i18n, the sources in docs/comparison.md. */
export const others = [
  { id: 'mcsmanager', name: 'MCSManager', group: 'few' },
  { id: 'crafty', name: 'Crafty Controller', group: 'few' },
  { id: 'pufferpanel', name: 'PufferPanel', group: 'few' },
  { id: 'pterodactyl', name: 'Pterodactyl', group: 'many' },
  { id: 'pelican', name: 'Pelican', group: 'many' },
  { id: 'calagopus', name: 'Calagopus', group: 'many' },
] as const
export const groups = ['few', 'many'] as const
