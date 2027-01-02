import { systemOf } from './terminal'

export const system = systemOf(navigator.userAgent)
export const mac = system === 'mac'

// The shortcuts of Desktop use Command on a Mac. There, Ctrl moves the cursor in a text field.
export const commandKey = (e: KeyboardEvent) => mac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey
export const shown = (key: string) => mac ? '⌘' + key : 'Ctrl+' + key
export const spoken = (key: string) => (mac ? 'Meta+' : 'Control+') + key // for aria-keyshortcuts
