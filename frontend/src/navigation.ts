import { endName, listed, routeKey, storageName, type Forward, type Machine, type Overview, type Peer, type Project, type Route, type StorageKind } from './desktop.ts'

// One dialog of read-only details. It holds keys, never the objects of a
// reply, and nothing of a form, a review or an SSH check.
export interface Frame {
  id: number
  kind: 'machine' | 'project' | 'route' | 'peer' | 'forward' | StorageKind
  key: string // the hostname, the reference, or the route key
  ref: string // the boot or definition of a machine that was on screen
  label: string
  left: boolean // the user followed a link from here
  focus: string // the link, by its data-focus
  scroll: number
  view: Record<string, boolean> // the lists that the user expanded or closed
}

export const depth = 8

// What each dialog of details needs to take part in the trail.
export interface Trail {
  frame: Frame
  parent?: Frame
  note: string // why the user is here instead of at another item
  back: () => void
  close: (id: number) => void
}

export const machineFrame = (m: Machine) => ({ kind: 'machine' as const, key: m.name, ref: m.ref, label: m.label || m.name })
export const projectFrame = (p: Project) => ({ kind: 'project' as const, key: p.ref, ref: '', label: 'Project ' + p.name })
export const routeFrame = (r: Route) => ({ kind: 'route' as const, key: routeKey(r), ref: '', label: endName(r.from) + ' to ' + endName(r.to) })
export const storageFrame = (kind: StorageKind, x: { ref: string, name: string }) => ({ kind, key: x.ref, ref: '', label: storageName(kind, x.name).replace(/^./, first => first.toUpperCase()) })
export const peerFrame = (p: Peer) => ({ kind: 'peer' as const, key: p.ref, ref: '', label: 'Paired host ' + p.name })
export const forwardFrame = (f: Forward) => ({ kind: 'forward' as const, key: f.ref, ref: '', label: 'Forward to ' + f.vm + ':' + f.port })
export type Item = Pick<Frame, 'kind' | 'key' | 'ref' | 'label'>

// Open an item from the last frame. An item that is in the trail already is
// a return to it, so a cycle does not grow. The oldest frames go first.
export function enter(trail: Frame[], item: Item, id: number, from: Partial<Frame> = {}): Frame[] {
  const at = trail.findIndex(f => f.kind === item.kind && f.key === item.key)
  if (at >= 0) return [...trail.slice(0, at), { ...trail[at], ...item }]
  const parents = trail.map((f, i) => i === trail.length - 1 ? { ...f, ...from, left: true } : f)
  return [...parents, { ...item, id, left: false, focus: '', scroll: 0, view: {} }].slice(-depth)
}

// A start or a stop from Desktop gives a machine another reference. A step that
// shows it is still valid, because the user asked for the change.
export function follow(trail: Frame[], own: Machine, machines: Machine[] | null) {
  const now = machines?.filter(m => m.name === own.name) ?? []
  if (now.length !== 1) return trail
  return trail.map(f => f.kind === 'machine' && f.key === own.name && f.ref === own.ref ? { ...f, ref: now[0].ref } : f)
}

// A new label also names the steps that show the same machine.
export function relabel(trail: Frame[], machines: Machine[] | null) {
  return trail.map(f => {
    const now = f.kind === 'machine' && f.ref && machines?.find(m => m.name === f.key && m.ref === f.ref)
    return now ? { ...f, label: machineFrame(now).label } : f
  })
}

// A new name from Desktop gives a project another reference.
export function renamed(trail: Frame[], ref: string, now: Project) {
  return trail.map(f => f.kind === 'project' && f.key === ref ? { ...f, ...projectFrame(now) } : f)
}

// Why an item is not in the latest snapshot, or empty if it is. A return
// needs the same boot of a machine. A list that is missing or incomplete does
// not prove that something is gone.
export function lost(frame: Item, data: Overview | undefined, returning: boolean): string {
  const unread = frame.label + ' cannot be shown, because the last read did not return its list.'
  const missing = (complete: unknown, gone: string) => complete ? frame.label + gone : frame.label + ' is not in the last list, which is incomplete.'
  const several = frame.label + ' cannot be shown, because the last list has more than one entry for it.'
  if (!data) return unread
  switch (frame.kind) {
    case 'machine': {
      const same = data.machines?.filter(m => m.name === frame.key)
      if (!same) return unread
      if (!same.length) return frame.label + ' is no longer listed on this host.'
      if (!returning) return ''
      if (same.length > 1) return several
      if (!frame.ref) return frame.label + ' cannot be shown, because Desktop cannot confirm that it is the same machine.'
      return same[0].ref === frame.ref ? '' : frame.label + ' restarted or was replaced. Select it again to see its current details.'
    }
    case 'project': {
      if (!data.projects) return unread
      const count = data.projects.list.filter(p => p.ref === frame.key).length
      return count === 1 ? '' : count ? several : missing(!data.projects.issues.length, ' is no longer listed.')
    }
    case 'route': {
      const routes = data.inventory?.routes
      if (!routes) return unread
      const count = routes.filter(r => routeKey(r) === frame.key).length
      return count === 1 || (count && !returning) ? '' : count ? several : missing(listed(data, 'Routes'), ' is no longer listed as a route.')
    }
    default: {
      const [name, key] = ({ vault: ['Vaults', 'vaults'], disk: ['Disks', 'disks'], image: ['Images', 'images'], peer: ['Peers', 'peers'], forward: ['Forwards', 'forwards'] } as const)[frame.kind]
      const list: { ref: string }[] | null | undefined = data.inventory?.[key]
      if (!list) return unread
      return list.some(x => x.ref === frame.key) ? '' : missing(listed(data, name), ' is no longer listed, or another one replaced it.')
    }
  }
}

// The nearest item that can be shown, and why a later one cannot. The last
// frame is a return unless it is on screen already.
export function nearest(trail: Frame[], data: Overview | undefined, shown = false) {
  let note = ''
  for (let end = trail.length; end; end--) {
    const reason = lost(trail[end - 1], data, !shown || end < trail.length)
    if (!reason) return { trail: trail.slice(0, end), note }
    note ||= reason
  }
  return { trail: [], note }
}

// Find the one control with this key. A key that fits several is no answer.
export function control(root: Element, key: string) {
  if (!key) return undefined
  const found = [...root.querySelectorAll<HTMLElement>('[data-focus]')].filter(el => el.dataset.focus === key)
  return found.length === 1 ? found[0] : undefined
}

// Put the user back at a control, without a jump of the list around it. Its
// section takes the focus if the control is gone or is no longer the only one.
export function land(root: HTMLElement, key: string, scroll: number, fallback: HTMLElement) {
  root.scrollTop = scroll
  const section = [...root.querySelectorAll<HTMLElement>('[data-section]')].find(el => el.dataset.section === key.split(' ')[0])
  const target = control(root, key) ?? section ?? fallback
  if (target.tabIndex < 0) target.tabIndex = -1 // a heading can take the focus only now
  target.focus({ preventScroll: true })
  if (target === root) return
  const box = target.getBoundingClientRect(), view = root.getBoundingClientRect()
  if (box.bottom <= view.top || box.top >= view.bottom) target.scrollIntoView({ block: 'nearest' })
}
