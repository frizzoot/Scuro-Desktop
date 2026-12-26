import { listed, peerOf, routeKey, summary, type Machine, type Overview, type Peer, type Project, type ProjectRule, type Route } from './desktop.ts'

// What the lists of one snapshot say about each other. It is built once for
// each read and asks the host nothing. Hostnames join the lists, never labels.
export interface Relations {
  machine: (name: string) => Machine | undefined
  end: (route: Route, side: 'from' | 'to') => Machine | undefined
  projects: (m: Machine) => Related<Project>
  routes: (m: Machine) => Related<Route>
  peer: (route: Route) => Peer | undefined
  peerRoutes: (p: Peer) => Related<Route>
  blocked: (rule: ProjectRule, project: Project) => Route | undefined
}
// Without rows the list is not known. A problem means that rows can be missing.
export interface Related<T> { rows?: T[], problem: string }

const unread = 'Scuro did not return this list.'
const add = <T>(groups: Map<string, T[]>, key: string, item: T) => {
  const list = groups.get(key)
  if (!list) groups.set(key, [item])
  else if (list.at(-1) !== item) list.push(item) // one item can name a machine twice
}

export function relate(data: Overview): Relations {
  // Go gives a reference only to a valid hostname that is listed once. In a
  // route, "host" is the host itself.
  const machines = new Map<string, Machine | undefined>()
  for (const m of data.machines ?? []) machines.set(m.name, m.ref && m.name !== 'host' && !machines.has(m.name) ? m : undefined)
  const machine = (name: string) => machines.get(name)

  const projects = new Map<string, Project[]>()
  for (const p of data.projects?.list ?? [])
    for (const m of p.members) if (m.kind === 'vm') add(projects, m.name, p)

  // Scuro does not say who an unavailable end is. A machine with that name in
  // another list is no answer.
  const end = (r: Route, side: 'from' | 'to') => r.unavailable === side ? undefined : machine(r[side])
  const routes = new Map<string, Route[]>()
  const keys = new Map<string, Route | undefined>()
  const remote = new Map<string, Route[]>()
  for (const r of data.inventory?.routes ?? []) {
    const key = routeKey(r)
    keys.set(key, keys.has(key) ? undefined : r)
    if (peerOf(r)) add(remote, peerOf(r), r)
    for (const side of ['from', 'to'] as const) if (r.unavailable !== side) add(routes, r[side], r)
  }

  const invalid = data.projects?.list.filter(p => p.status === 'Invalid').length ?? 0
  const projectProblem = !data.projects ? data.projectError || unread : [
    ...data.projects.issues,
    ...invalid ? [invalid === 1 ? 'Scuro cannot read one project, so its members are not known.' : `Scuro cannot read ${invalid} projects, so their members are not known.`] : [],
  ].join(' ')
  const routeProblem = listed(data, 'Routes') ? '' : summary(data, 'Routes')?.problem || data.inventoryError || (data.inventory?.routes ? 'Scuro could not confirm the total.' : unread)
  const related = <T>(m: Machine, known: unknown, groups: Map<string, T[]>, problem: string): Related<T> =>
    machine(m.name) !== m ? { problem: 'Desktop cannot identify this machine by its hostname.' }
    : { rows: known ? groups.get(m.name) ?? [] : undefined, problem }

  return {
    machine, end,
    projects: m => related(m, data.projects, projects, projectProblem),
    routes: m => related(m, data.inventory?.routes, routes, routeProblem),
    peer: r => data.inventory?.peers?.find(p => p.name === peerOf(r)),
    peerRoutes: p => ({ rows: data.inventory?.routes ? remote.get(p.name) ?? [] : undefined, problem: routeProblem }),
    // The route behind a rule, if both reads found the same problem. Network
    // then has the same words for it. A policy file has no route there.
    blocked(rule, project) {
      if (rule.check !== 'route' || rule.found !== 'Blocked') return
      if (project.members.some(m => m.kind === 'file' && (m.name === rule.from || m.name === rule.to))) return
      const route = keys.get(routeKey(rule))
      return route?.status === 'Blocked' ? route : undefined
    },
  }
}
