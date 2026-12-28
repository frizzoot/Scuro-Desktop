import { listed, resources, summary, type Overview, type Page } from './desktop.ts'

// A list that the read did not return, or returned only in part.
export interface Section { label: string, page: Page, tab: string, scope: string }
export interface Gap { reason: string, sections: Section[] }
export interface ReadStatus {
  state: 'complete' | 'partial' | 'failed'
  cause: string // why the read failed as a whole, or empty
  gaps: Gap[] // sections with the same reason are together
}

// A reason can contain a list of files. The screen of the section shows it all.
function brief(text: string) {
  const all = [...text.trim()]
  return all.length > 300 ? all.slice(0, 299).join('').trimEnd() + '…' : all.join('')
}

const failed = (cause: string): ReadStatus => ({ state: 'failed', cause: brief(cause), gaps: [] })

// What the latest read returned. This says nothing about the health of the
// host: a complete read can report failed checks and blocked routes.
export function classify(data: Overview | undefined, failure: string): ReadStatus {
  if (failure || !data) return failed(failure || 'Desktop has not read this host.')
  if (data.targetError) return failed(data.targetError.message)
  if (!data.version) return failed(data.machineError || 'Scuro did not return its version.')
  if (!data.machines && !data.inventory && !data.doctor && !data.projects) {
    return failed(data.machineError || 'Scuro did not return a usable reply.')
  }

  const gaps: Gap[] = []
  function add(reason: string, label: string, page: Page, tab = '', scope = '') {
    reason = brief(reason) || 'Scuro did not return this list.'
    const section = { label, page, tab, scope }
    const same = gaps.find(g => g.reason === reason)
    if (same) same.sections.push(section)
    else gaps.push({ reason, sections: [section] })
  }
  if (!data.machines) add(data.machineError, 'Machines', 'Machines')
  if (!data.inventory) add(data.inventoryError, 'Inventory', 'Home')
  else for (const r of resources) {
    if (listed(data, r.name)) continue
    const row = summary(data, r.name)
    add(row?.problem || (data.inventory[r.key] ? 'Scuro could not confirm the total.' : ''), r.label, r.page, r.name, row?.scope)
  }
  if (!data.projects) add(data.projectError, 'Projects', 'Home')
  else if (data.projects.issues.length) {
    const [first, ...more] = data.projects.issues
    add(first + (more.length ? ' (' + more.length + ' more on Home)' : ''), 'Projects', 'Home')
  }
  if (!data.doctor) add(data.hostError, 'Host Checks', 'Host')
  if (!data.upgrades) add(data.upgradeError, 'Upgrades', 'Host', 'Upgrades')
  if (data.controlError) add(data.controlError, 'Block and Pause', 'Home')
  if (data.controls?.problem) add(data.controls.problem, 'Block and Pause', 'Home')
  return { state: gaps.length ? 'partial' : 'complete', cause: '', gaps }
}
