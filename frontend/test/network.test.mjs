import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

async function open(t) {
  const { page, errors } = await desktop(t)
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  const dialog = page.getByRole('dialog')
  const box = dialog.locator('.network')
  const tab = name => dialog.getByRole('tab', { name, exact: true })
  await tab('Network Activity').waitFor()
  return {
    page, errors, dialog, box, tab, show: () => tab('Network Activity').click(), refresh: box.getByRole('button', { name: 'Refresh Network Activity' }),
    reads: () => page.evaluate(() => window.calls.filter(c => c === 'NetworkActivity dev-1').length),
  }
}

test('network activity is read only when the user asks', async t => {
  const { page, errors, box, refresh, reads, show, tab } = await open(t)
  assert.equal(await reads(), 0)
  await show()
  await box.getByText('No rule for this destination').waitFor()
  assert.equal(await reads(), 1)
  await box.getByText('<b>api.example.com</b>:443').waitFor() // text from the guest stays text
  await box.getByText('too many new connections (2)').waitFor()
  assert.equal(await box.locator('h4').first().innerText(), 'Blocked') // what needs attention is first
  await box.getByText('Request blocked: Method not allowed').waitFor()
  assert.equal(await box.getByText('old row').count(), 0)
  await tab('Details').click()
  await show()
  assert.equal(await reads(), 1)

  await page.evaluate(() => { window.network = { ...window.network, rows: [], dropped: 3 } })
  await refresh.click()
  await box.getByText('No recorded activity to show.').waitFor()
  await box.getByText('removed 3 old rows').waitFor()
  await box.getByText('too many new connections (2)').waitFor() // also without a row
  assert.equal(await reads(), 2)
  assert.doesNotMatch(await page.evaluate(() => JSON.stringify({ ...localStorage })), /example/)
  assert.deepEqual(errors, [])
})

test('an older Scuro shows its refusals, and an error shows its reason', async t => {
  const { page, errors, box, refresh, show } = await open(t)
  await page.evaluate(() => { window.network = { error: null, missing: 'This version of Scuro does not record network activity.', rows: null, events: null } })
  await show()
  await box.getByText('does not record').waitFor()
  await box.getByText('example.com:443').waitFor()
  await page.evaluate(() => { window.details = { ...window.details, denied: [{ ...window.details.denied[0], dest: 'later.example.com:443' }] } })
  await refresh.click()
  await box.getByText('later.example.com:443').waitFor()

  await page.keyboard.press('Escape')
  await page.evaluate(() => { window.network = { error: { kind: 'retry', message: 'The machine belongs to another user.' }, missing: '', rows: null, events: null } })
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  await show()
  await box.getByText('another user').waitFor()
  assert.equal(await box.getByText('example.com:443').count(), 0)
  await refresh.waitFor()
  assert.deepEqual(errors, [])
})

test('a refused site gets a reviewed rule, and the record shows a new connection', async t => {
  const { page, errors, dialog, box, refresh, show } = await open(t)
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    window.answers.ReviewRule = () => ({ error: '', problems: null, token: 'r-1', live: true, now: [{ kind: 'added', text: 'egress to files.example.org:443 (read-only)' }], next: [], unclear: false, only_removes: false, rule: 'files.example.org:443', live_only: false })
    window.answers.ApplyPolicy = () => window.outcome
    window.outcome = { status: 'rejected', message: 'Nothing was applied. Another action runs.', name: 'dev', comparison: null }
  })
  await show()
  const review = button('Allow Read-Only files.example.org:443')
  await review.waitFor()
  assert.equal(await dialog.getByRole('button', { name: /^Allow / }).count(), 2)
  await review.click()
  await dialog.getByText('Scuro does not verify who operates this site').waitFor()
  await dialog.getByText('None. The next start already allows this.').waitFor()
  await dialog.getByText('Other changes that wait for the next start stay as they are.').waitFor()
  await button('Cancel').click()
  await box.getByText('No rule for this destination').waitFor() // still open, and not read again
  assert.ok(await review.evaluate(el => el === document.activeElement))

  // A refusal keeps the review on screen, but it cannot be sent again.
  await review.click()
  await button('Apply Now').click()
  await dialog.getByText('Another action runs.').waitFor()
  assert.equal(await button('Apply Now').count(), 0)
  await button('Review Again').click()

  await page.evaluate(() => { window.outcome = { status: 'done', message: 'The new network rules of Development are in force and saved.', name: 'dev', comparison: null } })
  await button('Apply Now').click()
  await box.getByText('Rule in force').waitFor()
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('ApplyPolicy')).length), 2)
  const says = async (change, text) => {
    await page.evaluate(change)
    await refresh.click()
    await box.locator('.since').getByText(text).waitFor()
  }
  await says(() => { window.network = { ...window.network } }, 'No new connection since the review')
  // Another site does not count, and neither does another result.
  await says(() => { window.network = { ...window.network, seq: 11, rows: [{ ...window.network.rows[1], seq: 11 }, { ...window.network.rows[0], result: 'Name not found', tone: 'error', seq: 10 }] } }, 'The machine tried again')
  // The row of a connection can be among the removed ones, also when a later failure is there.
  await says(() => { window.network = { ...window.network, dropped: 1 } }, 'Result unknown')
  await says(() => { window.network = { ...window.network, seq: 12, rows: [{ ...window.network.rows[1], site: 'files', result: 'Allowed', tone: 'ok', seq: 12 }] } }, 'New connection observed')
  await says(() => { window.network = { ...window.network, epoch: 'f' } }, 'Result unknown')
  assert.doesNotMatch(await page.evaluate(() => JSON.stringify({ ...localStorage })), /example/)
  assert.deepEqual(errors, [])
})

test('a rule without a confirmed result has no evidence, and full access is an edit', async t => {
  const { page, errors, dialog, box, show } = await open(t)
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    window.answers.ReviewRule = () => ({ error: '', problems: null, token: 'r-1', live: true, now: [{ kind: 'added', text: 'egress' }], next: [], unclear: false, only_removes: false, rule: 'files.example.org:443', live_only: true })
    window.answers.ApplyPolicy = () => ({ status: 'unknown', message: 'The result is not confirmed.', name: 'dev', comparison: null })
    window.answers.EditPolicy = () => ({ ...window.recipe, token: 'd', label: 'Development', name: 'dev', read_only: '', live: true, saved_differs: false })
  })
  await show()
  await button('Allow Read-Only files.example.org:443').click()
  await dialog.getByText('Scuro cannot save this rule for the next start').waitFor()
  await dialog.getByText('ends when the machine stops').waitFor()
  await button('Apply Now').click()
  await dialog.getByText('The result is not confirmed.').waitFor()
  await box.getByText('No rule for this destination').waitFor()
  assert.equal(await box.locator('.since .state').count(), 0)
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('ApplyPolicy')).length), 1)

  await button('Allow Full Access api.example.com:443').click()
  await dialog.getByText('can then send any data to this site').waitFor()
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('ReviewRule')).at(-1)), 'ReviewRule api full')
  assert.deepEqual(errors, [])
})

test('an opened site can be blocked after a review', async t => {
  const { page, errors, dialog, box, refresh, show } = await open(t)
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    window.answers.ReviewRule = () => ({ error: '', problems: null, token: 'r-1', live: true, now: [{ kind: 'removed', text: 'egress to *.example.com:443' }], next: [], unclear: false, only_removes: true, rule: '', live_only: false, wide: ['*.example.com'], replaces_saved: true })
    window.answers.ApplyPolicy = () => ({ status: 'done', message: 'The new network rules are in force and saved.', name: 'dev', comparison: null })
  })
  await show()
  await button('Block <b>api.example.com</b>:443').click()
  await dialog.getByRole('heading', { name: 'Block Site' }).waitFor()
  await dialog.getByText('This also removes access to port 443 for every host matching *.example.com.').waitFor()
  await dialog.getByText('replaces changes that wait for the next start').waitFor()
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('ReviewRule')).at(-1)), 'ReviewRule api-b block')
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('ApplyPolicy')).length), 0)
  await button('Block Port for Listed Rules').click()
  await box.getByText('Site blocked').waitFor()
  await page.evaluate(() => { window.network = { ...window.network, rows: window.network.rows.map(r => ({ ...r, block: false })) } })
  await refresh.click()
  await button('Block <b>api.example.com</b>:443').waitFor({ state: 'detached' })
  assert.equal(await box.getByText('Site blocked').count(), 0)
  assert.deepEqual(errors, [])
})

test('the tabs open with the keyboard, and only a selected one is read', async t => {
  const { page, errors, dialog, box, tab, reads } = await open(t)
  const state = () => dialog.getByRole('tab').evaluateAll(all => all.map(el => [el.ariaSelected, el.tabIndex, el === document.activeElement]))
  await tab('Details').focus()
  await page.keyboard.press('ArrowRight')
  assert.deepEqual(await state(), [['true', 0, false], ['false', -1, true]])
  await page.keyboard.press('Home')
  await page.keyboard.press('End')
  assert.equal(await reads(), 0)
  await page.keyboard.press('Enter')
  await box.getByText('No rule for this destination').waitFor()
  assert.deepEqual(await state(), [['false', -1, false], ['true', 0, true]])
  assert.equal(await dialog.getByRole('tabpanel').count(), 1)
  assert.equal(await reads(), 1)
  await page.keyboard.press('ArrowLeft')
  await page.keyboard.press('Space')
  await dialog.getByRole('button', { name: 'Inspect Network Activity' }).click()
  assert.deepEqual(await state(), [['false', -1, false], ['true', 0, true]])
  assert.equal(await reads(), 1)

  // A stopped machine has no record.
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' })
  await page.evaluate(() => { window.details = { ...window.details, live: false, denied: null } })
  await page.getByRole('button', { name: 'Web Server', exact: true }).click()
  await dialog.getByText('Rules saved for the next start.').waitFor()
  assert.equal(await dialog.getByRole('tab').count(), 0)
  assert.deepEqual(errors, [])
})

test('failed details give a reason and a retry on the network tab', async t => {
  const { page, errors, dialog, box, show, reads } = await open(t)
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' })
  await page.evaluate(() => { window.good = window.details; window.details = { error: { kind: 'retry', message: 'Daemon busy' } } })
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  await show()
  await dialog.getByText('Daemon busy').locator('visible=true').waitFor()
  assert.equal(await reads(), 0)
  await page.evaluate(() => { window.details = window.good })
  await dialog.getByRole('button', { name: 'Retry Details' }).click()
  await box.getByText('No rule for this destination').waitFor()
  assert.deepEqual(errors, [])
})

test('the list scrolls in its own area, and the window does not', async t => {
  const { page, errors, dialog, box, show, tab } = await open(t)
  const list = box.locator('.list')
  await page.evaluate(() => { window.network = { ...window.network, rows: [...Array.from({ length: 40 }, (_, i) => ({ ...window.network.rows[0], site: 's' + i, dest: 'site-' + i + '.example.com:443' })), window.network.rows[1]] } })
  await show()
  await list.getByText('site-39.example.com').waitFor()
  for (const [width, height] of [[1200, 800], [740, 520]]) {
    await page.setViewportSize({ width, height })
    const inside = async at => {
      const [a, b] = [await at.boundingBox(), await dialog.boundingBox()]
      assert.ok(a.y >= b.y && a.y + a.height <= b.y + b.height + 1, JSON.stringify([width, a, b]))
    }
    await list.evaluate(e => { e.scrollTop = 0 })
    await list.hover()
    await page.mouse.wheel(0, 10000)
    await page.waitForFunction(() => { const e = document.querySelector('.list'); return e.scrollTop > 0 && e.scrollTop + e.clientHeight >= e.scrollHeight - 1 })
    await inside(list)
    await inside(list.getByRole('button').last())
    assert.ok(await dialog.evaluate(e => e.scrollHeight <= e.clientHeight + 1 && !e.scrollTop))
    // Every command and the question of one are within reach.
    await dialog.getByRole('button', { name: 'Stop', exact: true }).click()
    await inside(dialog.getByRole('alertdialog').getByRole('button', { name: 'Stop' }))
    await dialog.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click()
    await dialog.locator('.commands button').last().scrollIntoViewIfNeeded()
    await inside(dialog.locator('.commands button').last())
  }
  // Each tab, and a review, keep the place.
  const at = () => list.evaluate(e => e.scrollTop)
  await list.evaluate(e => { e.scrollTop = 300 })
  await tab('Details').click()
  await show()
  assert.equal(await at(), 300)
  await list.getByRole('button', { name: /site-5\./ }).evaluate(e => e.click())
  await dialog.getByRole('button', { name: /Cancel|Back/ }).click()
  await list.waitFor()
  assert.ok(await list.getByRole('button', { name: /site-5\./ }).evaluate(e => e === document.activeElement))
  assert.deepEqual(errors, [])
})

test('the groups can be filtered, and what is missing stays in view', async t => {
  const { page, errors, box, refresh, show } = await open(t)
  await page.evaluate(() => { window.network = { ...window.network, dropped: 3 } })
  await show()
  const pick = name => box.getByRole('group', { name: 'Rows' }).getByRole('button', { name })
  assert.equal(await pick('All (3)').getAttribute('aria-pressed'), 'true')
  await pick('Allowed (1)').click()
  assert.deepEqual(await box.locator('h4').allInnerTexts(), ['Allowed'])
  await box.getByText('removed 3 old rows').waitFor()
  await box.getByText('too many new connections (2)').waitFor()
  await page.evaluate(() => { window.network = { ...window.network, rows: window.network.rows.filter(r => r.tone !== 'ok') } })
  await refresh.click()
  await box.getByText('No rows in this group now.').waitFor()
  await pick('All (2)').click()
  await box.getByText('No rule for this destination').waitFor()
  assert.deepEqual(errors, [])
})

test('a rule that Scuro could not save says so, and is sent once', async t => {
  const { page, errors, dialog, box, show } = await open(t)
  await page.evaluate(() => {
    window.answers.ReviewRule = () => ({ error: '', problems: null, token: 'r-1', live: true, now: [{ kind: 'added', text: 'egress' }], next: [], unclear: false, only_removes: false, rule: 'x', live_only: false })
    window.answers.ApplyPolicy = async () => { await new Promise(next => setTimeout(next, 100)); return { status: 'partial', message: 'The rule is in force, but Scuro could not save it.', name: 'dev', comparison: null } }
  })
  await show()
  await dialog.getByRole('button', { name: 'Allow Read-Only files.example.org:443' }).click()
  assert.equal(await dialog.getByRole('heading', { name: 'Allow Read-Only Access' }).evaluate(e => e === document.activeElement), true)
  await dialog.getByRole('button', { name: 'Apply Now' }).dblclick()
  await box.getByText('Applied now · Not saved for next start').waitFor()
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('ApplyPolicy')).length), 1)
  assert.deepEqual(errors, [])
})

test('a later policy edit ends the evidence for a rule', async t => {
  const { page, errors, dialog, box, reads, show } = await open(t)
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    const change = { error: '', problems: null, token: 'r-1', live: true, now: [{ kind: 'added', text: 'egress' }], next: [], unclear: false, only_removes: false, rule: 'files.example.org:443', live_only: false }
    window.answers.ReviewRule = () => change
    window.answers.ReviewEdit = () => ({ ...change, token: 'e-1', rule: '', only_removes: true, now: [{ kind: 'removed', text: 'egress' }] })
    window.answers.ApplyPolicy = () => window.outcome
    window.answers.EditPolicy = () => ({ ...window.recipe, token: 'd', label: 'Development', name: 'dev', read_only: '', live: true, saved_differs: false })
    window.outcome = { status: 'done', message: 'The new network rules are in force and saved.', name: 'dev', comparison: null }
  })
  const grant = async () => {
    await button('Allow Read-Only files.example.org:443').click()
    await button('Apply Now').click()
    await box.getByText('Rule in force').waitFor()
  }
  const edit = async () => {
    await button('Edit Policy').click()
    await dialog.getByRole('button', { name: /^Remove deb/ }).click()
    await button('Review Changes').click()
    await button('Apply Now').click()
  }
  await show()
  await grant()

  // A cancelled or refused edit changes nothing.
  await page.evaluate(() => { window.outcome = { ...window.outcome, status: 'rejected', message: 'Nothing was applied.' } })
  await edit()
  await dialog.getByText('Nothing was applied.').first().waitFor()
  await button('Cancel').click()
  await box.getByText('Rule in force').waitFor()

  for (const status of ['done', 'unknown']) {
    const before = await reads()
    await page.evaluate(status => { window.outcome = { ...window.outcome, status, message: 'The edit is ' + status + '.' } }, status)
    await edit()
    await dialog.getByText('The edit is ' + status + '.').first().waitFor()
    await box.getByText('No rule for this destination').waitFor()
    assert.equal(await box.locator('.since .state').count(), 0)
    assert.equal(await reads(), before + 1) // still open, so the list is new
    if (status === 'done') {
      await page.evaluate(() => { window.outcome = { ...window.outcome, message: 'Again.' } })
      await grant()
    }
  }
  assert.deepEqual(errors, [])
})

test('the open list is read again when the user comes back', async t => {
  const { page, errors, box, reads, show } = await open(t)
  const focus = () => page.evaluate(() => { window.dispatchEvent(new Event('focus')) })
  await focus()
  assert.equal(await reads(), 0) // closed
  await show()
  await box.getByText('No rule for this destination').waitFor()
  await page.evaluate(() => { window.network = { ...window.network, rows: [{ ...window.network.rows[0], dest: 'later.example.com:443' }] } })
  await focus()
  await box.getByText('later.example.com:443').waitFor()
  assert.equal(await reads(), 2)
  assert.deepEqual(errors, [])
})

const seen = page => page.evaluate(() => {
  const row = window.network.rows[0]
  window.all = { missing: '', machines: [
    { ref: 'dev-1', problem: '', rows: [
      { ...row, site: '', dest: 'old.example.com:443', result: 'Name not found', tone: 'error', last: 100 },
      { ...row, site: '', dest: '<b>new.example.com</b>:443', result: 'No rule for this destination', tone: 'warning', last: 200 },
      { ...row, site: '', dest: 'good.example.com:443', result: 'Allowed', tone: 'ok', last: 300 },
    ] },
  ] }
})

test('Home and Network show the activity of all machines', async t => {
  const { page, errors } = await desktop(t)
  const home = page.locator('.outside')
  assert.equal(await home.count(), 0) // an older Scuro
  await seen(page)
  await page.keyboard.press('F5')
  await home.getByText('1 Blocked · 1 Failed · 1 Allowed').waitFor()
  assert.match(await home.locator('.outside-row').first().innerText(), /<b>new\.example\.com<\/b>:443/) // the newest first, and text stays text
  await home.getByRole('button', { name: 'View Network Activity' }).click()
  const rows = page.locator('article tbody tr')
  await rows.nth(2).waitFor()
  assert.match(await rows.first().innerText(), /good\.example\.com:443[^]*Development[^]*Allowed/i)

  await rows.filter({ hasText: 'old.example.com' }).getByRole('button').first().click()
  await page.getByRole('dialog').locator('.network:visible').getByText('No rule for this destination').waitFor()
  await page.getByText('no longer in the list').waitFor() // the machine has its own record
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' })
  assert.match(await page.evaluate(() => document.activeElement.ariaLabel), /^old\.example\.com:443, Development, Name not found$/)

  await page.evaluate(() => { window.all = { missing: '', machines: [{ ...window.all.machines[0], rows: [], problem: 'Daemon busy' }] } })
  await page.keyboard.press('F5')
  await page.getByText('Network Activity unavailable').waitFor()
  await page.getByText('Daemon busy').waitFor()
  await page.evaluate(() => { window.all = { missing: 'This version of Scuro does not record network activity.', machines: [] } })
  await page.keyboard.press('F5')
  await page.getByText('does not record network activity').waitFor()
  assert.doesNotMatch(await page.evaluate(() => JSON.stringify({ ...localStorage })), /example/)
  assert.deepEqual(errors, [])
})

test('rows of many machines have a machine filter, and open by reference', async t => {
  const { page, errors } = await desktop(t)
  const f5 = async () => { await page.keyboard.press('F5'); await page.waitForFunction(() => !document.querySelector('footer [aria-label=Refresh]').disabled) }
  await page.evaluate(() => {
    window.reply.machines[1].label = 'Development' // two with one label
    const [bad, good] = window.network.rows
    window.all = { missing: '', machines: [
      { ref: 'dev-1', problem: '', rows: [{ ...bad, count: 42 }, { ...good, count: 42 }] },
      { ref: 'research-1', problem: '', rows: [{ ...good, dest: 'mirror.example.net:443' }] },
      { ref: 'gone-9', problem: '', rows: [{ ...bad, dest: 'ghost.example.net:443' }] },
    ] }
  })
  await f5()
  const home = page.locator('.outside')
  await home.getByText('1 Blocked · 2 Allowed').waitFor() // rows, not times
  await home.getByText('1 machine unreadable').waitFor()
  await home.getByRole('button', { name: /^files\.example\.org:443, Development \(dev\), No rule/ }).click()
  const row = page.getByRole('dialog').locator('.network li').filter({ hasText: 'files.example.org' })
  await row.waitFor()
  await page.waitForFunction(() => document.activeElement.matches('.network li'))
  assert.equal(await page.evaluate(() => window.calls.some(c => c.startsWith('ReviewRule'))), false)
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' })
  assert.match(await page.evaluate(() => document.activeElement.ariaLabel), /^files/)

  await home.getByRole('button', { name: 'View Network Activity' }).click()
  const rows = page.locator('article tbody tr'), filter = page.getByLabel('Filter by Machine')
  assert.equal(await rows.count(), 3)
  assert.deepEqual(await filter.locator('option').allInnerTexts(), ['All Machines', 'Development (dev) (2)', 'Development (research) (1)'])
  await filter.selectOption('research-1')
  assert.equal(await rows.count(), 1)
  // The choice stays, and nothing takes its place.
  await page.evaluate(() => { window.all.machines[1].rows = [] })
  await page.getByRole('button', { name: 'Refresh', exact: true }).first().click()
  await filter.locator('option').filter({ hasText: 'Development (research) (0)' }).waitFor({ state: 'attached' })
  assert.equal(await filter.inputValue(), 'research-1')
  await page.getByRole('button', { name: 'Reset Filters' }).click()
  assert.equal(await rows.count(), 2)

  // The focus stays with its row, and does not go to another machine.
  const good = rows.getByRole('button', { name: /api\.example\.com/ })
  await good.focus()
  await page.evaluate(() => { window.all.machines[1].rows = [{ ...window.network.rows[1], dest: 'newest.example.net:443', last: 1900000000 }] })
  await page.keyboard.press('F5')
  await rows.first().getByText('newest.example.net').waitFor()
  assert.ok(await good.evaluate(e => e === document.activeElement))
  await good.press('Tab') // the table still works after the move

  // While a read runs, the old rows open nothing, and a late answer changes nothing.
  await page.evaluate(() => {
    const now = window.all
    window.answers.AllNetworkActivity = () => new Promise(next => { (window.late ??= []).push(() => next(now)) })
  })
  await page.keyboard.press('F5')
  await page.waitForFunction(() => window.late?.length === 1)
  assert.equal(await rows.first().getByRole('button').first().getAttribute('aria-disabled'), 'true')
  await rows.first().getByRole('button').first().click({ force: true })
  assert.equal(await page.locator('dialog').count(), 0)
  await page.evaluate(() => { window.reply.machines = [window.reply.machines[2]]; window.answers.AllNetworkActivity = () => ({ missing: '', machines: [] }) })
  await page.keyboard.press('F5')
  await page.getByText('No running or paused machines').waitFor()
  await page.evaluate(() => { window.late.forEach(answer => answer()) })
  await page.waitForTimeout(50)
  await page.getByText('No running or paused machines').waitFor()
  assert.doesNotMatch(await page.evaluate(() => JSON.stringify({ ...localStorage })), /example/)
  assert.deepEqual(errors, [])
})

test('Home says what it knows about quiet and unread machines, and Find opens the list', async t => {
  const { page, errors } = await desktop(t)
  const home = page.locator('.outside')
  const say = async (machines, text) => {
    await page.evaluate(machines => { window.all = { missing: '', machines } }, machines)
    await page.keyboard.press('F5')
    await home.getByText(text).waitFor()
  }
  const good = { dest: 'a.example.com:443', result: 'Allowed', tone: 'ok', note: '', request: false, count: 9, last: 1 }
  await say([{ ref: 'dev-1', problem: '', rows: [good, { ...good, dest: 'b.example.com:443' }] }], '2 Allowed')
  await say([{ ref: 'dev-1', problem: '', rows: [] }], 'No recorded activity')
  await say([{ ref: 'dev-1', problem: 'Daemon busy', rows: null }], 'Development: Daemon busy')
  assert.equal(await home.getByText('No recorded').count(), 0)
  await home.getByRole('button', { name: 'Retry' }).click()
  await page.evaluate(() => { window.all = { missing: '', machines: [] } })
  await page.keyboard.press('F5')
  await home.waitFor({ state: 'detached' })

  await page.keyboard.press('Control+k')
  await page.keyboard.type('network activity')
  await page.keyboard.press('Enter')
  await page.getByText('No running or paused machines').waitFor()
  assert.deepEqual(errors, [])
})

test('a new read keeps the focus on the same offer, or takes it off the list', async t => {
  const { page, errors, dialog, box, refresh, show } = await open(t)
  const set = rows => page.evaluate(rows => { window.network = { ...window.network, rows } }, rows)
  const back = async text => {
    await page.evaluate(() => { window.dispatchEvent(new Event('focus')) })
    await box.getByText(text).waitFor()
  }
  const reviews = () => page.evaluate(() => window.calls.filter(c => c.startsWith('ReviewRule')))
  const [file, good] = await page.evaluate(() => window.network.rows)
  const row = (site, x = {}) => ({ ...file, site, dest: site + '.example.org:443', ...x })
  await page.evaluate(() => { window.answers.ReviewRule = () => ({ error: 'Not now.' }) })
  await set([row('first'), row('second'), good])
  await show()
  const second = box.getByRole('button', { name: 'Allow Read-Only second.example.org:443' })
  await second.focus()
  await set([row('newest'), row('second'), row('first'), good])
  await back('newest.example.org')
  assert.ok(await second.evaluate(e => e === document.activeElement))
  await page.keyboard.press('Enter')
  await dialog.getByText('Not now.').waitFor()
  assert.deepEqual(await reviews(), ['ReviewRule second read'])
  await dialog.getByRole('button', { name: 'Back', exact: true }).click()

  // Gone, or with another access: Enter only reads again.
  for (const [i, rows] of [[row('newest'), row('third'), good], [row('second', { read: false, full: true }), row('fourth')]].entries()) {
    await set([row('first'), row('second')])
    await refresh.click()
    await second.focus()
    await set(rows)
    await back(i ? 'fourth.example.org' : 'third.example.org')
    await page.waitForFunction(() => document.activeElement.ariaLabel === 'Refresh Network Activity')
    await page.keyboard.press('Enter')
    assert.equal((await reviews()).length, 1)
  }
  // The user can be elsewhere when the answer comes.
  await dialog.getByRole('button', { name: 'Edit Policy' }).focus()
  await set([row('fifth')])
  await back('fifth.example.org')
  assert.equal(await page.evaluate(() => document.activeElement.innerText.trim()), 'Edit Policy')
  assert.deepEqual(errors, [])
})

test('a failed read is not a missing entry', async t => {
  const { page, errors } = await desktop(t)
  await page.evaluate(() => {
    window.good = window.network
    window.all = { missing: '', machines: [{ ref: 'dev-1', problem: '', rows: window.network.rows }] }
    window.network = { error: { kind: 'retry', message: 'Daemon busy' }, missing: '', rows: null, events: null }
  })
  await page.keyboard.press('F5')
  await page.locator('.outside').getByRole('button', { name: /^files/ }).click()
  const box = page.getByRole('dialog').locator('.network')
  await box.getByText('Daemon busy').waitFor()
  assert.equal(await box.getByText('Entry not found').count(), 0)
  await page.evaluate(() => { window.network = window.good })
  await box.getByRole('button', { name: 'Refresh Network Activity' }).click()
  await page.waitForFunction(() => document.activeElement.matches('.network li') && document.activeElement.innerText.includes('files.example.org'))
  assert.equal(await box.getByText('Entry not found').count(), 0)
  assert.deepEqual(errors, [])
})
