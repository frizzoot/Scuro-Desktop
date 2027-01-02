import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'
import { addLog, blockText, evidence, gauges, hold, logSize, logState, newest, noCounters, standing } from '../src/live.ts'

const row = (site, seq, dest, result, tone, read = false, extra = {}) =>
  ({ site, seq, dest, result, tone, read, full: false, block: false, note: '', request: false, count: 1, last: 1700000000 + seq, ...extra })
const network = (...rows) => ({ error: null, missing: '', since: 1700000000, epoch: 'e', seq: Math.max(...rows.map(r => r.seq)), dropped: 0, events: [], rows })
const use = (used = { cpu_percent: 37, memory_mib: 2048, memory_total_mib: 8192, scratch_mib: 1000, scratch_total_mib: 1024, vault_mib: 1, vault_total_mib: 16384 }, reason = '') =>
  ({ allocated: { vcpus: 4, memory_mib: 8192, scratch_mib: 1024, vault_mib: 16384 }, used, reason })
const begin = {
  vm: { state: 'running', reason: '', health: 'ok' }, use: use(),
  network: network(row('files', 9, 'files.example.org:443', 'No rule for this destination', 'warning', true), row('deb', 8, 'deb.debian.org:443', 'Allowed', 'ok')),
  budget: { limited: false, state: '', resets_at: null, counters: [], more: 0 },
  controls: { network_blocks: [], actions: null },
  log: { text: 'first line\n', replace: true },
}

test('a console log that cannot be read says so', () => {
  assert.equal(logState('', true), '')
  assert.equal(logState('The log cannot be read', true), 'Old output: The log cannot be read')
  assert.equal(logState('The log cannot be read', false), 'Log unavailable: The log cannot be read')
})

test('the console log keeps its blocks and its newest text', () => {
  let blocks = addLog([], 'one\n')
  blocks = addLog(blocks, 'tw')
  blocks = addLog(blocks, 'o\n')
  assert.deepEqual(blocks, [{ id: 0, text: 'one\ntwo\n' }])
  const line = 'x'.repeat(99) + '\n'
  blocks = addLog(blocks, line.repeat(200))
  assert.ok(blocks.length > 1 && blocks.every(b => b.text.endsWith('\n')))
  assert.equal(new Set(blocks.map(b => b.id)).size, blocks.length)
  const first = blocks[0]
  assert.equal(addLog(blocks, 'end\n')[0], first) // an old block is not drawn again
  for (let i = 0; i < 40; i++) blocks = addLog(blocks, line.repeat(100))
  assert.ok(blocks.reduce((sum, b) => sum + b.text.length, 0) <= logSize)
  assert.equal(new Set(blocks.map(b => b.id)).size, blocks.length)
  assert.equal(addLog([], 'y'.repeat(50000)).length, 1) // one long line
  assert.deepEqual(addLog([], ''), [])
})

test('rows that are in use keep their places', () => {
  const a = row('a', 1, 'a:443', 'No rule', 'warning'), b = row('b', 2, 'b:443', 'No rule', 'warning')
  const held = newest([a, b])
  assert.deepEqual(held.map(k => k.row.site), ['b', 'a'])
  const next = newest([{ ...a, seq: 4, last: a.last + 9, count: 5 }, b, row('c', 3, 'c:443', 'No rule', 'warning')])
  assert.deepEqual(hold(undefined, next).rows.map(k => k.row.site), ['a', 'c', 'b'])
  const kept = hold(held, next)
  assert.deepEqual(kept.rows.map(k => [k.row.site, k.row.count]), [['b', 1], ['a', 5]])
  assert.equal(kept.more, 1)
  assert.deepEqual(hold([], next), { rows: next, more: 0 })
  assert.equal(new Set(newest([a, { ...a }]).map(k => k.key)).size, 2)
})

test('an unknown value is never zero', () => {
  const values = (...args) => gauges(...args).map(g => [g.name, g.text, g.tone])
  assert.deepEqual(values(use()), [['CPU', '37% of 4 CPUs', ''], ['Memory', '2 GiB of 8 GiB', ''], ['Scratch Disk', '1,000 MiB of 1 GiB', 'error'], ['Vault', '1 MiB of 16 GiB', '']])
  const none = gauges(use(null, 'no_agent'))
  assert.ok(none.every(g => g.part === undefined && g.text.startsWith('Not known · ')))
  assert.equal(gauges(use({ ...use().used, cpu_percent: null }))[0].text, 'Waiting… · 4 CPUs')
  assert.deepEqual(gauges(undefined), [])
  const limit = { limited: true, state: 'unknown', resets_at: null, more: 0, counters: [{ scope: 'vm', direction: 'upload', used_bytes: null, limit_bytes: 100 }] }
  assert.deepEqual(values(use(), limit).at(-1), ['Data Budget', 'Not known', 'warning'])
  // A limit for each site has no counters before the first connection.
  const unused = { ...limit, state: 'ok', counters: [] }
  assert.deepEqual([values(use(), unused).at(-1), noCounters(unused)], [['Data Budget', 'None used yet', ''], 'None used yet'])
  const lost = { ...limit, counters: [] }
  assert.deepEqual([values(use(), lost).at(-1), noCounters(lost)], [['Data Budget', 'Not known', 'warning'], 'Use not known'])
  assert.deepEqual(values(use(), { ...limit, state: 'spent', counters: [{ ...limit.counters[0], used_bytes: 120 }] }).at(-1), ['Data Budget', '100% used', 'error'])
  assert.equal(gauges(use(), { ...limit, state: 'near', counters: [{ ...limit.counters[0], used_bytes: 99.9 }] }).at(-1).text, '99% used')
})

test('one sentence says what the user has to know', () => {
  const on = { state: 'live', reason: '', again: false, blocks: [], vm: begin.vm, use: begin.use }
  const say = more => standing({ ...on, ...more }, 'dev')
  assert.deepEqual([say({}).mark, say({}).text], ['Live', ''])
  assert.equal(say({ state: 'lost', reason: 'The service does not answer' }).text, 'The service does not answer. Desktop connects again. The values are old.')
  assert.equal(say({ state: 'lost', reason: 'No.', vm: undefined }).text, 'No. Desktop connects again.')
  assert.match(say({ state: 'ended' }).text, /^dev stopped\./)
  assert.match(say({ state: 'ended', again: true }).text, /started again/)
  assert.match(say({ blocks: ['vm'], vm: { state: 'paused' } }).text, /^The network is blocked until you restore it/)
  assert.equal(blockText(['host', 'user', 'vm']), 'The network is blocked for this host, all your machines and this machine.')
  assert.equal(say({ use: use(null, 'no_reply') }).text, 'The guest does not answer, so its use is not known.')
  const budget = { limited: true, state: 'spent', resets_at: null, counters: [], more: 0 }
  assert.equal(say({ budget }).text, 'The data budget is used up. It begins again when the machine starts again.')
  assert.equal(say({ budget }).limited, true)
})

test('only the record after the review is evidence', () => {
  const mark = { action: 'read', site: 'files', epoch: 'e', seq: 9, dropped: 0, unsaved: false }
  const say = (...rows) => evidence(mark, network(...rows))?.text
  assert.equal(say(row('files', 9, 'f', 'No rule', 'warning')), 'Rule applied')
  assert.equal(say(row('files', 10, 'f', 'Allowed', 'ok')), 'New connection observed')
  assert.equal(say(row('files', 10, 'f', 'No rule', 'warning')), 'No new connection since the review')
  assert.equal(say(row('other', 10, 'f', 'Allowed', 'ok')), 'Rule applied')
  assert.equal(evidence({ ...mark, epoch: 'before' }, network(row('files', 10, 'f', 'Allowed', 'ok'))).text, 'Rule applied')
  assert.equal(evidence(undefined, network(row('files', 10, 'f', 'Allowed', 'ok'))), undefined)
})

async function open(t, blocks = []) {
  const { page, errors } = await desktop(t)
  await page.evaluate(({ begin, blocks }) => {
    window.reply.machines[0].actions.push('watch', blocks.length ? 'restore-network' : 'block-network')
    window.reply.machines[0].network_blocks = blocks
    window.send(begin)
  }, { begin, blocks })
  await page.keyboard.press('Control+r')
  await page.getByRole('button', { name: 'Development', exact: true }).first().click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Open Live View' }).click()
  const dialog = page.getByRole('dialog')
  const live = dialog.locator('.live')
  await live.getByText('Live', { exact: true }).waitFor()
  return {
    page, errors, dialog, live, button: name => dialog.getByRole('button', { name, exact: true }),
    send: part => page.evaluate(x => window.send(x), part), called: name => page.evaluate(x => window.calls.filter(c => c.startsWith(x)), name),
    blocked: live.getByRole('region', { name: 'Blocked Requests' }), log: live.getByRole('region', { name: 'Console Log' }),
  }
}

test('Live View shows each change, and keeps the last values', async t => {
  const { page, errors, dialog, live, send, called, blocked, log, button } = await open(t)
  assert.equal(await dialog.getByRole('tab', { name: 'Live View' }).getAttribute('aria-selected'), 'true')
  await live.getByText('37% of 4 CPUs').waitFor()
  await live.getByText('local@workstation').waitFor()
  await blocked.getByText('files.example.org:443').waitFor()
  await live.getByRole('region', { name: 'Recent Activity' }).getByText('deb.debian.org:443').waitFor()
  await log.getByText('first line').waitFor()
  await send({ log: { text: '<b>second</b>\n', replace: false }, use: use({ ...use().used, cpu_percent: 80 }) })
  await live.getByText('80% of 4 CPUs').waitFor()
  assert.equal(await log.innerText(), 'first line\n<b>second</b>\n')

  await send({ state: 'lost', reason: 'The Scuro service does not answer.' })
  await live.getByText('Not Connected').waitFor()
  await live.getByText('The values are old.').waitFor()
  await live.getByText('80% of 4 CPUs').waitFor()
  assert.ok(await button('Allow Read-Only files.example.org:443').isDisabled())
  await send({ state: 'live' })
  await live.getByText('Live', { exact: true }).waitFor()

  // The details and the other tabs ask for nothing.
  await dialog.getByRole('tab', { name: 'Details' }).click()
  await send({ use: use({ ...use().used, cpu_percent: 5 }) })
  await dialog.getByRole('tab', { name: 'Live View' }).click()
  await live.getByText('5% of 4 CPUs').waitFor()
  assert.equal((await called('EndLive')).length, 0)
  await page.keyboard.press('Escape')
  await page.waitForFunction(() => window.calls.includes('EndLive dev-1'))
  assert.equal((await called('EndLive')).length, 1)
  assert.deepEqual(errors, [])
})

test('a list does not move while the user is at it', async t => {
  const { page, errors, live, send, blocked } = await open(t)
  await blocked.getByText('files.example.org:443').hover()
  await send({ network: network(row('new', 12, 'new.example.org:443', 'No rule for this destination', 'warning', true), row('files', 10, 'files.example.org:443', 'No rule for this destination', 'warning', true, { count: 3 })) })
  await blocked.getByText('3 times').waitFor()
  assert.equal(await blocked.locator('li').count(), 1)
  await live.getByRole('button', { name: '1 New' }).click()
  await blocked.getByText('new.example.org:443').waitFor()
  // A list without rows shows the first one at once.
  await send({ network: network(row('x', 30, 'x.example.org:443', 'Allowed', 'ok')) })
  await live.getByText('x.example.org:443').hover()
  await page.mouse.move(5, 5)
  await blocked.evaluate(el => el.blur())
  await send({ network: network(row('last', 20, 'last.example.org:443', 'No rule for this destination', 'warning', true)) })
  await blocked.getByText('last.example.org:443').waitFor()
  assert.equal(await blocked.locator('li').count(), 1)
  assert.deepEqual(errors, [])
})

test('the log follows its end until the user scrolls up', async t => {
  const { errors, send, log, button } = await open(t)
  const end = () => log.evaluate(el => el.scrollHeight - el.scrollTop - el.clientHeight < 3)
  const lines = (from, n) => Array.from({ length: n }, (_, i) => 'line ' + (from + i) + '\n').join('')
  await send({ log: { text: lines(0, 300), replace: false } })
  await log.getByText('line 299').waitFor()
  assert.ok(await end())
  await log.evaluate(el => { el.scrollTop = 100 })
  await button('Latest').waitFor()
  await send({ log: { text: lines(300, 10), replace: false } })
  await log.getByText('line 309').waitFor()
  assert.equal(await log.evaluate(el => el.scrollTop), 100)
  await button('Latest').click()
  assert.ok(await end())
  await button('Latest').waitFor({ state: 'detached' })
  assert.deepEqual(errors, [])
})

test('the layouts use the whole width, and the divider moves with the keyboard', async t => {
  const { page, errors, live, button, log, blocked } = await open(t)
  const divider = live.getByRole('separator', { name: 'Divider' })
  const width = async () => Math.round((await log.boundingBox()).width)
  const half = await width()
  await divider.focus()
  await page.keyboard.press('ArrowLeft')
  assert.equal(await divider.getAttribute('aria-valuenow'), '45')
  assert.ok(await width() < half)
  const box = await divider.boundingBox()
  await page.mouse.move(box.x + 3, box.y + 50)
  await page.mouse.down()
  await page.mouse.move(box.x + 120, box.y + 50)
  await page.mouse.up()
  assert.ok(await width() > half)
  await divider.dblclick()
  assert.equal(await width(), half)
  await button('Console Log Only').click()
  assert.equal(await blocked.count(), 0)
  assert.ok(await width() > half * 1.9)
  await button('Network Only').click()
  assert.equal(await log.count(), 0)
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Development', exact: true }).first().click()
  await page.getByRole('tab', { name: 'Live View' }).click()
  assert.equal(await button('Network Only').getAttribute('aria-pressed'), 'true')
  for (const size of [{ width: 1024, height: 680 }, { width: 740, height: 520 }]) {
    await page.setViewportSize(size)
    for (const name of ['Balanced', 'Network Only', 'Console Log Only']) {
      await button(name).click()
      assert.ok(await page.getByRole('dialog').evaluate(el => el.scrollWidth <= el.clientWidth && el.scrollHeight <= el.clientHeight), name)
    }
  }
  assert.deepEqual(errors, [])
})

test('a blocked site gets a reviewed rule in Live View, and the record shows the result', async t => {
  const { page, errors, dialog, live, send, button } = await open(t)
  await page.evaluate(() => {
    window.answers.ReviewRule = () => ({ error: '', problems: null, token: 'r-1', live: true, now: [{ kind: 'added', text: 'egress to files.example.org:443 (read-only)' }], next: [], unclear: false, only_removes: false, rule: 'files.example.org:443', live_only: false })
    window.answers.ApplyPolicy = () => ({ status: 'done', message: 'The rule is applied.', name: 'dev', comparison: null })
  })
  const allow = button('Allow Read-Only files.example.org:443')
  await allow.click()
  await dialog.getByText('Scuro does not verify who operates this site').waitFor()
  assert.deepEqual(await page.evaluate(() => window.calls.filter(c => c.startsWith('ReviewRule'))), ['ReviewRule files read'])
  await button('Cancel').click()
  await live.getByText('Blocked Requests').waitFor()
  assert.ok(await allow.evaluate(el => el === document.activeElement))
  assert.equal(await live.getByText('Rule applied').count(), 0)

  await allow.click()
  await button('Apply Now').click()
  await live.getByText('Rule applied').waitFor()
  await live.getByText('first line').waitFor() // the values stayed
  await live.getByText('Try the request again in the machine.').waitFor()
  await send({ network: network(row('files-ok', 10, 'files.example.org:443', 'Allowed', 'ok', false, { site: 'files' }), begin.network.rows[0]) })
  await live.getByText('New connection observed').waitFor()
  assert.equal((await page.evaluate(() => window.calls.filter(c => c === 'EndLive dev-1'))).length, 0)
  assert.deepEqual(errors, [])
})

test('the network of one machine is blocked after a question, and restored at once', async t => {
  const { page, errors, dialog, live, send, button } = await open(t)
  await button('Block Network').click()
  const question = dialog.getByRole('alertdialog', { name: 'Block Network of Development' })
  await question.getByText('Logins, commands and copies from this host still work.').waitFor()
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('BlockNetwork')).length), 0)
  await question.getByRole('button', { name: 'Cancel' }).click()
  assert.ok(await button('Block Network').evaluate(el => el === document.activeElement))
  await button('Block Network').click()
  await page.evaluate(() => {
    const m = window.reply.machines[0]
    m.actions = m.actions.map(a => a === 'block-network' ? 'restore-network' : a)
    m.network_blocks = ['vm']
  })
  await question.getByRole('button', { name: 'Block Network' }).click()
  await send({ controls: { network_blocks: ['vm'], actions: null } })
  await button('Restore Network').waitFor()
  await live.getByText('The network is blocked until you restore it or the machine stops.').waitFor()
  await dialog.getByRole('tab', { name: 'Details' }).click()
  await dialog.locator('#machine-section-machine').getByText('Blocked', { exact: true }).waitFor()
  // Somebody restored it outside Desktop, and blocked it again.
  await dialog.getByRole('tab', { name: 'Live View' }).click()
  await send({ controls: { network_blocks: [], actions: null } })
  await button('Block Network').waitFor()
  await send({ controls: { network_blocks: ['vm'], actions: null } })
  await button('Restore Network').click()
  assert.equal(await dialog.getByRole('alertdialog').count(), 0)
  await page.waitForFunction(() => window.calls.includes('BlockNetwork dev-1 false'))
  assert.deepEqual(await page.evaluate(() => window.calls.filter(c => c.startsWith('BlockNetwork'))), ['BlockNetwork dev-1 true', 'BlockNetwork dev-1 false'])
  assert.deepEqual(errors, [])
})

test('the end of a machine keeps its last values, and a new start opens in Live View', async t => {
  const { page, errors, dialog, live, send, button } = await open(t)
  await page.evaluate(() => {
    const m = window.reply.machines[0]
    Object.assign(m, { state: 'stopped', actions: ['start', 'edit', 'save', 'label', 'remove'] })
  })
  const ended = { state: 'ended', vm: { state: 'stopped', reason: '', health: '' } }
  await send({ vm: { state: 'stopping', reason: '', health: '' }, use: use(null, 'stopping') })
  await live.getByText('This host stops Development.').waitFor()
  await send(ended)
  await live.getByText('Development stopped. These are its last values.').waitFor()
  await button('Start').waitFor() // the lists were read again
  await live.getByText('first line').waitFor()
  await live.getByText('37% of 4 CPUs').waitFor()
  assert.equal(await dialog.getByRole('tab', { name: 'Network Activity' }).count(), 0)
  assert.ok(await button('Allow Read-Only files.example.org:443').isDisabled())

  await send({ ...ended, again: true })
  await live.getByText('the machine started again').waitFor()
  await page.evaluate(() => {
    Object.assign(window.reply.machines[0], { ref: 'dev-2', state: 'running', actions: ['logs', 'stop', 'watch', 'block-network'] })
    window.lives = [{ log: { text: 'second start\n', replace: true } }]
  })
  await button('Watch New Start').click()
  await live.getByText('second start').waitFor()
  assert.equal(await dialog.getByRole('tab', { name: 'Live View' }).getAttribute('aria-selected'), 'true')
  assert.equal(await live.getByText('first line').count(), 0)
  assert.deepEqual(errors, [])
})

test('no action can reach a start of the machine that is not on screen', async t => {
  const { page, errors, live, send, button, called } = await open(t)
  await page.evaluate(() => Object.assign(window.reply.machines[0], { ref: 'dev-2' }))
  await button('Stop').click()
  await page.getByRole('alertdialog').waitFor()
  await send({ state: 'ended', again: true })
  await live.getByText('the machine started again').waitFor()
  assert.equal(await page.getByRole('alertdialog').count(), 0) // the question was about the old start
  const actions = page.getByRole('group', { name: 'Actions', exact: true }).getByRole('button')
  assert.ok(await actions.count() > 3)
  for (const b of await actions.all()) assert.ok(await b.isDisabled(), await b.innerText())
  assert.equal(await button('Stop').getAttribute('title'), 'Select Watch New Start in Live View first')
  assert.equal((await called('Change')).length, 0)
  await page.evaluate(() => { window.lives = [{ log: { text: 'second start\n', replace: true } }] })
  await button('Watch New Start').click()
  await live.getByText('second start').waitFor()
  assert.ok(await button('Stop').isEnabled())
  assert.deepEqual(errors, [])
})

test('Live View shows an unknown budget and an old console log', async t => {
  const { errors, live, send, log } = await open(t)
  const budget = { limited: true, state: 'ok', resets_at: null, counters: [], more: 0 }
  const list = live.getByRole('region', { name: 'Data Budget' })
  await send({ budget })
  await list.getByText('None used yet').waitFor()
  await send({ budget: { ...budget, state: 'unknown' }, log_problem: 'The log cannot be read' })
  await list.getByText('Use not known').waitFor()
  assert.equal(await list.getByText('None used yet').count(), 0)
  await live.getByText('Old output: The log cannot be read').waitFor()
  await log.getByText('first line').waitFor()
  await send({})
  await live.getByText('Old output: The log cannot be read').waitFor({ state: 'detached' })
  assert.deepEqual(errors, [])
})

test('a request that fails ends the live status until it works again', async t => {
  const { page, errors, live, button } = await open(t)
  const shows = async (mark, { old, reviews, says = '' }) => {
    await live.getByText(mark, { exact: true }).waitFor()
    assert.deepEqual({
      mark: await live.locator('.standing .state').innerText(), old: await live.evaluate(el => el.classList.contains('old')),
      time: await live.locator('.standing small br').count() > 0, reviews: await button('Allow Read-Only files.example.org:443').isEnabled(),
      says: await live.getByRole('status').first().innerText(), use: await live.getByText('37% of 4 CPUs').count(), block: await button('Block Network').isEnabled(),
    }, { mark, old, time: old, reviews, says, use: 1, block: true })
  }
  await shows('Live', { old: false, reviews: true })
  const gone = 'This machine changed since the last read. Review it again.'
  for (const says of ['Live View needs a running machine.', 'Desktop could not read the live status.']) {
    await page.waitForTimeout(250) // the next request waits for news
    await page.evaluate(message => {
      window.works ??= window.answers.Live
      window.answers.Live = async () => {
        if (message.startsWith('Desktop')) throw new Error('the call was lost')
        return { error: { kind: 'retry', message } }
      }
      window.send({ log: null }) // the request that waits is answered, and the next one fails
    }, says)
    await shows('Not Connected', { old: true, reviews: false, says: says + ' The values are old.' })

    // The retry is pending, and the machine of the old host is gone.
    await page.evaluate(() => { window.answers.Live = () => new Promise(done => { window.answer = done }) })
    await button('Try Again').click()
    await shows('Connecting', { old: true, reviews: false })
    await page.evaluate(message => window.answer({ error: { kind: 'gone', message } }), gone)
    await shows('Not Connected', { old: true, reviews: false, says: gone + ' The values are old.' })

    await page.evaluate(() => { window.answers.Live = window.works })
    await button('Try Again').click()
    await shows('Live', { old: false, reviews: true })
  }
  // An answer that comes after the view was closed changes nothing.
  await page.evaluate(() => { window.answers.Live = () => new Promise(done => { window.answer = done }); window.send({ log: null }) })
  await page.waitForFunction(() => window.answer)
  await page.keyboard.press('Escape')
  await page.waitForFunction(() => window.calls.includes('EndLive dev-1'))
  await page.evaluate(() => window.answer({ error: { kind: 'gone', message: 'late' } }))
  assert.equal(await page.getByText('late').count(), 0)
  assert.deepEqual(errors, [])
})
