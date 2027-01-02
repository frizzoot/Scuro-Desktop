import type { TerminalInput, TerminalLine, TerminalRun } from './desktop.ts'

// What a terminal in Live View shows and sends, without the page.

// A piece of a line with one look and a fixed width.
export interface Piece { text: string, cols: number, look: string, fg: string, bg: string }

// Each of these has the width of one cell in the fonts of the terminal. Any other
// character can come from a font of the system, so it gets a piece of its own.
const steady = /^[\x20-\x7e\u00a0-\u02ff\u0370-\u04ff\u2013\u2014\u2018-\u201d\u2022\u2026\u2500-\u259f]$/
const mark = /^[\p{M}\u200d\ufe0e\ufe0f]$/u

export function pieces(runs: TerminalRun[]): Piece[] {
  return runs.flatMap(run => {
    const style = { look: look(run), ...colors(run) }
    const cells: string[] = []
    for (const c of run.text) {
      if (cells.length && (mark.test(c) || cells.at(-1)!.endsWith('\u200d'))) cells[cells.length - 1] += c
      else cells.push(c)
    }
    if (cells.length !== run.cols) return [{ text: run.text, cols: run.cols, ...style }] // one wide character
    const out: Piece[] = []
    let open = false
    for (const c of cells) {
      const plain = steady.test(c)
      if (plain && open) {
        out.at(-1)!.text += c
        out.at(-1)!.cols++
      } else out.push({ text: c, cols: 1, ...style })
      open = plain
    }
    return out
  })
}

const look = (r: TerminalRun) => [r.bold && 'bold', r.dim && 'dim', r.italic && 'italic', r.underline && 'underline', r.strike && 'strike'].filter(Boolean).join(' ')

// The style sheet has the 16 colors and the two of the page. The rest is the
// palette of xterm: a cube of 6 by 6 by 6, and 24 grays.
function color(c: string): string {
  const n = Number(c)
  if (c[0] === '#') return c
  if (n < 16) return 'var(--t' + n + ')'
  if (n > 231) return 'rgb(' + Array(3).fill((n - 232) * 10 + 8).join(' ') + ')'
  const step = (x: number) => x % 6 && x % 6 * 40 + 55
  return 'rgb(' + [step(Math.floor((n - 16) / 36)), step(Math.floor((n - 16) / 6)), step(n - 16)].join(' ') + ')'
}
function colors(r: TerminalRun) {
  // Bold text in a dark color is bright in most terminals.
  const fg = r.fg && color(r.bold && r.fg.length === 1 && Number(r.fg) < 8 ? String(Number(r.fg) + 8) : r.fg)
  const bg = r.bg && color(r.bg)
  return r.inverse ? { fg: bg || 'var(--term-bg)', bg: fg || 'var(--term-fg)' } : { fg, bg }
}

// A line that goes on in the next one is one line of text.
export function joined(rows: { text: string, wraps: boolean }[]) {
  return rows.map((r, i) => i === rows.length - 1 || !r.wraps ? r.text.trimEnd() + (i < rows.length - 1 ? '\n' : '') : r.text).join('')
}

// The screen after a change. All lines come with a new size.
export function applied(lines: TerminalLine[], rows: number, changed: TerminalLine[]): TerminalLine[] {
  const out = Array.from({ length: rows }, (_, row) => lines[row] ?? { row, runs: [], wraps: false })
  for (const l of changed) out[l.row] = l
  return out
}

export type System = 'windows' | 'mac' | 'linux'
export const systemOf = (agent: string): System => /Windows/.test(agent) ? 'windows' : /Macintosh/.test(agent) ? 'mac' : 'linux'

type Press = Pick<KeyboardEvent, 'key' | 'code' | 'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey' | 'isComposing' | 'keyCode' | 'getModifierState'>
const named = /^(Enter|Tab|Escape|Backspace|Insert|Delete|Home|End|Page(Up|Down)|Arrow(Up|Down|Left|Right)|F([1-9]|1[0-2]))$/

// What a key does while the terminal has the keyboard:
// - an input: it goes to the program in the machine,
// - copy, paste, leave, older or newer: the page does it,
// - type: the browser makes the text, also with an input method,
// - nothing: the key is for the system.
export function keyOf(e: Press, system: System, selected: boolean): TerminalInput | 'copy' | 'paste' | 'leave' | 'older' | 'newer' | 'type' | undefined {
  if (e.isComposing || e.keyCode === 229) return 'type'
  const { key } = e
  const letter = /^Key[A-Z]$/.test(e.code) ? e.code[3].toLowerCase() : key.toLowerCase()
  const one = [...key].length === 1
  if (e.metaKey) return system !== 'mac' || e.ctrlKey || e.altKey ? undefined : letter === 'c' ? 'copy' : letter === 'v' ? 'paste' : undefined
  const input: TerminalInput = { key }
  if (e.ctrlKey) input.ctrl = true
  if (e.altKey) input.alt = true
  if (e.shiftKey) input.shift = true
  if (named.test(key)) {
    if (key === 'F4' && e.altKey) return
    if (e.shiftKey && !e.ctrlKey && !e.altKey) {
      if (key === 'Insert') return 'paste'
      if (key === 'PageUp') return 'older'
      if (key === 'PageDown') return 'newer'
    }
    return input
  }
  if (!one) return
  // AltGr, and Option on a Mac, are a part of the character.
  if (e.getModifierState('AltGraph') || system === 'mac' && e.altKey && !e.ctrlKey) return 'type'
  if (e.ctrlKey && !e.altKey) {
    // Without a key for the bracket, Ctrl+5 is the same in a terminal.
    if (!e.shiftKey && (key === ']' || key === '5')) return 'leave'
    if (e.shiftKey && letter === 'c') return 'copy'
    if (e.shiftKey && letter === 'v') return 'paste'
    if (system === 'windows' && !e.shiftKey && (letter === 'v' || letter === 'c' && selected)) return letter === 'v' ? 'paste' : 'copy'
  }
  if (!e.ctrlKey && !e.altKey) return 'type'
  // Another script has the same control characters.
  return key > '~' ? { ...input, key: letter } : input
}

// The question before a paste. A line with its end can run as a command before the
// user reads it, so it is always a question.
export const pasteLimit = 256 * 1024
export const asksFirst = (text: string) => /[\r\n]/.test(text)
export function pasted(text: string): { lines: number, first: string, more: number } {
  const all = text.replace(/\r\n?/g, '\n').replace(/\n$/, '').split('\n')
  const shown = all.slice(0, 5).map(l => l.length > 120 ? l.slice(0, 120) + '…' : l)
  return { lines: all.length, first: shown.join('\n'), more: all.length - shown.length }
}
