import { clock, size, type Live, type LiveBudget, type LiveUse, type LiveVM, type Mark, type NetworkActivity, type NetworkActivityRow } from './desktop.ts'

// What Live View says, without the page.

// The console log in blocks of lines, so that new text changes only the last one.
export interface Block { id: number, text: string }
const blockSize = 8000
export const logSize = 256 * 1024
export function addLog(blocks: Block[], text: string): Block[] {
  const last = blocks.at(-1)
  const open = !!last && !(last.text.length >= blockSize && last.text.endsWith('\n'))
  const out = open ? blocks.slice(0, -1) : [...blocks]
  let rest = (open ? last.text : '') + text
  let id = last ? last.id + Number(!open) : 0
  while (rest) {
    const cut = rest.length > blockSize ? rest.indexOf('\n', blockSize) + 1 : 0
    const part = cut ? rest.slice(0, cut) : rest
    out.push({ id: id++, text: part })
    rest = rest.slice(part.length)
  }
  let total = out.reduce((sum, b) => sum + b.text.length, 0)
  while (out.length > 1 && total > logSize) total -= out.shift()!.text.length
  return out
}

// A row with a key of its own. Two rows can look the same.
export interface Keyed { key: string, row: NetworkActivityRow }
export const rowKey = (r: Pick<NetworkActivityRow, 'dest' | 'request' | 'result'>) => JSON.stringify([r.dest, r.request, r.result])
export function newest(rows: NetworkActivityRow[]): Keyed[] {
  const seen = new Map<string, number>()
  return [...rows].sort((a, b) => b.last - a.last || b.seq - a.seq).map(row => {
    const key = rowKey(row), n = seen.get(key) ?? 0
    seen.set(key, n + 1)
    return { key: key + (n || ''), row }
  })
}
// The user is at the list, so its rows keep their places. Each shows its latest
// count, and the new ones wait.
export function hold(held: Keyed[] | undefined, now: Keyed[]): { rows: Keyed[], more: number } {
  if (!held?.length) return { rows: now, more: 0 }
  const latest = new Map(now.map(k => [k.key, k]))
  const kept = new Set(held.map(k => k.key))
  return { rows: held.map(k => latest.get(k.key) ?? k), more: now.filter(k => !kept.has(k.key)).length }
}

export const resets = (b: LiveBudget) => b.resets_at ? 'at ' + clock(Date.parse(b.resets_at) / 1000) : 'when the machine starts again'

// Who blocks the network, in one sentence.
const blockers: Record<string, string> = { host: 'this host', user: 'all your machines', vm: 'this machine' }
export function blockText(blocks: string[]) {
  if (!blocks.length) return ''
  if (blocks.join() === 'vm') return 'The network is blocked until you restore it or the machine stops.'
  const names = blocks.map(b => blockers[b] ?? b)
  return 'The network is blocked for ' + names.slice(0, -1).join(', ') + (names.length > 1 ? ' and ' : '') + names.at(-1) + '.'
}

// The line above the values: if they are current, and the one thing to know now.
export interface Standing { mark: string, tone: '' | 'ok' | 'warning', text: string, limited?: boolean } // limited: something holds the machine back
export function standing(w: { state: Live['state'] | '', reason: string, again: boolean, vm?: LiveVM, use?: LiveUse, budget?: LiveBudget, blocks: string[] }, name: string): Standing {
  const text = (...parts: string[]) => parts.filter(Boolean).map(p => /[.:?!]$/.test(p) ? p : p + '.').join(' ')
  switch (w.state) {
    case 'ended': return { mark: 'Ended', tone: '', text: w.again ? 'This start of ' + name + ' has ended, and the machine started again.' : name + ' stopped. These are its last values.' }
    case 'lost': return { mark: 'Not Connected', tone: 'warning', text: text(w.reason, 'Desktop connects again', w.vm ? 'The values are old' : '') }
    case 'live': break
    default: return { mark: 'Connecting', tone: '', text: '' }
  }
  const now = (text: string, limited = false): Standing => ({ mark: 'Live', tone: 'ok', text, limited })
  if (w.vm?.state === 'unavailable') return now(text('The state of the machine is not known', w.vm.reason))
  if (w.vm?.state === 'stopping') return now('This host stops ' + name + '.')
  if (w.blocks.length) return now(blockText(w.blocks), true)
  if (w.vm?.state === 'paused') return now(name + ' is paused.')
  if (w.budget?.limited && w.budget.state === 'spent') return now('The data budget is used up. It begins again ' + resets(w.budget) + '.', true)
  if (w.budget?.limited && w.budget.state === 'unknown') return now('The Scuro service restarted, so the use of the data budget is not known. Limited traffic stays blocked. The budget begins again ' + resets(w.budget) + '.', true)
  if (w.use && !w.use.used && w.use.reason === 'no_reply') return now('The guest does not answer, so its use is not known.')
  if (w.use && !w.use.used && w.use.reason === 'no_agent') return now('This machine has no Scuro agent, so its use is not known.')
  return now('')
}

// One value with its bar. Without a part there is no bar.
export interface Gauge { name: string, text: string, part?: number, tone: '' | 'warning' | 'error' }
const reasons: Record<string, string> = { waiting: 'Waiting…', starting: 'Starting…', no_reply: 'No reply', paused: 'Paused', stopping: 'Stopping', no_agent: 'Not known' }
const mib = (n: number) => size(n * 1048576)
export function gauges(use?: LiveUse, budget?: LiveBudget): Gauge[] {
  if (!use) return []
  const has = use.allocated, used = use.used
  const none = reasons[use.reason] ?? 'Not known'
  const disk = (name: string, n: number | undefined, total: number | undefined, given: number): Gauge[] => {
    if (!total && !given) return []
    if (n === undefined || !total) return [{ name, text: none + ' · ' + mib(given), tone: '' }]
    const part = Math.min(1, n / total)
    return [{ name, text: mib(n) + ' of ' + mib(total), part, tone: part >= 0.95 ? 'error' : part >= 0.85 ? 'warning' : '' }]
  }
  const cpus = has.vcpus + (has.vcpus === 1 ? ' CPU' : ' CPUs')
  const cpu = used?.cpu_percent
  const out: Gauge[] = [
    cpu === null || cpu === undefined ? { name: 'CPU', text: (used ? 'Waiting…' : none) + ' · ' + cpus, tone: '' } : { name: 'CPU', text: cpu + '% of ' + cpus, part: cpu / 100, tone: '' },
    ...disk('Memory', used?.memory_mib, used?.memory_total_mib, has.memory_mib),
    ...disk('Scratch Disk', used?.scratch_mib, used?.scratch_total_mib, has.scratch_mib),
    ...disk('Vault', used?.vault_mib, used?.vault_total_mib, has.vault_mib),
  ]
  if (budget?.limited) {
    const known = budget.counters.filter(c => c.used_bytes !== null)
    const part = Math.max(0, ...known.map(c => c.limit_bytes ? c.used_bytes! / c.limit_bytes : 1))
    out.push(budget.state === 'unknown' || budget.counters.length && !known.length ? { name: 'Data Budget', text: 'Not known', tone: 'warning' }
      : !known.length ? { name: 'Data Budget', text: 'None used yet', part: 0, tone: '' }
      : { name: 'Data Budget', text: Math.floor(Math.min(1, part) * 100) + '% used', part: Math.min(1, part), tone: budget.state === 'spent' ? 'error' : budget.state === 'near' ? 'warning' : '' })
  }
  return out
}

// A limit of the budget: for all traffic, or for the sites of one rule.
export const scopeName = (scope: string) => scope === 'vm' ? 'All sites' : scope.replace(/^(host|cidr):/, '')
export const counterText = (used: number | null, limit: number) => (used === null ? 'Not known' : size(used)) + ' of ' + size(limit)

// A budget without counters: a limit for each site has its first counter with the
// first connection. Use that is not known is never shown as unused.
export const noCounters = (b: LiveBudget) => b.state === 'unknown' ? 'Use not known' : 'None used yet'

// The note beside the title of the console log while Desktop cannot read the log.
// The text that was read before stays, so the note says that it is old.
export const logState = (problem: string, text: boolean) => problem && (text ? 'Old output: ' : 'Log unavailable: ') + problem

// What the record says since the reviewed rule. It never claims that a download worked.
export function evidence(mark: Mark | undefined, n: NetworkActivity | undefined): { tone: string, text: string, more: string } | undefined {
  if (!mark || mark.action === 'block') return
  const applied = { tone: 'ok', text: 'Rule applied', more: 'Try the request again in the machine.' + (mark.unsaved ? ' The rule is not saved for the next start.' : '') }
  if (!n || !mark.epoch || n.epoch !== mark.epoch) return applied
  const later = n.rows?.filter(r => r.site === mark.site && r.seq > mark.seq) ?? []
  if (later.some(r => r.tone === 'ok')) return { tone: 'ok', text: 'New connection observed', more: 'Check your program to see if it has what it needs.' }
  if (later.length) return { tone: 'warning', text: 'No new connection since the review', more: 'The machine tried again. The list has the result.' }
  return applied
}
