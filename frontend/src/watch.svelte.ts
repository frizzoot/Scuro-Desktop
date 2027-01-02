import { desktop, type Live, type LiveBudget, type LiveUse, type LiveVM, type NetworkActivity } from './desktop'
import { addLog, type Block } from './live'

// How the user arranged Live View. It stays until Desktop closes.
// A terminal needs more room than the log, so it has a divider of its own. Until the
// user moves that, it leaves the terminal 80 columns.
export const arrangement = $state<{ layout: 'both' | 'network' | 'log', split: number, terminal: number }>({ layout: 'both', split: 50, terminal: 0 })

// Live View of one boot. The window of the machine has it, so the values stay
// while a review is in the place of the view.
export class Watch {
  state = $state<Live['state'] | ''>('')
  error = $state('') // there is no live status, and Desktop does not connect again by itself
  reason = $state('')
  again = $state(false)
  at = $state(0)
  vm = $state.raw<LiveVM>()
  use = $state.raw<LiveUse>()
  network = $state.raw<NetworkActivity>()
  budget = $state.raw<LiveBudget>()
  blocks = $state.raw<string[]>()
  log = $state.raw<Block[]>([])
  logProblem = $state('')
  #ref: string
  #cursor = ''
  #turn = 0
  #opened = false
  constructor(ref: string) { this.#ref = ref }
  get over() { return this.state === 'ended' }

  // Go answers when there is news, or after some time. So nothing here piles up
  // behind a busy page, and a machine that does nothing costs nothing.
  async start() {
    if (this.over) return // the last values stay
    const turn = ++this.#turn
    this.#opened = true
    if (this.error) {
      this.error = ''
      this.state = 'opening'
      this.#cursor = '' // all values at once, also if nothing is new
    }
    while (turn === this.#turn) {
      const next = await desktop().Live(this.#ref, this.#cursor).catch(() => undefined)
      if (turn !== this.#turn) return
      if (!next || next.error) {
        // The last values stay, but they are old. After the end they stay as they are.
        if (this.over) return
        this.error = (next?.error?.message ?? 'Desktop could not read the live status.') + (this.vm ? ' The values are old.' : '')
        this.state = 'lost'
        return
      }
      const rest = next.state === 'ended' && next.cursor === this.#cursor // the log has its last lines
      this.#take(next)
      if (rest) return
      await new Promise(done => setTimeout(done, 200))
    }
  }
  stop() { this.#turn++ }
  close() {
    this.stop()
    if (this.#opened) void desktop().EndLive(this.#ref).catch(() => { /* Go ends it some time after the last request. */ })
  }
  #take(next: Live) {
    this.#cursor = next.cursor
    this.state = next.state
    this.reason = next.reason
    this.again = next.again
    this.at = next.at || this.at
    this.logProblem = next.log_problem
    if (next.vm) this.vm = next.vm
    if (next.use && !(next.use.reason === 'stopping' && this.use?.used)) this.use = next.use // the last values stay
    if (next.network) this.network = next.network
    if (next.budget) this.budget = next.budget
    if (next.controls) this.blocks = next.controls.network_blocks
    if (next.log) this.log = addLog(next.log.replace ? [] : this.log, next.log.text)
  }
}
