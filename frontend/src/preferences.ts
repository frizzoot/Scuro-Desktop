import { pages, tabsOf, type Page } from './desktop.ts'

export const homeSections = ['machines', 'projects', 'routes', 'activity'] as const
export type HomeSection = typeof homeSections[number]

export const hideableHomeSections = ['projects', 'routes', 'activity'] as const
export type HideableHomeSection = typeof hideableHomeSections[number]

export const machineSections = ['machine', 'resources', 'access'] as const
export type MachineSection = typeof machineSections[number]

export const collapsibleSections = [...homeSections, ...machineSections] as const
export type CollapsibleSection = typeof collapsibleSections[number]

export type SectionFlags<K extends string> = Partial<Record<K, boolean>>
export type NamedPreset = 'overview' | 'focus' | 'compact'
export type LayoutPreset = NamedPreset | 'custom'

export const homeSectionLabels: Record<HomeSection, string> = {
  machines: 'Machines',
  projects: 'Projects',
  routes: 'Connections',
  activity: 'Network Activity',
}

// Only display preferences belong here. Never persist host or inventory data.
export type Preferences = {
  theme: 'system' | 'light' | 'dark' | 'soft'
  night: 'dark' | 'soft' // what the button in the title bar goes back to
  compact: boolean
  sidebar: boolean
  hostPanel: boolean
  glass: boolean
  motion: boolean
  homeRows: number
  byProject: boolean // the groups in Machines
  readOnReturn: boolean
  page: Page // the last screen, and its tab
  tab: string
  collapsed: SectionFlags<CollapsibleSection>
  hidden: SectionFlags<HideableHomeSection>
  homeOrder: HomeSection[]
}

export function defaultPreferences(): Preferences {
  return {
    theme: 'system',
    night: 'dark',
    compact: false,
    sidebar: true,
    hostPanel: true,
    glass: true,
    motion: true,
    homeRows: 5,
    byProject: false,
    readOnReturn: false,
    page: 'Home',
    tab: '',
    collapsed: {},
    hidden: {},
    homeOrder: [...homeSections],
  }
}

export const defaults: Preferences = defaultPreferences()
const key = 'scuro.display.v1'

function readFlags<K extends string>(raw: unknown, allowed: readonly K[]): SectionFlags<K> {
  const out: SectionFlags<K> = {}
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return out
  const record = raw as Record<string, unknown>
  for (const id of allowed) {
    if (Object.prototype.hasOwnProperty.call(record, id) && record[id] === true) out[id] = true
  }
  return out
}

export function withFlag<K extends string>(flags: SectionFlags<K>, id: K, on: boolean): SectionFlags<K> {
  const next: SectionFlags<K> = { ...flags }
  if (on) next[id] = true
  else delete next[id]
  return next
}

export function normalizeHomeOrder(raw: unknown): HomeSection[] {
  const out: HomeSection[] = []
  if (Array.isArray(raw)) {
    for (const item of raw) {
      if (typeof item === 'string' && (homeSections as readonly string[]).includes(item) && !out.includes(item as HomeSection)) {
        out.push(item as HomeSection)
      }
    }
  }
  for (const id of homeSections) {
    if (!out.includes(id)) out.push(id)
  }
  return out
}

export function moveHomeSection(order: readonly HomeSection[], id: HomeSection, delta: -1 | 1): HomeSection[] {
  const list = normalizeHomeOrder(order)
  const i = list.indexOf(id)
  const j = i + delta
  if (i < 0 || j < 0 || j >= list.length) return list
  const next = [...list]
  next[i] = list[j]
  next[j] = list[i]
  return next
}

const presets: Record<NamedPreset, {
  compact: boolean
  homeOrder: readonly HomeSection[]
  hidden: SectionFlags<HideableHomeSection>
  homeCollapsed: SectionFlags<HomeSection>
}> = {
  overview: {
    compact: false,
    homeOrder: homeSections,
    hidden: {},
    homeCollapsed: {},
  },
  focus: {
    compact: false,
    homeOrder: homeSections,
    hidden: { projects: true, routes: true, activity: true },
    homeCollapsed: {},
  },
  compact: {
    compact: true,
    homeOrder: homeSections,
    hidden: {},
    homeCollapsed: { projects: true, routes: true, activity: true },
  },
}

function sameOrder(a: readonly HomeSection[], b: readonly HomeSection[]): boolean {
  return a.length === b.length && a.every((id, i) => id === b[i])
}

export function detectPreset(settings: Preferences): LayoutPreset {
  const order = normalizeHomeOrder(settings.homeOrder)
  for (const name of ['overview', 'focus', 'compact'] as const) {
    const spec = presets[name]
    if (settings.compact !== spec.compact) continue
    if (!sameOrder(order, spec.homeOrder)) continue
    if (hideableHomeSections.some(id => Boolean(settings.hidden?.[id]) !== Boolean(spec.hidden[id]))) continue
    if (homeSections.some(id => Boolean(settings.collapsed?.[id]) !== Boolean(spec.homeCollapsed[id]))) continue
    return name
  }
  return 'custom'
}

export function applyPreset(settings: Preferences, preset: NamedPreset): Preferences {
  const spec = presets[preset]
  let collapsed: SectionFlags<CollapsibleSection> = { ...settings.collapsed }
  for (const id of homeSections) {
    collapsed = withFlag(collapsed, id, Boolean(spec.homeCollapsed[id]))
  }
  return {
    ...settings,
    compact: spec.compact,
    homeOrder: [...spec.homeOrder],
    hidden: { ...spec.hidden },
    collapsed,
  }
}

export function normalizePreferences(raw: unknown): Preferences {
  const base = defaultPreferences()
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return base
  const saved = raw as Record<string, unknown>
  const page = pages.find(p => p === saved.page) ?? base.page
  return {
    theme: saved.theme === 'light' || saved.theme === 'dark' || saved.theme === 'soft' ? saved.theme : 'system',
    night: saved.night === 'soft' ? 'soft' : 'dark',
    compact: saved.compact === true,
    sidebar: saved.sidebar !== false,
    hostPanel: saved.hostPanel !== false,
    glass: saved.glass !== false,
    motion: saved.motion !== false,
    homeRows: saved.homeRows === 3 || saved.homeRows === 5 || saved.homeRows === 10 ? saved.homeRows : base.homeRows,
    byProject: saved.byProject === true,
    readOnReturn: saved.readOnReturn === true,
    page,
    tab: tabsOf(page).find(t => t === saved.tab) ?? '',
    collapsed: readFlags(saved.collapsed, collapsibleSections),
    hidden: readFlags(saved.hidden, hideableHomeSections),
    homeOrder: normalizeHomeOrder(saved.homeOrder),
  }
}

export function samePreferences(a: Preferences, b: Preferences): boolean {
  if (
    a.theme !== b.theme ||
    a.night !== b.night ||
    a.compact !== b.compact ||
    a.sidebar !== b.sidebar ||
    a.hostPanel !== b.hostPanel ||
    a.glass !== b.glass ||
    a.motion !== b.motion ||
    a.homeRows !== b.homeRows ||
    a.byProject !== b.byProject ||
    a.readOnReturn !== b.readOnReturn ||
    a.page !== b.page ||
    a.tab !== b.tab
  ) return false
  for (const id of collapsibleSections) {
    if (Boolean(a.collapsed?.[id]) !== Boolean(b.collapsed?.[id])) return false
  }
  for (const id of hideableHomeSections) {
    if (Boolean(a.hidden?.[id]) !== Boolean(b.hidden?.[id])) return false
  }
  return sameOrder(normalizeHomeOrder(a.homeOrder), normalizeHomeOrder(b.homeOrder))
}

export function readPreferences(): Preferences {
  try {
    return normalizePreferences(JSON.parse(localStorage.getItem(key) ?? 'null'))
  } catch { /* Storage can be unavailable in a webview. */ }
  return defaultPreferences()
}

export function savePreferences(settings: Preferences) {
  try {
    localStorage.setItem(key, JSON.stringify(settings))
    return true
  } catch {
    return false
  }
}
