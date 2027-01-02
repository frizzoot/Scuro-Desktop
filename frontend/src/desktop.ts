import type { Attempt } from './activity'

// Wails writes to the clipboard on each system, and reads it. A webview can refuse it.
interface Clipboard { ClipboardSetText(text: string): Promise<boolean>, ClipboardGetText(): Promise<string> }
const clipboard = () => (window as Window & { runtime?: Clipboard }).runtime
export const toClipboard = async (text: string): Promise<boolean> => clipboard()?.ClipboardSetText(text).catch(() => false) ?? false
export const fromClipboard = async (): Promise<string> => clipboard()?.ClipboardGetText().catch(() => '') ?? ''

export const pages = ['Home', 'Machines', 'Network', 'Assets', 'Access', 'Host', 'Settings'] as const
export type Page = typeof pages[number]
export type Navigate = (page: Page, section?: string) => void
export type Action = 'start' | 'stop' | 'restart' | 'pause' | 'resume' | 'block-network' | 'restore-network'

export interface Machine {
  // Names this boot or saved definition for a request. Empty if unavailable.
  ref: string
  actions: (Action | 'terminal' | 'shell' | 'console' | 'logs' | 'boot' | 'copy' | 'edit' | 'save' | 'label' | 'clone' | 'remove' | 'watch' | 'embed')[]
  name: string
  label: string
  state: 'running' | 'stopped' | 'paused' | 'unknown'
  image: string
  programs?: string // the processor of its programs, if the machine translates them
  ssh?: Server // empty if the image is not in the list
  kernel: string
  health: string
  channel: string
  tpm: string
  host_ports: number[] | null
  network_blocks?: string[] | null // what cuts its network off: host, user or vm
  stats: { cpu_percent: number, mem_used_mib: number, mem_total_mib: number } | null
  spec: { vcpus: number, memory_mib: number, scratch_mib: number, vault_mib: number, egress: number, routes: number } | null
}

interface Finding {
  level: 'ok' | 'warning' | 'error'
  group: string
  message: string
  hint: string
}

// If an image has an SSH server. Only the image of Debian declares one, and the
// built-in images without one are known. Nobody can tell for another image.
export type Server = 'yes' | 'no' | 'unknown' | ''

interface Storage {
  ref: string // empty if Desktop cannot identify the row
  keep: string // why Desktop cannot delete it, or empty
  name: string
}
export interface Vault extends Storage { in_use: boolean, owner_uid: number | null, mib: number, mode: string, busy: boolean, error: string }
export interface Disk extends Storage { in_use: boolean, owner_uid: number | null, image: string, bytes: number, unreadable: boolean, ephemeral: boolean, created: number }
export interface Image extends Storage {
  tier: string, release: number, error: string,
  owner: string, // the user who signed it, or empty
  stored_bytes: number, // 0 if Scuro did not report it
  programs?: string, // the processor of its programs, if it is not the one of the host
  // What its machine must have.
  boot?: string, needs_vault?: boolean, needs_scratch?: boolean, needs_sources?: string[] | null, needs_login?: boolean,
  ssh?: Server,
  ends?: boolean, // its machine makes one web request and powers off
}
export type StorageKind = 'vault' | 'disk' | 'image'
// An image has a name of its own. A vault or a disk has the name of its machine.
export const storageName = (kind: StorageKind, name: string) => kind + (kind === 'image' ? ' ' : ' of ') + name

export const vaultState = (v: Vault) => v.error ? 'Error' : v.busy ? 'Busy' : v.in_use ? 'Attached' : 'Detached'
export const diskState = (d: Disk) => d.unreadable ? 'Unreadable' : d.in_use ? 'Attached' : 'Detached'
export const imageState = (x: Image) => x.error ? 'Error' : 'Usable'

export function stateTone(value: string | number) {
  if (['Allowed','Open','Valid','Usable','Attached','Active'].includes(String(value))) return 'ok'
  if (['Error','Unreadable','Invalid','Blocked','Failed'].includes(String(value))) return 'error'
  if (['Unavailable','Waiting','Busy'].includes(String(value))) return 'warning'
  return ''
}

export interface Route {
  from: string
  to: string
  port: number
  status: string
  note: string
  fix: string // Scuro's words for a change to the policy of fix_vm
  fix_vm: string
  unavailable: '' | 'from' | 'to'
}
export const routeKey = (r: Pick<Route, 'from' | 'to' | 'port'>) => r.from + ' ' + r.to + ' ' + r.port
export const endName = (name: string) => name === 'host' ? 'This Host' : name
// The paired host of a route. A policy names a caller there as HOST/MACHINE and
// a target as MACHINE.HOST.
export const peerOf = (r: Route) => r.status !== 'Remote' ? '' : r.from.includes('/') ? r.from.split('/')[0] : r.to.split('.')[1] ?? ''
// Short lists start with the rows that can need a change.
const first = <T>(rows: T[], order: string[], status: (row: T) => string) => {
  const rank = (row: T) => (order.indexOf(status(row)) + order.length + 1) % (order.length + 1)
  return [...rows].sort((a, b) => rank(a) - rank(b))
}
export const byAttention = (routes: Route[]) => first(routes, ['Blocked', 'Unavailable', 'Waiting'], r => r.status)

export interface Inventory {
  host: string
  user: string
  summary: { resource: string, complete: boolean, scope: string, problem: string }[]
  routes: Route[] | null
  host_access: { vm: string, kind: string, target: string, open: boolean | null, covered_by: string[] | null }[] | null
  forwards: Forward[] | null
  images: Image[] | null
  kernels: { kind: string, version: string, release: number, error: string }[] | null
  vaults: Vault[] | null
  disks: Disk[] | null
  policies: Policy[] | null
  gpus: Gpu[] | null
  limits?: { vcpu_limit: number, memory_mib_limit: number, vcpus_allocated: number, memory_mib_allocated: number } | null
  peers: Peer[] | null
}
// Another Scuro host that this one trusts. Without an address, only the other
// host can connect.
export interface Peer { ref: string, name: string, address: string, fingerprint: string, paired: number }
// The answer to a check that changes nothing.
export interface Check { ok: boolean, message: string, parts?: CheckPart[] | null }
export interface CheckPart { name: string, state: 'passed' | 'failed' | '', value: string, detail: string[] | null }
// A listener on this host that leads to a port in a machine. Without a key,
// every program on the host can use it.
export interface Forward { ref: string, vm: string, port: string, state: string, listen: string,
  needs_key: boolean | null } // null if Scuro did not say
// Scuro gives the words of systemd.
export const forwardState = (f: Forward) => f.state === 'active/running' ? 'Active' : sentence(f.state) || 'Unknown'
// The ports that a new forward can lead to. SSH has a terminal of its own.
export const forwardPorts = (m?: Machine) => m?.ref && m.state === 'running' ? (m.host_ports ?? []).filter(p => p !== 22) : []
export interface Policy { ref: string, name: string, file: string, valid: boolean | null, problems: string[] | null }
export interface Gpu { addr: string, id: string, driver: string, state: string }

// A project lists the routes that its members' policies should allow.
export interface ProjectMember { name: string, kind: string, file: string, problem: string }
export interface ProjectRule { check: string, from: string, to: string, port: number, listed: boolean, found: string, result: string, note: string }
export interface Project {
  ref: string
  name: string
  status: 'Pass' | 'Fail' | 'Incomplete' | 'Invalid' | 'Unknown'
  reason: string
  problem: string
  members: ProjectMember[]
  routes: number
  checks: ProjectRule[]
}

// A change of a project that needs a review.
export type ProjectAction = 'add' | 'remove' | 'connect' | 'disconnect' | 'accept' | 'delete'
export interface ProjectRequest {
  action: ProjectAction
  ref: string // the project
  machine: string // for add: the reference of the machine
  member: string // for remove
  from: string // for connect and disconnect
  to: string
  port: number
}

// What a change does. Without a token there is nothing to change.
export interface ProjectReview {
  error: string
  token: string
  action: ProjectAction
  project: string
  member: string
  from: string
  to: string
  port: number
  listed: Edit[] | null // in the list of the project
  policies: { member: string, file: string, when: 'now' | 'next_start' | 'file', changes: Edit[] | null, saved: Edit[] | null }[] | null
  blocked: string[] | null
  stays: string[] | null // access that the policies still give
  unknown: string[] | null
  also: string[] | null // other projects with this member
  machines: string[] | null // for a deletion: what stays
  files: string[] | null
  more_files: boolean
  folder: boolean // it goes too
}

// The rule of Scuro for the name of a project.
export const validName = (name: string) => /^[a-z]([a-z0-9-]{0,61}[a-z0-9])?$/.test(name)

export function projectTone(status: string) {
  if (status === 'Pass') return 'ok'
  return status === 'Fail' || status === 'Invalid' ? 'error' : 'warning'
}

export const projectsByAttention = (projects: Project[]) => first(projects, ['Fail', 'Invalid', 'Incomplete', 'Unknown', 'Pass'], p => p.status)

export function projectSummary(p: Project) {
  const failed = p.checks.filter(c => c.result === 'Fail').length
  switch (p.status) {
    case 'Pass': return p.checks.length === 1 ? '1 rule passed' : p.checks.length + ' rules passed'
    case 'Fail': return failed + ' of ' + (p.checks.length === 1 ? '1 rule' : p.checks.length + ' rules') + ' failed'
    case 'Invalid': return p.problem || 'Scuro cannot read this project'
  }
  switch (p.reason) {
    case 'no_members': return 'No members'
    case 'policies_changing': return 'The policies changed during the check'
    case 'policy_unreadable': return 'A policy cannot be read'
  }
  return 'Not all rules were checked'
}

// Why a rule has its result, or empty when nothing needs saying.
export function ruleDetail(c: ProjectRule) {
  if (c.check === 'host_exec') {
    if (c.found === 'Unknown') return 'The policy cannot be read.'
    if (c.result !== 'Fail') return ''
    return c.listed ? 'The project lists host commands, but the policy does not allow them.' : 'The policy allows host commands, but the project does not list them.'
  }
  switch (c.found) {
    case 'Blocked': return c.note || 'The policies do not agree.'
    case 'None': return 'The policies do not allow this route.'
    case 'Unknown': return 'A policy cannot be read.'
  }
  if (!c.listed) return 'The project does not list this route.'
  if (c.found === 'Outside') return 'The other end is not a member. Only the policy of the member was checked.'
  if (c.found === 'Remote') return 'The other end is on a paired host. Its policy was not checked.'
  return ''
}

// One component of Scuro on the host, next to the one that would replace it.
export interface Upgrade {
  component: string // programs, kernel, images, gpu or machines
  name: string // the hostname of a machine
  state: 'current' | 'outdated' | 'unknown'
  installed: string
  available: string
  reason: string
  action: string
  waits_for: string[] | null // machines that must stop first
  needs_restart: boolean // the machine runs, and the upgrade does not stop it
  command: string
  note: string
  ready?: boolean // the upgrade can do it now
  rebuild?: Rebuild | null // an image that the isolated builder of Scuro can build again
}

// What Scuro says about a new build of an image, and what it changes.
export interface Rebuild {
  state: 'rebuildable' | 'needs_review' | 'blocked'
  recipe: string
  problems: string[] | null
  review: string
  snapshot: string // the package archive, such as 20261227T000000Z
  newer_snapshot: string
  new_packages: boolean
  signer: string
  changes: {
    kernel: { installed: string, new: string, changes: boolean }
    agent_changes: boolean
    debian: string
    programs?: string // as in Image
    packages: string[] | null
    packages_known: boolean // added and removed are complete
    added: string[] | null
    removed: string[] | null
    builder: { vcpus: number, memory_mib: number, vault_mib: number, reads: string[] | null }
  } | null // without a recipe
  used_by: string[] | null
}
export interface RebuildReview {
  error: string
  token: string
  image: Upgrade
  key_status: BuildKeyStatus | null
  shortfall: string[]
  warning: string
  old_services: boolean // the services of Scuro must start again first
  can_run: boolean
  command: string
}

// The day of a package archive, which is the same in every time zone.
export function archiveDate(snapshot: string) {
  const at = /^(\d{4})(\d\d)(\d\d)T/.exec(snapshot)
  return at ? new Date(Date.UTC(+at[1], +at[2] - 1, +at[3])).toLocaleDateString(undefined, { dateStyle: 'medium', timeZone: 'UTC' }) : snapshot
}

// The image as Scuro can build it again, if there is a reason for that and a
// recipe to compare.
export const renewable = (data: Overview | undefined, image: string) =>
  data?.upgrades?.items.find(u => u.component === 'images' && u.name === image && u.rebuild?.changes && (u.state === 'outdated' || u.rebuild.newer_snapshot))

// Whether a rebuild replaced an image. Only another installed build on the same
// host is a proof. An open terminal is none.
export function rebuildResult(data: Overview, image: string, host: string, before?: { host: string, ref: string }): 'waiting' | 'same' | 'new' {
  const now = data.inventory?.images?.find(x => x.name === image)
  if (!before || before.host !== host || !now || now.error) return 'waiting'
  return now.ref === before.ref ? 'same' : 'new'
}
export const upgradeState = { current: 'Current', outdated: 'Outdated', unknown: 'Not Compared' }

// Scuro also lists the machines that need nothing. They are not shown.
export const upgradeRows = (all: Upgrade[]) => first(all.filter(u => u.component !== 'machines' || u.state !== 'current'), ['outdated', 'unknown'], u => u.state)

const labelOf = (name: string, machines: Machine[] | null) => machines?.find(m => m.name === name)?.label || name
export function upgradeName(u: Upgrade, machines: Machine[] | null) {
  switch (u.component) {
    case 'kernel': return sentence(u.name) + ' Kernel'
    case 'gpu': return u.name === 'driver' ? 'GPU Driver' : 'GPU Kernel'
    case 'images': return 'Image ' + u.name
    case 'machines': return 'Machine ' + labelOf(u.name, machines)
  }
  return sentence(u.name)
}

// Why a component has its state and what happens next, one sentence each. The reason
// and the note are the words of Scuro.
export function upgradeSteps(u: Upgrade, all: Upgrade[], machines: Machine[] | null) {
  let step = ''
  if (u.state === 'outdated' && u.waits_for?.length) {
    const names = u.waits_for.map(n => labelOf(n, machines)).join(', ')
    step = 'Stop ' + names + ' first. ' + (u.waits_for.length === 1 ? 'Its vault opens' : 'Their vaults open') + ' only with the installed image'
  } else if (u.state === 'outdated' && u.needs_restart) {
    step = u.action === 'upgrade_vault' ? 'Stop this machine before the upgrade. Its encrypted vault can change only while the machine is stopped'
      : 'Restart this machine' + (all.some(x => x.state === 'outdated' && x.component !== 'machines') ? ' after the upgrade' : '')
  } else if (u.state === 'outdated') {
    step = { install: 'The upgrade installs it from the Scuro package', rebuild: 'The upgrade builds it on this host', upgrade_vault: 'Its encrypted vault opens only with the old versions. The upgrade changes the vault to open with the new ones' }[u.action] ?? ''
  }
  return [u.reason, step, u.note].filter(Boolean).map(text => /[.:?!]$/.test(text) ? text : text + '.')
}

export type HostKind = 'linux' | 'wsl' | 'ssh'
// The fields after uid are for a remote host. distribution is for WSL.
export interface Target {
  kind: HostKind, distribution: string, user: string, uid: number
  name: string, address: string, port: number, fingerprint: string
}
export interface RemoteHost { name: string, user: string, address: string, fingerprint: string }
export interface Targets {
  here: boolean // this computer can run Scuro
  wsl: boolean
  choices: string[] // the distributions
  error: string
  saved: boolean
  hosts: RemoteHost[]
  hosts_error: string
}
export interface HostRequest { name: string, address: string, port: number, user: string, key_file: boolean }
export interface HostCheck { error: string, token: string, address: string, key_type: string, fingerprint: string }
export interface Problem { kind: 'choose' | 'retry' | 'gone', message: string }

export interface Overview {
  stale: boolean
  target: Target | null
  targetError: Problem | null
  version: string
  machines: Machine[] | null
  doctor: { os: string, kernel: string, ok: boolean, findings: Finding[] } | null
  inventory: Inventory | null
  inventoryError: string
  machineError: string
  hostError: string
  projects: { list: Project[], issues: string[] } | null
  projectError: string
  upgrades: { outdated: number, items: Upgrade[] } | null
  upgradeError: string
  controls?: Controls | null // missing for an older Scuro
  controlError?: string
  can_build?: boolean // this Scuro supports build recipe discovery and previews
  can_backup_vault?: boolean
}

// The holds on all running machines of this account.
export interface Controls {
  network: boolean // this account asked for it
  machines: boolean
  releasing: boolean // a resume did not finish
  host_network: boolean // root asked for it
  host_machines: boolean
  blocked: boolean // networking is blocked now, for any reason
  fixed: boolean // Scuro accepts no change
  problem: string
  list: { name: string, state: string, held: boolean, gpu: boolean, problem: string }[] | null
}
export type ControlAction = 'block' | 'restore' | 'pause' | 'resume'


// The other machines that a Scuro command could mean by this label. Scuro
// compares it with every label and hostname.
export const sameLabel = (machines: Machine[], m: Machine, label: string) =>
  machines.filter(x => x.name !== m.name && (x.label === label || x.name === label))

export function matchesMachine(m: Machine, query: string) {
  const term = query.trim().toLowerCase()
  return [m.name, m.label, m.image].some(value => value.toLowerCase().includes(term))
}

// Scuro reports a value such as "sealed" in lower case. Desktop shows it like its own text.
const spelled: Record<string, string> = { cpu: 'CPU', gpu: 'GPU', fullvm: 'Full VM' }
export const translated = (programs: string) => programs + ', translated in the machine'

export const sentence = (value: string | null = '') => !value ? '' : spelled[value] ?? value.slice(0, 1).toUpperCase() + value.slice(1)

export function memory(mib?: number) {
  if (!mib) return '—'
  return mib % 1024 === 0 ? mib / 1024 + ' GiB' : mib + ' MiB'
}

export function bytes(n: number) {
  if (n >= 1073741824) return (n / 1073741824).toLocaleString(undefined, { maximumFractionDigits: 1 }) + ' GiB'
  return (n / 1048576).toLocaleString(undefined, { maximumFractionDigits: 1 }) + ' MiB'
}

// Whose entries a list has, when they are not those of the whole host.
export function visible(scope?: string) {
  return scope === 'Own' ? 'Only from your account' : scope === 'Mixed' ? 'Some entries only from your account' : ''
}

// The size of what a copy sends, in the unit that fits.
export function size(n: number) {
  let unit = 0
  while (n >= 1024 && unit < 4) { n /= 1024; unit++ }
  return n.toLocaleString(undefined, { maximumFractionDigits: 1 }) + ' ' + [n === 1 ? 'byte' : 'bytes', 'KiB', 'MiB', 'GiB', 'TiB'][unit]
}

// The lists of the report, with the name that its summary uses. Go adds the peers.
export const resources = [
  { name: 'Routes', key: 'routes', label: 'Routes', page: 'Network' },
  { name: 'Host Access', key: 'host_access', label: 'Host Access', page: 'Network' },
  { name: 'Forwards', key: 'forwards', label: 'Forwards', page: 'Network' },
  { name: 'Peers', key: 'peers', label: 'Peers', page: 'Network' },
  { name: 'Images', key: 'images', label: 'Images', page: 'Assets' },
  { name: 'Guest Kernels', key: 'kernels', label: 'Guest Kernels', page: 'Assets' },
  { name: 'Vaults', key: 'vaults', label: 'Vaults', page: 'Assets' },
  { name: 'Disks', key: 'disks', label: 'Disks', page: 'Assets' },
  { name: 'Policies', key: 'policies', label: 'Policies', page: 'Access' },
  { name: 'GPUs', key: 'gpus', label: 'GPUs', page: 'Host' },
] as const
const lists = (page: string) => resources.filter(r => r.page === page).map(r => r.name)
export const tabs = {
  Network: [...lists('Network'), 'Network Activity'],
  Assets: lists('Assets'),
  Access: ['Machine Rules', ...lists('Access')],
  Host: ['Host Checks', 'Upgrades', ...lists('Host')],
  Settings: ['Display', 'Home Panels', 'Host', 'Shortcuts', 'About'],
}
export const tabsOf = (page: Page): string[] => page in tabs ? tabs[page as keyof typeof tabs] : []

export function summary(data: Overview, name: string) {
  return data.inventory?.summary?.find(s => s.resource === name)
}

// The list of a resource, if the report confirms that nothing is missing. An
// empty list then means zero. Rows that disagree confirm nothing.
export function listed(data: Overview, name: typeof resources[number]['name']) {
  const rows = data.inventory?.summary?.filter(s => s.resource === name) ?? []
  const list = data.inventory?.[resources.find(r => r.name === name)!.key]
  return rows.length && rows.every(r => r.complete) && Array.isArray(list) ? list : undefined
}

export interface Details {
  error: Problem | null
  live: boolean
  next_start: 'same' | 'different' | 'unknown'
  saved_changes: string[] | null
  disk: string
  gpu_mode: string
  volumes: string[] | null
  egress: string[] | null
  full_internet: boolean
  routes: string[] | null
  listen: string[] | null
  host_exec: boolean
  budget: string[] | null
  budget_resets: string
  secure_channel: string
  end_to_end: string
  scratch_encryption: string
  vault_seal: string
  boot_tpm: string
  rollback: string
  denied: { at: number, kind: string, dest: string, reason: string }[] | null
  copy: '' | 'ssh' | 'agent' // how Scuro can copy files now
}

// What one boot of a machine did on the network.
export interface NetworkActivity {
  error: Problem | null
  missing: string // why this Scuro has no record
  since: number
  epoch: string // with seq, a place in the record
  seq: number
  dropped: number
  rows: NetworkActivityRow[] | null
  events: { text: string, count: number }[] | null
}

export interface NetworkActivityRow {
  site: string // the same for all rows of a destination
  dest: string
  result: string
  note: string
  tone: 'ok' | 'warning' | 'error'
  request: boolean // HTTP requests on open connections
  count: number
  last: number
  seq: number
  read: boolean // ReviewRule can review a read-only rule
  full: boolean // ReviewRule can review full access
  block: boolean // a rule allows it now, and ReviewRule can review its end
}
export type SiteAction = 'read' | 'full' | 'block'

// What changed in Live View since the cursor. A part without a change is null.
export interface Live {
  error: Problem | null
  cursor: string
  state: 'opening' | 'live' | 'lost' | 'ended'
  reason: string // why the connection is lost
  at: number
  again: boolean // the machine ended and started again
  vm: LiveVM | null
  use: LiveUse | null
  network: NetworkActivity | null
  budget: LiveBudget | null
  controls: { network_blocks: string[], actions: string[] | null } | null
  log: { text: string, replace: boolean } | null
  log_problem: string
}
export interface LiveVM { state: string, reason: string, health: string }
export interface LiveUse {
  allocated: { vcpus: number, memory_mib: number, scratch_mib: number, vault_mib: number }
  // What the guest measured, or null without a measurement.
  used: {
    cpu_percent: number | null, memory_mib: number, memory_total_mib: number,
    scratch_mib: number, scratch_total_mib: number, vault_mib: number, vault_total_mib: number,
  } | null
  reason: string
}
export interface LiveBudget {
  limited: boolean
  state: string
  resets_at: string | null
  counters: { scope: string, direction: string, used_bytes: number | null, limit_bytes: number }[]
  more: number // destinations that are not in the list
}

// A terminal in Live View. Scuro reads what the machine prints, so this is only text
// with styles. Lines has those that changed since the cursor.
export interface TerminalView {
  error: Problem | null
  cursor: string
  state: 'opening' | 'open' | 'ended' | 'failed' // failed: the last screen can say why
  message: string // how it ended
  cols: number
  rows: number
  lines: TerminalLine[]
  at: { row: number, col: number, visible: boolean } // the cursor of the program
  history: number
  back: number // how many lines the view is above the newest
  full_screen: boolean
}
export interface TerminalLine { row: number, runs: TerminalRun[], wraps: boolean }
export interface TerminalRun {
  text: string
  cols: number
  fg: string // empty, a number of the palette, or #rrggbb
  bg: string
  bold?: boolean, dim?: boolean, italic?: boolean, underline?: boolean, inverse?: boolean, strike?: boolean
}
// One action of the user in it. Only one of its parts is used.
export interface TerminalInput {
  text?: string
  paste?: string
  key?: string, ctrl?: boolean, alt?: boolean, shift?: boolean
  scroll?: number // to earlier lines, or to later ones if negative
  size?: { cols: number, rows: number }
}

// All running machines of this account, only for information.
export interface AllActivity {
  missing: string
  machines: { ref: string, problem: string, rows: NetworkActivityRow[] | null }[] | null
}

export const activityState = (r: NetworkActivityRow) => ({ ok: 'Allowed', warning: 'Blocked', error: 'Failed' })[r.tone]
export const activityReason = (r: NetworkActivityRow) => (r.request && r.result !== 'Request blocked' ? 'Request blocked: ' : '') + r.result

// A time of today needs no date.
const timeFormat = new Intl.DateTimeFormat(undefined, { timeStyle: 'medium' })
const dateTimeFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'medium' })

export function clock(seconds: number) {
  const at = new Date(seconds * 1000)
  const now = new Date()
  const sameDay = at.getFullYear() === now.getFullYear() && at.getMonth() === now.getMonth() && at.getDate() === now.getDate()
  return (sameDay ? timeFormat : dateTimeFormat).format(at)
}

export const machineName = (m: Machine) => m.label || m.name
export const plural = (n: number, one: string) => n.toLocaleString() + ' ' + (n === 1 ? one : one + 's')

// One row of the lists that show all machines. The key tells it apart from the
// others on screen. It is never kept.
export type ActivityRow = NetworkActivityRow & { machine: Machine, name: string, key: string }
export const activityName = (r: ActivityRow) => r.dest + ', ' + r.name + ', ' + activityReason(r)

// What can be said about the activity of all machines. Nothing here claims that
// there was none: a machine can be unread, and a record can lose rows.
export interface ActivityView {
  state: 'reading' | 'unsupported' | 'none' | 'failed' | 'ok'
  text: string
  rows: ActivityRow[] // newest first
  problems: { name: string, text: string }[] // the machines without rows
}
export function activityView(data: Overview, all: AllActivity | undefined): ActivityView {
  const view = (state: ActivityView['state'], text = '', rows: ActivityRow[] = [], problems: ActivityView['problems'] = []) => ({ state, text, rows, problems })
  if (!data.machines) return view('failed', data.machineError || 'Scuro did not return the machines.')
  if (!all) return data.machines.some(m => m.state === 'running' || m.state === 'paused') ? view('reading') : view('none')
  if (all.missing) return view('unsupported', all.missing)
  if (!all.machines) return view('failed', 'Desktop could not read the network activity.')
  if (!all.machines.length) return view('none')
  const problems: ActivityView['problems'] = []
  // Two machines can have one label.
  const named = (m: Machine) => machineName(m) + (data.machines!.some(x => x !== m && machineName(x) === machineName(m)) ? ' (' + m.name + ')' : '')
  const rows = all.machines.flatMap(a => {
    const machine = data.machines!.find(m => m.ref === a.ref)
    if (!machine || a.problem) {
      problems.push({ name: machine ? named(machine) : 'A machine', text: a.problem || 'It changed since the last read.' })
      return []
    }
    const seen = new Map<string, number>()
    return (a.rows ?? []).map(r => {
      const same = [a.ref, r.dest, r.request, r.result].join(' ')
      const n = seen.get(same) ?? 0
      seen.set(same, n + 1)
      return { ...r, machine, name: named(machine), key: same + (n ? ' #' + n : '') }
    })
  }).sort((a, b) => b.last - a.last)
  if (problems.length === all.machines.length) return view('failed', problems.map(p => p.name + ': ' + p.text).join(' '), [], problems)
  return view('ok', '', rows, problems)
}

// The row that a list asks the window of a machine to show.
// After a review it is the row where that began.
export interface Seek { dest: string, result: string, request: boolean, action?: SiteAction }

// A hold, a problem or an unknown state of the controls needs attention.
export const held = (data: Overview) => {
  const c = data.controls
  return c ? !!(c.problem || c.blocked || c.network || c.machines || c.releasing || c.host_network || c.host_machines || c.list?.some(m => m.problem)) : !!data.controlError
}

// The place in the record when a reviewed rule became active.
export interface Mark { unsaved: boolean, action: SiteAction, site: string, epoch: string, seq: number, dropped: number, read?: NetworkActivity }

// What a policy document grants and requires.
export interface Rules {
  vcpus: number
  memory_mib: number
  scratch_mib: number
  vault_mib: number
  gpu_mode: string
  volumes: string[] | null
  egress: string[] | null
  full_internet: boolean // the machine can send data to any site
  routes: string[] | null
  listen: string[] | null
  local_ports: string[] | null
  host_exec: boolean
  credentials: string[] | null
  limits: string[] | null
  image_rules: string[] | null
  required: string[] | null
  turned_off: string[] | null
  unlisted: string[] | null
}

export interface PolicyDocument extends Rules {
  error: string
  cancelled: boolean
  ref: string // empty unless the file is valid
  file: string
  valid: boolean
  problems: string[] | null
  name: string
}

// The policy that a new machine starts from, and what the host offers.
export interface Recipe extends PolicyDocument {
  image: string // empty if the policy leads to none
  host_ssh: boolean
  can_full_internet: boolean // this Scuro accepts full access to any site
  can_shell?: boolean // this Scuro can open a shell in a machine without SSH
  images: Image[] | null
  gpus: Gpu[] | null
}

export interface Site { host: string, ports: string, read_only: boolean }
export const newSite = (): Site => ({ host: '', ports: '443', read_only: true })
// Scuro has no read-only access to an address range.
export const isRange = (host: string) => /^[\d.]+(\/\d*)?$|^[\da-f:]*:[\da-f:]*(\/\d*)?$/i.test(host.trim())
export const typedSite = (s: Site): Site => ({ ...s, read_only: s.read_only && !isRange(s.host) })
// A rule for any site, with the ports of scuro policy new -network web-full.
export const anySite = (): Site => ({ host: '*', ports: '22, 80, 443', read_only: false })
export const fullInternet = 'Full Internet. This machine can send data to any site.'
export const siteText = (s: Site) => (s.host.trim() === '*' ? 'Any public site' : s.host) + ' port ' + s.ports + (s.read_only ? ' (read-only)' : '')

// The settings of New Machine. A setting with the value of the recipe leaves
// the policy as it is.
export interface MachineForm {
  ref: string
  label: string
  hostname: string
  project: string
  image: string
  vcpus: number
  memory_mib: number
  vault_mib: number
  scratch_mib: number
  internet: 'policy' | 'none' | 'web' | 'full' | 'sites'
  sites: Site[]
  sources: boolean
  host_ssh: boolean
  gpu: string // policy, none or an address
}

export interface Edit { kind: 'added' | 'removed' | 'changed', text: string }
export interface Comparison {
  error: string
  problems: string[] | null
  token: string // empty if Desktop cannot apply this review
  live: boolean
  now: Edit[] | null
  next: Edit[] | null
  unclear: boolean
  only_removes: boolean
  rule?: string // the one read-only site that this review adds
  live_only?: boolean // Scuro cannot save the rule for the next start
  wide?: string[] | null // closed rules that allow other sites too
  replaces_saved?: boolean // the policy for the next start is different now
}

// The policy of one machine, open for an edit. The rows keep their order.
export interface PolicyDraft extends Rules {
  error: string
  token: string
  label: string
  name: string
  read_only: string // why Desktop cannot edit this policy
  live: boolean
  saved_differs: boolean
  can_full_internet: boolean
}

// The remove lists hold row numbers of the draft.
export interface PolicyEdits {
  vcpus: number
  memory_mib: number
  host_exec: boolean
  remove_internet: number[]
  remove_routes: number[]
  remove_listen: number[]
  add_internet: Site[]
  add_routes: { to: string, port: number }[]
  add_listen: { port: number, from: string }[]
}

export interface Removal {
  error: string
  token: string
  label: string
  name: string
  projects: string[] | null
  issues: string[] | null
  vault_mib: number
  disk_bytes: number
  rules: string[] | null
  unknown: string[] | null
}

// The reviewed deletion of one vault, disk or image.
export interface Deletion {
  error: string
  token: string
  kind: StorageKind
  name: string
  mib: number
  bytes: number
  sealed: boolean
  image: string
  machine: string // the machine with this hostname, or empty
  use: '' | 'yes' | 'no' | 'unknown' // if its policy has a vault
  // Of an image: the hostnames of the storage that needs it, and if it holds
  // an imported disk.
  vaults: string[] | null
  disks: string[] | null
  imported: boolean
  unknown: string[] | null // vaults and disks that Scuro could not read
}

export interface Plan extends Rules {
  error: string
  problems: string[] | null
  token: string
  label: string
  name: string
  image: string
  project: string
  kernel: string
  shortfall: string[] | null
  warnings: string[] | null
}

// The copy of a machine. It has no memory, vault or disk of the original.
export interface Clone extends Plan {
  source: string
  source_name: string
  login_keys: number
  rules_differ: boolean
}

export interface Outcome {
  status: 'done' | 'partial' | 'rejected' | 'changed' | 'unknown' | 'failed' | 'cancelled'
  message: string
  name: string
  plan: Plan | null
  removal: Removal | null
  comparison: Comparison | null
  deletion: Deletion | null
  project: ProjectReview | null
  pick?: Picked | null // the files of a copy, measured again
  received?: boolean // the folder of a copy can be opened
}

// What the user picked in a system dialog, for a copy.
export interface Picked {
  error: string
  cancelled: boolean
  ref: string
  names: string[]
  more: number // names that are left out
  folder: boolean
  files: number
  bytes: number
  online: number // files that Windows has to download first
  path: string
}
export interface CopyRequest { ref: string, from: boolean, path: string, pick: string }

// One change, from the request to its result. The hostname is empty while
// a new machine has none.
export interface Operation {
  name: string
  text: string
  attempt: Attempt
  at: number // the place of its latest state among the messages of the bottom bar
  cancelling?: boolean
  outcome?: Outcome
}

// The result of saving a policy to a file.
export interface Saved { cancelled: boolean, file: string, error: string }
export const saveText = (m: Machine, s: Saved) => s.error || 'The policy of ' + (m.label || m.name) + ' was saved to ' + s.file + '.'

export interface About { version: string, revision: string }

// What ends with the window. All of it is empty when nothing does.
export interface Closing {
  change: string
  copying: string
  vault_job?: string
  terminal?: string // the label of the machine with a terminal in Live View
  distribution: string
  machines: { ref: string, name: string, label: string }[]
}

export interface BuildRecipe { name: string, description: string }
export interface VaultJob { token: string, name: string, distribution: string, error: string }
export interface VaultFile { name: string, error: string }
export interface VaultJobResult {
  status: 'done' | 'partial' | 'cancelled' | 'rejected' | 'unknown'
  message: string
}

export interface BuildRecipes { error: string, can_build: boolean, can_trust: boolean, can_save: boolean, can_arm: boolean, recipes: BuildRecipe[] }
export interface SpecFile { error: string, cancelled: boolean, ref: string, file: string }
export interface BuildRequest { recipe: string, spec_ref: string, name: string, no_policy: boolean, save: boolean, arm: boolean }
export interface BuildKernel { kind: string, version: string, release: number, architecture: string, sha256: string, erofs_zip: string[], programs: string[] }
export interface BuildSigning { key_present: boolean, trusted_for_name: boolean, signer_id: string, enroll_hint: string }
export interface BuildKeyStatus { state: string, action: string, next_command: string, can_open: boolean }
export interface BuildWorkload { argv: string[], uid: number, gid: number, login_home: string }
// What the build does about the policy of the machines that start from the image.
export interface BuildPolicyPreview { action: string, path: string, rules?: Rules | null }
export interface BuilderVMResources { vcpus: number, memory_mib: number, vault_mib: number, egress: string[] }
export interface BuildPreview {
  error: string
  token: string
  name: string
  backend: string
  backend_available: boolean
  can_build: boolean
  can_run: boolean
  architecture: string
  programs: string // as in Image
  release: string
  snapshot: string
  source_date_epoch: number
  packages: string[]
  kernel: BuildKernel
  compression: string
  compression_requested: string
  signing: BuildSigning
  key_status: BuildKeyStatus | null
  workload: BuildWorkload
  policy_preview: BuildPolicyPreview
  saves_recipe?: boolean | null // missing if Scuro does not say
  builder_source: string
  builder_security_source: string
  builder_vm: BuilderVMResources | null
  warnings: string[]
  shortfall: string[]
  kernel_problem?: string
  command: string
}

interface Bridge {
  About(): Promise<About>
  Overview(): Promise<Overview>
  Targets(): Promise<Targets>
  SelectTarget(kind: HostKind | '', name: string): Promise<{ target: Target | null, error: Problem | null, notice: string }>
  CheckHost(request: HostRequest): Promise<HostCheck>
  AddHost(token: string, fingerprint: string): Promise<string>
  RemoveHost(name: string): Promise<string>
  PickKeyFile(): Promise<{ name: string, error: string }>
  MachineDetails(ref: string): Promise<Details>
  NetworkActivity(ref: string): Promise<NetworkActivity>
  AllNetworkActivity(): Promise<AllActivity>
  ReviewRule(site: string, action: SiteAction): Promise<Comparison>
  Live(ref: string, cursor: string): Promise<Live>
  EndLive(ref: string): Promise<void>
  StartTerminal(ref: string, ssh: boolean, cols: number, rows: number): Promise<Launch & { id: string }>
  Terminal(id: string, cursor: string): Promise<TerminalView>
  TypeInTerminal(id: string, input: TerminalInput[]): Promise<string>
  EndTerminal(id: string): Promise<void>
  BlockNetwork(ref: string, block: boolean): Promise<Outcome>
  ReadRecipe(ref: string): Promise<Recipe>
  OpenRecipe(): Promise<Recipe>
  PreviewMachine(form: MachineForm): Promise<Plan>
  CreateMachine(token: string): Promise<Outcome>
  SaveMachine(token: string): Promise<Outcome>
  StartMachine(ref: string): Promise<Outcome>
  StopMachine(ref: string): Promise<Outcome>
  RestartMachine(ref: string): Promise<Outcome>
  ControlMachines(action: ControlAction): Promise<Outcome>
  PauseMachine(ref: string): Promise<Outcome>
  ResumeMachine(ref: string): Promise<Outcome>
  CheckSSH(ref: string): Promise<{ ready: boolean, ended: boolean, detail: string }>
  OpenTerminal(ref: string): Promise<Launch>
  OpenShell(ref: string): Promise<Launch>
  Waking(refs: string[]): Promise<boolean>
  OpenConsole(ref: string): Promise<Launch>
  OpenLogs(ref: string): Promise<Launch>
  OpenDashboard(): Promise<Launch>
  OpenUpgrade(): Promise<Launch>
  CheckPort(ref: string, port: number): Promise<Check>
  CheckBoot(ref: string): Promise<Check>
  StopForward(ref: string): Promise<Outcome>
  AddForward(ref: string, port: number, local: number): Promise<Outcome>
  CheckPeer(ref: string): Promise<Check>
  ReviewPolicy(ref: string): Promise<PolicyDocument>
  CheckPolicyFile(): Promise<PolicyDocument>
  ComparePolicy(file: string, ref: string): Promise<Comparison>
  OpenApply(file: string, ref: string): Promise<Launch>
  ApplyPolicy(token: string): Promise<Outcome>
  EditPolicy(ref: string): Promise<PolicyDraft>
  ReviewEdit(token: string, edits: PolicyEdits): Promise<Comparison>
  SavePolicy(ref: string): Promise<Saved>
  SetLabel(ref: string, label: string): Promise<Outcome>
  PreviewClone(ref: string, label: string): Promise<Clone>
  CloneMachine(token: string): Promise<Outcome>
  PreviewRemove(ref: string): Promise<Removal>
  RemoveMachine(token: string): Promise<Outcome>
  PrepareVaultJob(ref: string): Promise<VaultJob>
  PickVaultFile(token: string, key: boolean): Promise<VaultFile>
  RunVaultJob(token: string, withImage: boolean): Promise<VaultJobResult>
  CancelVaultJob(token: string): Promise<void>
  PreviewDelete(ref: string): Promise<Deletion>
  DeleteStorage(token: string): Promise<Outcome>
  BuildRecipes(): Promise<BuildRecipes>
  OpenSpecFile(): Promise<SpecFile>
  PreviewBuild(request: BuildRequest): Promise<BuildPreview>
  OpenKeySetup(token: string): Promise<Launch>
  OpenBuild(token: string): Promise<Launch>
  PreviewRebuild(image: string, newer: boolean): Promise<RebuildReview>
  OpenRebuild(token: string): Promise<Launch>
  CreateProject(name: string): Promise<Outcome>
  RenameProject(ref: string, name: string): Promise<Outcome>
  PreviewProject(request: ProjectRequest): Promise<ProjectReview>
  ApplyProject(token: string): Promise<Outcome>
  PickCopyFiles(): Promise<Picked>
  PickCopyFolder(): Promise<Picked>
  PickCopyPlace(): Promise<Picked>
  CopyFiles(request: CopyRequest): Promise<Outcome>
  CancelCopy(): Promise<void>
  OpenReceived(): Promise<string>
  Closing(): Promise<Closing>
  KeepMachines(): Promise<string>
  Leave(): Promise<void>
}
export interface Launch {
  error: string, command: string
  rebuild?: string // the image with an agent that is too old for a shell
  restart?: boolean // the image has a new build, which the machine does not run yet
}

declare global {
  interface Window { go?: { main: { Desktop: Bridge } } }
}

export function desktop(): Bridge {
  if (!window.go?.main?.Desktop) throw new Error('Desktop unavailable')
  return window.go.main.Desktop
}

export const changes: Record<Action, { label: string, text: string, run(ref: string): Promise<Outcome> }> = {
  start: { label: 'Start', text: 'Starting', run: ref => desktop().StartMachine(ref) },
  stop: { label: 'Stop', text: 'Stopping', run: ref => desktop().StopMachine(ref) },
  restart: { label: 'Restart', text: 'Restarting', run: ref => desktop().RestartMachine(ref) },
  pause: { label: 'Pause', text: 'Pausing', run: ref => desktop().PauseMachine(ref) },
  resume: { label: 'Resume', text: 'Resuming', run: ref => desktop().ResumeMachine(ref) },
  'block-network': { label: 'Block Network', text: 'Blocking the network of', run: ref => desktop().BlockNetwork(ref, true) },
  'restore-network': { label: 'Restore Network', text: 'Restoring the network of', run: ref => desktop().BlockNetwork(ref, false) },
}

// The actions that open a terminal. Desktop does not see what happens there.
const terminals = { terminal: 'OpenTerminal', shell: 'OpenShell', console: 'OpenConsole', logs: 'OpenLogs' } as const
export type TerminalAction = keyof typeof terminals
export const inTerminal = (action: string): action is TerminalAction => action in terminals
export const openIn = (action: TerminalAction, ref: string): Promise<Launch> =>
  desktop()[terminals[action]](ref).catch(() => ({ error: 'The terminal did not open.', command: '' }))

export const savePolicy = (ref: string): Promise<Saved> =>
  desktop().SavePolicy(ref).catch(() => ({ cancelled: false, file: '', error: 'Desktop could not save the policy. Look for the file before you try again.' }))

// The actions with a question first.
export type Asked = Extract<Action, 'stop' | 'restart' | 'block-network'>
// What the user has to know before one of them.
export const powerEffect = (m: Machine, action: Asked, copying: boolean, differs: boolean) => action === 'block-network'
  ? 'The machine loses its connections to the Internet, to services on this host and to other machines, and its port forwards stop. '
    + 'Logins, commands and copies from this host still work. The block ends when you restore the network or when the machine stops.'
  : [
  'Programs in the machine end and its scratch disk is discarded.',
  m.spec?.vault_mib ? 'The vault stays.' : '',
  copying ? 'The copy that is running ends.' : '',
  action === 'stop' ? 'If the guest does not shut down in 30 seconds, it keeps running.' : 'If the guest does not shut down in 30 seconds, Scuro turns it off.',
  action === 'restart' && differs ? 'The saved policy changes take effect.' : '',
  action === 'restart' && m.network_blocks?.includes('vm') ? 'The network is not blocked after that.' : '',
].filter(Boolean).join(' ')

// A request without a result must not look like a request that failed.
// The same applies to a reply that Desktop does not know.
export async function settle(send: () => Promise<Outcome>): Promise<Outcome> {
  try {
    const outcome = await send()
    if (['done', 'partial', 'rejected', 'changed', 'unknown', 'failed', 'cancelled'].includes(outcome?.status)) return outcome
  } catch { /* The result below covers a missing reply. */ }
  return { status: 'unknown', message: 'The result is not confirmed. Refresh and check the host before you try again.', name: '', plan: null, removal: null, comparison: null, deletion: null, project: null }
}

export function hostName(target?: Target | null) {
  return target?.kind === 'ssh' ? target.name : target?.distribution || 'This Computer'
}

// hostName for the middle of a sentence.
export function onHost(target?: Target | null) {
  return 'on ' + (target?.kind === 'ssh' ? target.name : target?.distribution || 'this computer')
}

export function sameTarget(a: Target, b: Target) {
  return a.kind === b.kind && a.distribution === b.distribution && a.user === b.user && a.uid === b.uid &&
    a.name === b.name && a.address === b.address && a.port === b.port && a.fingerprint === b.fingerprint
}
