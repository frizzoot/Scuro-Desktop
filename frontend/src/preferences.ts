import { pages, tabsOf, type Page } from './desktop.ts'

// Only display preferences belong here. Never persist host or inventory data.
export const defaults = {
  theme: 'system' as 'system' | 'light' | 'dark' | 'soft',
  night: 'dark' as 'dark' | 'soft', // what the button in the title bar goes back to
  compact: false,
  sidebar: true,
  hostPanel: true,
  glass: true,
  motion: true,
  homeRows: 5,
  byProject: false, // the groups in Machines
  readOnReturn: false,
  page: 'Home' as Page, // the last screen, and its tab
  tab: '',
}
export type Preferences = typeof defaults
const key = 'scuro.display.v1'

export function readPreferences(): Preferences {
  try {
    const saved = JSON.parse(localStorage.getItem(key) ?? 'null')
    const page = pages.find(p => p === saved?.page) ?? defaults.page
    if (saved) return {
      theme: ['light', 'dark', 'soft'].includes(saved.theme) ? saved.theme : 'system',
      night: saved.night === 'soft' ? 'soft' : 'dark',
      compact: saved.compact === true,
      sidebar: saved.sidebar !== false,
      hostPanel: saved.hostPanel !== false,
      glass: saved.glass !== false,
      motion: saved.motion !== false,
      homeRows: [3, 5, 10].includes(saved.homeRows) ? saved.homeRows : defaults.homeRows,
      byProject: saved.byProject === true,
      readOnReturn: saved.readOnReturn === true,
      page,
      tab: tabsOf(page).find(t => t === saved.tab) ?? '',
    }
  } catch { /* Storage can be unavailable in a webview. */ }
  return { ...defaults }
}

export function savePreferences(settings: Preferences) {
  try {
    localStorage.setItem(key, JSON.stringify(settings))
    return true
  } catch {
    return false
  }
}
