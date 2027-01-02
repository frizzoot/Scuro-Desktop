import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, inView } from './fixture.mjs'
import { applied, asksFirst, joined, keyOf, pasted, pieces, systemOf } from '../src/terminal.ts'

const run = (text, more = {}) => ({ text, cols: [...text].length, fg: '', bg: '', ...more })

test('each character keeps its place in the line', () => {
  const plain = { look: '', fg: '', bg: '' }
  assert.deepEqual(pieces([run('ab c')]), [{ text: 'ab c', cols: 4, ...plain }])
  // A character that can come from another font has a place of its own.
  assert.deepEqual(pieces([run('a\u279cb─')]).map(p => [p.text, p.cols]), [['a', 1], ['\u279c', 1], ['b─', 2]])
  // A mark stays with its character, and a wide character has two cells.
  assert.deepEqual(pieces([{ ...run('e\u0301x'), cols: 2 }]).map(p => [p.text, p.cols]), [['e\u0301', 1], ['x', 1]])
  assert.deepEqual(pieces([{ ...run('漢'), cols: 2 }]), [{ text: '漢', cols: 2, ...plain }])
  assert.deepEqual(pieces([{ ...run('👩\u200d💻'), cols: 2 }]).map(p => [p.text, p.cols]), [['👩\u200d💻', 2]])
  assert.equal(pieces([run('漢a漢'), run('x')]).reduce((sum, p) => sum + p.cols, 0), 4)
})

test('the styles and the palette', () => {
  const style = more => { const { look, fg, bg } = pieces([run('x', more)])[0]; return [look, fg, bg] }
  assert.deepEqual(style({ bold: true, underline: true }), ['bold underline', '', ''])
  assert.deepEqual(style({ dim: true, italic: true, strike: true, fg: '1', bg: '15' }), ['dim italic strike', 'var(--t1)', 'var(--t15)'])
  assert.deepEqual(style({ bold: true, fg: '4' }), ['bold', 'var(--t12)', ''])
  assert.deepEqual(style({ bold: true, fg: '12' }), ['bold', 'var(--t12)', ''])
  assert.deepEqual(style({ fg: '#102030', bg: '16' }), ['', '#102030', 'rgb(0 0 0)'])
  assert.deepEqual(style({ fg: '208', bg: '231' }), ['', 'rgb(255 135 0)', 'rgb(255 255 255)'])
  assert.deepEqual(style({ fg: '232', bg: '255' }), ['', 'rgb(8 8 8)', 'rgb(238 238 238)'])
  assert.deepEqual(style({ inverse: true }), ['', 'var(--term-bg)', 'var(--term-fg)'])
  assert.deepEqual(style({ inverse: true, fg: '2', bg: '3' }), ['', 'var(--t3)', 'var(--t2)'])
})

test('a change replaces only its lines, and a copy joins a line that goes on', () => {
  const line = (row, text, wraps = false) => ({ row, runs: [run(text)], wraps })
  const first = applied([], 3, [line(0, 'a'), line(1, 'b'), line(2, 'c')])
  const next = applied(first, 3, [line(1, 'x')])
  assert.deepEqual([next[0] === first[0], next[1].runs[0].text, next[2] === first[2]], [true, 'x', true])
  assert.deepEqual(applied([], 2, [line(0, 'a')])[1], { row: 1, runs: [], wraps: false })
  assert.equal(applied(first, 2, []).length, 2)
  assert.equal(joined([{ text: 'long li', wraps: true }, { text: 'ne   ', wraps: false }, { text: '$  ', wraps: true }]), 'long line\n$')
})

test('a key goes to the machine, to the page or to the system', () => {
  const press = (key, more = {}) => ({ key, code: /^[a-z]$/i.test(key) ? 'Key' + key.toUpperCase() : '', ctrlKey: false, altKey: false, shiftKey: false, metaKey: false, isComposing: false, keyCode: 0, getModifierState: () => false, ...more })
  const on = (key, more, system = 'linux', selected = false) => keyOf(press(key, more), system, selected)
  const ctrl = { ctrlKey: true }, alt = { altKey: true }, shift = { shiftKey: true }, meta = { metaKey: true }
  assert.equal(on('a'), 'type')
  assert.equal(on('A', shift), 'type')
  assert.deepEqual(on('Enter'), { key: 'Enter' })
  assert.deepEqual(on('Tab', shift), { key: 'Tab', shift: true })
  assert.deepEqual(on('ArrowUp', { ctrlKey: true, altKey: true }), { key: 'ArrowUp', ctrl: true, alt: true })
  assert.deepEqual(on('c', ctrl), { key: 'c', ctrl: true })
  assert.deepEqual(on('x', alt), { key: 'x', alt: true })
  // The way out.
  assert.deepEqual([on(']', ctrl), on('5', ctrl), on(']', ctrl, 'windows'), on(']', ctrl, 'mac')], Array(4).fill('leave'))
  // Copy and paste.
  assert.deepEqual([on('C', { ...ctrl, ...shift }), on('V', { ...ctrl, ...shift }), on('Insert', shift)], ['copy', 'paste', 'paste'])
  assert.deepEqual([on('v', ctrl, 'windows'), on('c', ctrl, 'windows', true)], ['paste', 'copy'])
  assert.deepEqual([on('v', ctrl), on('c', ctrl, 'windows')], [{ key: 'v', ctrl: true }, { key: 'c', ctrl: true }])
  assert.deepEqual([on('c', meta, 'mac'), on('v', meta, 'mac'), on('q', meta, 'mac'), on('v', meta)], ['copy', 'paste', undefined, undefined])
  assert.deepEqual([on('PageUp', shift), on('PageDown', shift), on('PageUp')], ['older', 'newer', { key: 'PageUp' }])
  // The system and the layout of the keyboard.
  assert.deepEqual([on('F4', alt), on('F13'), on('Shift', shift), on('Dead')], Array(4).fill(undefined))
  assert.equal(on('@', { ...ctrl, ...alt, getModifierState: s => s === 'AltGraph' }, 'windows'), 'type')
  assert.equal(on('å', { ...alt, code: 'KeyA' }, 'mac'), 'type')
  assert.deepEqual(on('с', { ...ctrl, code: 'KeyC' }), { key: 'c', ctrl: true }) // Cyrillic
  assert.deepEqual([on('a', { isComposing: true }), on('Process', { keyCode: 229 })], ['type', 'type'])
  assert.deepEqual(['Mozilla/5.0 (Windows NT 10.0; Win64; x64)', 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', 'Mozilla/5.0 (X11; Linux x86_64)'].map(systemOf), ['windows', 'mac', 'linux'])
})

test('a paste with the end of a line is a question', () => {
  assert.deepEqual(['ls', 'ls\n', 'ls\r', 'a\nb'].map(asksFirst), [false, true, true, true])
  assert.deepEqual(pasted('ls\r\n'), { lines: 1, first: 'ls', more: 0 })
  assert.deepEqual(pasted('a\rb\r\nc'), { lines: 3, first: 'a\nb\nc', more: 0 })
  assert.deepEqual(pasted('1\n2\n3\n4\n5\n6\n7'), { lines: 7, first: '1\n2\n3\n4\n5', more: 2 })
  assert.equal(pasted('x'.repeat(200) + '\n').first, 'x'.repeat(120) + '…')
})

// A screen of 80 by 24 with these lines at its top.
const rows = (...texts) => Array.from({ length: 24 }, (_, row) => {
  const l = texts[row] ?? ''
  return { row, runs: typeof l === 'string' ? l ? [run(l)] : [] : l, wraps: false }
})
const screen = (texts, more = {}) => ({ state: 'open', cols: 80, rows: 24, lines: rows(...texts), at: { row: texts.length - 1, col: 6, visible: true }, ...more })

async function open(t, { platform = 'linux', actions = ['watch', 'embed', 'shell', 'terminal'], drawn = screen(['[dev ~]$ ']), start = 'Open Shell' } = {}) {
  const { page, errors } = await desktop(t, platform)
  await page.evaluate(({ actions, drawn }) => {
    const m = window.reply.machines[0]
    m.actions = [...m.actions.filter(a => a !== 'terminal'), ...actions]
    window.send({ vm: { state: 'running', reason: '', health: 'ok' }, controls: { network_blocks: [], actions: null }, log: { text: 'first line\n', replace: true },
      network: { ...window.network, rows: window.network.rows.slice(0, 1) } })
    if (drawn) window.draw(drawn)
  }, { actions, drawn })
  await page.keyboard.press('F5')
  await page.getByRole('button', { name: 'Development', exact: true }).first().click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Open Live View' }).click()
  const dialog = page.getByRole('dialog')
  const button = name => dialog.getByRole('button', { name, exact: true })
  await dialog.locator('.live').getByText('Live', { exact: true }).waitFor()
  const terminal = dialog.getByRole('group', { name: start === 'Open Shell' ? 'Shell of Development' : 'SSH of Development' })
  if (start) {
    await button(start).click()
    await terminal.waitFor()
    if (drawn) await terminal.getByText('[dev ~]$').waitFor()
  }
  return {
    page, errors, dialog, button, terminal,
    lines: terminal.getByRole('log'), draw: part => page.evaluate(x => window.draw(x), part),
    // All input that arrived, in its order. A question above the terminal also changes its size.
    typed: () => page.evaluate(() => window.input.filter(i => !i.size)),
    arrived: n => page.waitForFunction(n => window.input.filter(i => !i.size).length === n, n),
    calls: name => page.evaluate(x => window.calls.filter(c => c.startsWith(x)), name),
    active: dialog.locator('.terminal .state').getByText('Active'),
    question: name => dialog.getByRole('alertdialog', { name }),
  }
}

test('a terminal opens in the place of the log, and the keys go to the machine', async t => {
  const { page, errors, dialog, button, terminal, lines, draw, typed, calls, active } = await open(t)
  const [start] = await calls('StartTerminal')
  assert.match(start, /^StartTerminal dev-1 false \d+ \d+$/)
  const [cols, height] = start.split(' ').slice(3).map(Number)
  assert.ok(cols > 70 && height > 20, start)
  await active.waitFor()
  await dialog.getByText('Ctrl+] leaves the terminal').waitFor()
  assert.equal(await dialog.getByRole('region', { name: 'Console Log' }).count(), 0)
  assert.ok(await button('Open Shell').isEnabled()) // it goes back to the terminal
  assert.ok(await button('Open Terminal').isDisabled())
  assert.equal((await calls('OpenShell')).length, 0)

  await page.keyboard.type('ls')
  await page.keyboard.press('Enter')
  await page.keyboard.press('Control+c')
  await page.keyboard.press('Tab')
  await page.keyboard.press('Escape') // the details stay
  await page.keyboard.press('F5') // nothing is read again
  await page.waitForFunction(() => window.input.some(i => i.key === 'F5'))
  const input = await typed()
  assert.equal(input.map(i => i.text ?? '').join(''), 'ls')
  assert.deepEqual(input.filter(i => i.key), [{ key: 'Enter' }, { key: 'c', ctrl: true }, { key: 'Tab' }, { key: 'Escape' }, { key: 'F5' }])
  assert.equal(await dialog.count(), 1)

  // What the machine prints is only text.
  await draw({ lines: [{ row: 1, runs: [run('<img src=x onerror=alert(1)>', { fg: '1', bold: true })], wraps: false }], at: { row: 2, col: 3, visible: true } })
  await lines.getByText('<img src=x onerror=alert(1)>').waitFor()
  assert.equal(await dialog.locator('.terminal img').count(), 0)
  assert.match(await lines.innerText(), /^\[dev ~\]\$ \n<img src=x/)
  assert.equal(await lines.getAttribute('aria-live'), 'polite')
  assert.equal(await terminal.locator('.cursor').count(), 1)
  assert.deepEqual(errors, [])
})

test('the keys leave the terminal, and come back', async t => {
  const { page, errors, dialog, button, active, typed, arrived } = await open(t)
  await active.waitFor()
  await page.keyboard.press('Control+]')
  const use = button('Use Terminal')
  await use.waitFor()
  assert.ok(await use.evaluate(el => el === document.activeElement))
  assert.deepEqual(await typed(), [])
  assert.equal(await active.count(), 0)
  await page.keyboard.press('Enter')
  await active.waitFor()
  await page.keyboard.type('a')
  await arrived(1)

  // Pressed twice, the key goes to the machine.
  await page.keyboard.press('Control+]')
  await use.waitFor()
  await page.keyboard.press('Control+]')
  await active.waitFor()
  await arrived(2)
  assert.deepEqual((await typed()).at(-1), { key: ']', ctrl: true })

  // The mouse works too. Without the keys, Escape asks about the terminal.
  await dialog.getByRole('button', { name: 'Network Only' }).focus()
  await use.waitFor()
  await dialog.locator('.screen').click()
  await active.waitFor()
  assert.deepEqual(errors, [])
})

test('the programs in a terminal never stop without a question', async t => {
  const { page, errors, dialog, button, terminal, question, calls, active } = await open(t)
  const close = question('Close the terminal of Development?')
  const ends = async () => (await calls('EndTerminal')).length
  // A tab does not close it.
  await dialog.getByRole('tab', { name: 'Details' }).click()
  await dialog.getByRole('tab', { name: 'Live View' }).click()
  await terminal.getByText('[dev ~]$').waitFor()
  assert.equal(await ends(), 0)

  await button('Close Terminal').click()
  await close.getByText('The programs that run in it stop. The machine keeps running.').waitFor()
  await close.getByRole('button', { name: 'Cancel' }).click()
  await active.waitFor()
  // Escape and the close button of the details ask the same.
  await page.keyboard.press('Control+]')
  await button('Use Terminal').waitFor()
  await page.keyboard.press('Escape')
  await close.waitFor()
  await page.keyboard.press('Escape')
  await close.waitFor({ state: 'detached' })
  assert.equal(await dialog.count(), 1)
  await dialog.locator('.dialog-title').getByRole('button', { name: /^Close/ }).click()
  await close.waitFor()
  assert.equal(await ends(), 0)
  await close.getByRole('button', { name: 'Close Terminal' }).click()
  await dialog.waitFor({ state: 'detached' })
  assert.deepEqual(await calls('EndTerminal'), ['EndTerminal t-1'])
  assert.deepEqual(errors, [])
})

test('a paste of lines is a question first', async t => {
  const { page, errors, dialog, question, typed, arrived, active, button } = await open(t, { platform: 'windows' })
  const clip = text => page.evaluate(x => { window.clip = x }, text)
  await active.waitFor()
  await clip('echo one')
  await page.keyboard.press('Control+v')
  await arrived(1)
  assert.deepEqual(await typed(), [{ paste: 'echo one' }])

  await clip('rm -r x\nls\n')
  await page.keyboard.press('Control+v')
  const two = question('Paste 2 lines?')
  await two.getByText('Each line can run as a command in Development at once.').waitFor()
  assert.equal(await two.locator('pre').innerText(), 'rm -r x\nls')
  assert.ok(await inView(two.getByRole('button', { name: 'Paste' })))
  await two.getByRole('button', { name: 'Cancel' }).click()
  await active.waitFor()
  assert.equal((await typed()).length, 1)
  await page.keyboard.press('Control+v')
  await two.getByRole('button', { name: 'Paste' }).click()
  await arrived(2)
  assert.deepEqual((await typed()).at(-1), { paste: 'rm -r x\nls\n' })
  await active.waitFor()

  await clip('ls\n')
  await page.keyboard.press('Control+v')
  await question('Paste a line and its end?').getByText('It can run as a command in Development at once.').waitFor()
  await page.keyboard.press('Escape')
  await active.waitFor()
  await clip('x'.repeat(256 * 1024 + 1))
  await page.keyboard.press('Control+v')
  await dialog.getByRole('alert').getByText('The text is longer than 256 KiB. Nothing was pasted.').waitFor()
  assert.equal((await typed()).length, 2)
  // The note stays when the terminal gets its new size, and goes with the next input.
  await page.waitForTimeout(250)
  assert.equal(await dialog.getByRole('alert').count(), 1)
  await page.keyboard.type('a')
  await dialog.getByRole('alert').waitFor({ state: 'detached' })
  assert.equal(await button('Use Terminal').count(), 0)
  assert.deepEqual(errors, [])
})

test('a selection copies the text of the lines', async t => {
  const long = { row: 1, runs: [run('a long li')], wraps: true }, rest = { row: 2, runs: [run('ne    ')], wraps: false }
  const { page, errors, lines, active, typed, arrived } = await open(t, { platform: 'windows' })
  await active.waitFor()
  await page.evaluate(x => window.draw(x), { lines: [long, rest] })
  await lines.getByText('a long li').waitFor()
  const select = () => lines.evaluate(el => {
    const range = document.createRange()
    range.setStart(el.children[1].querySelector('span').firstChild, 2)
    range.setEndAfter(el.children[2].lastChild)
    getSelection().removeAllRanges()
    getSelection().addRange(range)
  })
  await select()
  await page.keyboard.press('Control+c')
  await page.waitForFunction(() => window.actions.length)
  assert.deepEqual(await page.evaluate(() => window.actions), ['copy long line'])
  // Without a selection, the same key interrupts the program.
  await page.keyboard.press('Control+c')
  await arrived(1)
  assert.deepEqual(await typed(), [{ key: 'c', ctrl: true }])
  assert.deepEqual(errors, [])
})

test('earlier lines, and a program with the whole screen', async t => {
  const { page, errors, button, terminal, draw, typed, arrived, active } = await open(t)
  await active.waitFor()
  await page.keyboard.press('Shift+PageUp')
  await arrived(1)
  assert.deepEqual(await typed(), [{ scroll: 23 }])
  await draw({ lines: rows('an old line'), history: 90, back: 23, at: { row: 0, col: 0, visible: true } })
  await terminal.getByText('an old line').waitFor()
  assert.equal(await terminal.locator('.cursor').count(), 0)
  await button('Latest').click()
  await arrived(2)
  assert.deepEqual((await typed()).at(-1), { scroll: -23 })
  await draw({ lines: rows('editor'), history: 90, back: 0, full_screen: true })
  await terminal.getByText('editor').waitFor()
  await button('Latest').waitFor({ state: 'detached' })
  await page.keyboard.press('Shift+PageUp')
  await arrived(3)
  assert.deepEqual((await typed()).at(-1), { key: 'PageUp', shift: true })
  const box = await terminal.boundingBox()
  await page.mouse.move(box.x + 50, box.y + 50)
  await page.mouse.wheel(0, 51)
  await arrived(4)
  assert.deepEqual((await typed()).at(-1), { scroll: -3 })
  assert.deepEqual(errors, [])
})

test('the input keeps its order while a request is pending', async t => {
  const { page, errors, typed, arrived, active } = await open(t)
  await active.waitFor()
  await page.evaluate(() => {
    const send = window.answers.TypeInTerminal
    window.answers.TypeInTerminal = async (...args) => {
      await new Promise(done => { window.finish = done })
      return send(...args)
    }
  })
  await page.keyboard.type('a')
  await page.waitForFunction(() => window.finish)
  await page.keyboard.type('bcd')
  await page.keyboard.press('Enter')
  await page.keyboard.type('e')
  const before = (await page.evaluate(() => window.calls.filter(c => c.startsWith('TypeInTerminal')))).length
  assert.equal(before, 1)
  await page.evaluate(() => { const go = window.finish; window.finish = undefined; go() })
  await page.waitForFunction(() => window.finish)
  await page.evaluate(() => window.finish())
  await arrived(4)
  assert.deepEqual(await typed(), [{ text: 'a' }, { text: 'bcd' }, { key: 'Enter' }, { text: 'e' }])
  assert.deepEqual(errors, [])
})

test('a terminal that ends says why', async t => {
  const { page, errors, dialog, button, terminal, draw, calls, active } = await open(t)
  await active.waitFor()
  await draw({ state: 'ended', message: 'The shell in Development ended.' })
  await dialog.getByRole('region', { name: 'Console Log' }).getByText('first line').waitFor()
  await dialog.getByRole('status').getByText('The shell in Development ended.').waitFor()
  assert.equal(await terminal.count(), 0)

  // The reason of a failure stays with the last screen.
  await page.evaluate(x => { window.screens = [x] }, screen(['[dev ~]$ ']))
  await button('Open Shell').click()
  await terminal.getByText('[dev ~]$').waitFor()
  await draw({ state: 'failed', message: 'The connection to the host ended. The programs in this terminal stop. Desktop cannot confirm that they have.' })
  await dialog.getByRole('alert').getByText('The connection to the host ended.').waitFor()
  await terminal.getByText('[dev ~]$').waitFor()
  assert.equal(await active.count(), 0)
  assert.equal(await button('Use Terminal').count(), 0)
  await new Promise(done => setTimeout(done, 200))
  assert.equal((await calls('StartTerminal')).length, 2) // nothing starts again by itself
  await button('Close Terminal').click() // there is nothing to stop
  await dialog.getByRole('region', { name: 'Console Log' }).waitFor()
  assert.ok(await button('Open Shell').evaluate(el => el === document.activeElement))

  // Without a screen, there is only the reason.
  await page.evaluate(() => { window.screens = [{ state: 'failed', message: 'The terminal of Development did not open. Access denied.', cols: 0, rows: 0 }] })
  await button('Open Shell').click()
  await dialog.getByRole('alert').getByText('did not open. Access denied.').waitFor()
  await dialog.getByRole('region', { name: 'Console Log' }).waitFor()
  await page.evaluate(() => { window.answers.StartTerminal = () => ({ id: '', error: 'The Scuro agent in the image workbench is too old to open a shell.', command: '', rebuild: 'workbench', restart: false }) })
  await button('Open Shell').click()
  await dialog.getByRole('alert').getByText('is too old to open a shell').waitFor()
  assert.deepEqual(errors, [])
})

test('SSH and the shell are two things', async t => {
  const { page, errors, dialog, button, calls, active } = await open(t, { start: 'Open Terminal' })
  await active.waitFor()
  assert.match((await calls('StartTerminal'))[0], /^StartTerminal dev-1 true /)
  await dialog.getByRole('heading', { name: 'SSH', exact: true }).waitFor()
  assert.ok(await button('Open Shell').isDisabled())
  // In another tab, each opens in a window of its own.
  await dialog.getByRole('tab', { name: 'Details' }).click()
  await button('Open Shell').click()
  await page.waitForFunction(() => window.calls.includes('OpenShell dev-1'))
  assert.equal((await calls('StartTerminal')).length, 1)
  assert.deepEqual(errors, [])
})

test('a Scuro without this terminal opens a window', async t => {
  const { page, errors, button, calls } = await open(t, { actions: ['watch', 'shell'], drawn: null, start: '' })
  await button('Open Shell').click()
  await page.waitForFunction(() => window.calls.includes('OpenShell dev-1'))
  assert.deepEqual(await calls('StartTerminal'), [])
  assert.deepEqual(errors, [])
})

test('the terminal follows the size of the window', async t => {
  const { page, errors, dialog, button, active, terminal } = await open(t)
  await active.waitFor()
  const fits = () => dialog.evaluate(el => el.scrollWidth <= el.clientWidth && el.scrollHeight <= el.clientHeight)
  await button('Terminal Only').click()
  await page.waitForFunction(() => window.input.some(i => i.size))
  const wide = await page.evaluate(() => window.input.findLast(i => i.size).size)
  assert.ok(wide.cols > 90, JSON.stringify(wide))
  assert.ok(await fits())
  // The sizes of a drag do not pile up.
  const box = await terminal.boundingBox()
  await page.setViewportSize({ width: 740, height: 520 })
  await page.waitForFunction(was => window.input.findLast(i => i.size).size.cols < was, wide.cols)
  assert.ok((await terminal.boundingBox()).width < box.width)
  for (const name of ['Balanced', 'Terminal Only']) {
    await button(name).click()
    await dialog.locator('.terminal').waitFor()
    assert.ok(await fits(), name)
  }
  await button('Network Only').click()
  assert.equal(await dialog.locator('.terminal').count(), 0)
  await button('Open Shell').click() // it shows the terminal that runs
  await active.waitFor()
  assert.deepEqual(errors, [])
})
