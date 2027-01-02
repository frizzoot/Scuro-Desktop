import { endName, inTerminal, pages, resources, routeKey, type Asked, type Machine, type Overview, type Page } from './desktop.ts'

// What a menu or Find can do with one machine. Go says which of these a machine
// has. The words are the same as in its details.
export type Command = 'open' | Exclude<Machine['actions'][number], 'boot' | 'embed'>
export const commands: Record<Command, string> = {
  open: 'Open Details', watch: 'Open Live View', terminal: 'Open Terminal', shell: 'Open Shell', console: 'Open Console', copy: 'Copy Files', logs: 'Open Logs',
  start: 'Start', stop: 'Stop', restart: 'Restart', pause: 'Pause', resume: 'Resume',
  'block-network': 'Block Network', 'restore-network': 'Restore Network',
  edit: 'Edit Policy', save: 'Save Policy', label: 'Edit Label', clone: 'Clone Machine', remove: 'Remove Machine',
}
// The shell of the built-in Workbench has its name, because the guides use it.
export const commandOf = (c: Command, m: Machine) => c === 'shell' && m.image === 'workbench' ? 'Open Workbench Shell' : commands[c]
// The icon of each, in the details of a machine and in the menu of its row.
export const icons = {
  open: 'Machines', watch: 'Live', terminal: 'Terminal', shell: 'Terminal', console: 'Console', copy: 'Transfer', logs: 'Logs',
  start: 'Start', stop: 'Stop', restart: 'Restart', pause: 'Pause', resume: 'Start',
  'block-network': 'Blocked', 'restore-network': 'Network',
  edit: 'Edit', save: 'Save', label: 'Label', clone: 'Clone', remove: 'Remove',
} as const satisfies Record<Command, string>
const groups: Command[][] = [['open', 'watch', 'terminal', 'shell', 'console', 'copy', 'logs'], ['start', 'resume', 'stop', 'restart', 'pause', 'block-network', 'restore-network'], ['edit', 'save', 'label', 'clone'], ['remove']]
export const menuOf = (m: Machine) => groups
  .map(group => group.filter(c => c === 'open' || (m.actions as string[]).includes(c)))
  .filter(group => group.length)
// The details of a machine show each action in its own place, also one that is
// not possible now. Start and Stop share a place, and so do Pause and Resume, and
// the two changes of the network. For
// an image without an SSH server, the shell has the place of the terminal. Live
// View is a tab there.
export function slots(m: Machine): Command[][] {
  const has = (c: Command) => (m.actions as string[]).includes(c)
  if (!m.actions.length) return []
  return [
    [...m.ssh === 'no' ? [] : ['terminal' as const], ...m.ssh === 'no' || has('shell') ? ['shell' as const] : [], ...has('console') ? ['console' as const] : [], 'copy', 'logs'],
    [has('stop') ? 'stop' : 'start', 'restart', has('resume') ? 'resume' : 'pause', has('restore-network') ? 'restore-network' : 'block-network'],
    ['edit', 'save', 'label', ...has('clone') ? ['clone' as const] : []], ['remove'],
  ]
}
// These wait while another change runs. The others change nothing by themselves.
export const waits = (c: Command) => c !== 'open' && c !== 'watch' && c !== 'copy' && c !== 'save' && !inTerminal(c)
export const asks = (c: Command): c is Asked => c === 'stop' || c === 'restart' || c === 'block-network'

export type Shortcut = 'create' | 'project' | 'file' | 'refresh' | 'activity' | 'host' | 'theme'
export type Goal =
  | { to: 'machine', name: string, command: Command }
  | { to: 'project', key: string }
  | { to: 'route', key: string }
  | { to: 'screen', page: Page, section: string }
  | { to: 'shortcut', name: Shortcut }

// One line of the list. Only the label and the detail are searched.
export interface Entry {
  id: string
  kind: 'Machine' | 'Project' | 'Route' | 'Screen' | 'Action'
  label: string
  detail: string
  goal: Goal
  tone?: string // the state of a machine
  late?: boolean // shown only for a search
  waits?: boolean // for the change that runs now
}

// The screens and their lists, with the names that the screens use.
const places: { label: string, page: Page, section: string }[] = [
  ...pages.map(page => ({ label: page, page, section: '' })),
  ...resources.map(r => ({ label: r.label, page: r.page, section: r.name })),
  { label: 'Network Activity', page: 'Network', section: 'Network Activity' },
  { label: 'Machine Rules', page: 'Access', section: 'Machine Rules' },
  { label: 'Host Checks', page: 'Host', section: 'Host Checks' },
  { label: 'Upgrades', page: 'Host', section: 'Upgrades' },
]

export function entries(data: Overview | undefined, shortcuts: { name: Shortcut, label: string, key?: string }[], pending: boolean): Entry[] {
  const machines = data?.machines ?? []
  const name = (m: Machine) => m.label || m.name
  const all: Entry[] = [
    ...machines.map((m): Entry => ({
      id: 'm ' + m.name, kind: 'Machine', label: name(m), detail: m.label && m.label !== m.name ? m.name : '', tone: m.state,
      goal: { to: 'machine', name: m.name, command: 'open' },
    })),
    ...(data?.projects?.list ?? []).map((p): Entry => ({ id: 'p ' + p.ref, kind: 'Project', label: p.name, detail: p.status, goal: { to: 'project', key: p.ref } })),
    ...shortcuts.map((s): Entry => ({ id: 'a ' + s.name, kind: 'Action', label: s.label, detail: s.key ?? '', goal: { to: 'shortcut', name: s.name } })),
    ...machines.flatMap(m => menuOf(m).flat().filter(c => c !== 'open').map((c): Entry => ({
      id: 'c ' + c + ' ' + m.name, kind: 'Action', label: commandOf(c, m), detail: name(m), late: true, waits: pending && waits(c),
      goal: { to: 'machine', name: m.name, command: c },
    }))),
    ...places.map((s, i): Entry => ({
      id: 's ' + s.page + ' ' + s.section, kind: 'Screen', label: s.label, detail: s.section ? s.page : String(i + 1), late: !!s.section,
      goal: { to: 'screen', page: s.page, section: s.section },
    })),
    ...(data?.inventory?.routes ?? []).map((r): Entry => ({
      id: 'r ' + routeKey(r), kind: 'Route', label: endName(r.from) + ' to ' + endName(r.to) + ':' + r.port, detail: r.status, late: true,
      goal: { to: 'route', key: routeKey(r) },
    })),
  ]
  // Scuro can list a hostname or a route twice. A list on screen needs its own ID for each row.
  const seen = new Map<string, number>()
  for (const e of all) {
    const n = seen.get(e.id) ?? 0
    seen.set(e.id, n + 1)
    if (n) e.id += ' #' + n
  }
  return all
}

// Every word must occur. A label that starts with the search comes first, then
// one with a word that starts with it. The order of the entries decides the rest.
export function search(all: Entry[], query: string): Entry[] {
  const text = query.trim().toLowerCase().replace(/\s+/g, ' ')
  if (!text) return all.filter(e => !e.late)
  const words = text.split(' ')
  const starts = (s: string, word: string) => s.startsWith(word) || s.split(/[\s.:_-]+/).some(part => part.startsWith(word))
  const rank = (e: Entry) => {
    const label = e.label.toLowerCase(), detail = e.detail.toLowerCase(), both = label + ' ' + detail
    if (!words.every(w => both.includes(w))) return -1
    return label === text ? 0 : label.startsWith(text) || both.startsWith(text) ? 1 : words.every(w => starts(both, w)) ? 2 : 3
  }
  return all.map(e => ({ e, r: rank(e) })).filter(x => x.r >= 0).sort((a, b) => a.r - b.r).map(x => x.e)
}

// Machines in the order of their projects. One that is a member of several is
// in each of them.
export interface Group { key: string, label: string, status: string, rows: Machine[] }
export function byProject(rows: Machine[], data: Overview): Group[] {
  const list = [...data.projects?.list ?? []].sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' }))
  const seen = new Set<Machine>()
  const found = list.map(p => {
    const names = new Set(p.members.filter(m => m.kind === 'vm').map(m => m.name))
    const members = rows.filter(m => names.has(m.name))
    for (const m of members) seen.add(m)
    return { key: p.ref, label: p.name, status: p.status, rows: members }
  })
  const rest = rows.filter(m => !seen.has(m))
  // With an unreadable project, Desktop cannot say that a machine has none.
  const known = !!data.projects && !data.projects.issues.length && list.every(p => p.status !== 'Invalid')
  return [...found, { key: '', label: known ? 'No Project' : 'No Known Project', status: '', rows: rest }].filter(g => g.rows.length)
}
