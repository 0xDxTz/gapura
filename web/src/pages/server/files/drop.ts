import type { HTMLAttributes } from 'svelte/elements'

/** Spread on an element that stands for a folder, so that things can be dropped on it. */
export type DropTarget = Pick<HTMLAttributes<HTMLElement>, 'ondragover' | 'ondragleave' | 'ondrop'>
