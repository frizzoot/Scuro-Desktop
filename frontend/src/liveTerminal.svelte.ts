import { desktop, type Launch, type TerminalInput, type TerminalLine, type TerminalView } from './desktop'
import { applied } from './terminal'

// The terminal in Live View of one boot. The window of the machine has it, so its
// programs go on behind another tab or a review. They end with the window.
export class LiveTerminal {
  state = $state<'' | 'waiting' | TerminalView['state']>('')
  ssh = $state(false)
  message = $state('') // how the last one ended
  note = $state('') // input that was not sent
  cols = $state(0)
  lines = $state.raw<TerminalLine[]>([])
  at = $state.raw<TerminalView['at']>({ row: 0, col: 0, visible: false })
  back = $state(0)
  fullScreen = $state(false)
  started = $state(false) // there was some text
  #ref: string
  #refused: (why: Launch) => void
  #turn = 0
  #id = ''
  #size?: { cols: number, rows: number }
  #queue: TerminalInput[] = []
  #sending = false
  constructor(ref: string, refused: (why: Launch) => void) {
    this.#ref = ref
    this.#refused = refused
  }

  get shown() { return !!this.state && this.state !== 'ended' }
  get runs() { return this.shown && this.state !== 'failed' }

  // The terminal opens when the page has a size for it.
  open(ssh: boolean) {
    this.close()
    this.ssh = ssh
    this.state = 'waiting'
    if (this.#size) void this.#start()
  }
  resize(cols: number, rows: number) {
    if (this.#size?.cols === cols && this.#size.rows === rows) return
    const first = !this.#size
    this.#size = { cols, rows }
    if (!first) this.send({ size: this.#size })
    else if (this.state === 'waiting') void this.#start()
  }
  close() {
    this.#turn++
    if (this.#id) void desktop().EndTerminal(this.#id).catch(() => { /* It also ends with the host and with Desktop. */ })
    this.#id = this.state = this.message = this.note = ''
    this.#queue = []
    this.#size = undefined
    this.lines = []
    this.cols = this.back = 0
    this.fullScreen = this.started = false
  }

  async #start() {
    const turn = this.#turn, size = this.#size!
    this.state = 'opening'
    const start = await desktop().StartTerminal(this.#ref, this.ssh, size.cols, size.rows).catch(() => ({ id: '', error: 'The terminal did not open.', command: '' }))
    if (turn !== this.#turn) {
      if (start.id) void desktop().EndTerminal(start.id).catch(() => {})
      return
    }
    if (!start.id) {
      this.close()
      this.#refused(start)
      return
    }
    this.#id = start.id
    if (this.#size !== size) this.#queue.unshift({ size: this.#size })
    void this.#flush()
    // Go answers when the screen changed, or after some time.
    for (let cursor = ''; turn === this.#turn && this.runs;) {
      const next = await desktop().Terminal(start.id, cursor).catch(() => undefined)
      if (turn !== this.#turn) return
      if (!next || next.error) {
        this.state = 'failed'
        this.message = next?.error?.message ?? 'Desktop could not read the terminal.'
        return
      }
      cursor = next.cursor
      this.#take(next)
    }
  }
  #take(next: TerminalView) {
    if (next.lines.length || next.rows !== this.lines.length) this.lines = applied(next.cols === this.cols ? this.lines : [], next.rows, next.lines)
    this.started ||= next.lines.some(l => l.runs.some(r => r.text.trim()))
    this.cols = next.cols
    this.at = next.at
    this.back = next.back
    this.fullScreen = next.full_screen
    // Without a screen, there is only the reason.
    if (next.state === 'failed' && !next.rows) {
      this.close()
      this.#refused({ error: next.message, command: '' })
      return
    }
    // The place of a terminal that ended well goes back to the log.
    if (next.state === 'ended') this.close()
    this.state = next.state
    this.message = next.message
  }

  // One request at a time keeps the order of the input. What comes in the meantime
  // goes together with the next one.
  send(input: TerminalInput) {
    if (!this.runs) return
    const last = this.#queue.at(-1)
    if (last?.text && input.text) last.text += input.text
    else if (last?.scroll && input.scroll) last.scroll += input.scroll
    else this.#queue.push({ ...input })
    void this.#flush()
  }
  async #flush() {
    if (this.#sending) return
    this.#sending = true
    while (this.#id && this.#queue.length) {
      const turn = this.#turn
      const sent = this.#queue.splice(0)
      const problem = await desktop().TypeInTerminal(this.#id, sent).catch(() => 'Desktop could not send the input.')
      // A note takes a row, which changes the size. So a size does not end the note.
      if (turn === this.#turn && this.runs && (problem || sent.some(i => !i.size))) this.note = problem
    }
    this.#sending = false
  }
}
