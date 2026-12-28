import type { Component } from 'svelte'

/** Any icon of @lucide/svelte: import Play from '@lucide/svelte/icons/play' */
export type Icon = Component<{ size?: number | string; strokeWidth?: number | string }>
