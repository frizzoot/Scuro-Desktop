import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, ubuntu } from './fixture.mjs'

async function open(t, extra) {
  const { page, errors } = await desktop(t, 'windows', extra)
  // Count the reads. The page must not add one of its own.
  await page.evaluate(() => {
    window.reads = 0
    const answer = window.answers.Overview
    window.answers.Overview = () => { window.reads++; return (window.next ?? answer)() }
  })
  const button = name => page.getByRole('button', { name, exact: true })
  const footer = page.locator('footer .read')
  return {
    page, errors, button, footer,
    details: page.getByRole('dialog', { name: 'Read Details' }),
    reads: () => page.evaluate(() => window.reads),
    refresh: async change => {
      if (change) await page.evaluate(change)
      await button('Refresh').click()
      await page.locator('.shell:not(.busy)').waitFor()
    },
    escape: async () => {
      await page.keyboard.press('Escape')
      await page.locator('dialog').waitFor({ state: 'detached' })
    },
  }
}

test('the footer says what the latest read returned and where data is missing', async t => {
  const { page, errors, button, footer, details, reads, refresh, escape } = await open(t)
  // Failed checks, a blocked route and an invalid policy are findings.
  assert.match(await footer.innerText(), /^Last Read \d/)
  assert.equal(await footer.getByRole('button').count(), 0)

  await refresh(() => {
    const summary = window.reply.inventory.summary
    for (const name of ['Routes', 'Host Access']) Object.assign(summary.find(s => s.resource === name), { complete: false, scope: 'Own', problem: '<b>Daemon busy</b>' })
    window.reply.inventory.routes = null
    window.reply.projects.issues = ['<b>old.json</b> cannot be read']
  })
  assert.match(await footer.innerText(), /^Partial Read \d/)
  // Home does not leave the missing list out.
  await page.getByText('Routes unavailable').waitFor()
  await button('Host Access Unknown').waitFor()
  await footer.getByRole('button').focus()
  await page.keyboard.press('Enter')
  assert.equal(await details.getByText('<b>Daemon busy</b>', { exact: true }).count(), 1)
  await details.getByText('Only from your account').waitFor()
  assert.deepEqual(await details.locator('.sections button').allInnerTexts(), ['Routes', 'Host Access', 'Projects'])
  await escape()
  assert.ok(await footer.getByRole('button').evaluate(el => document.activeElement === el))

  await footer.getByRole('button').click()
  await details.getByRole('button', { name: 'Projects' }).click()
  await page.locator('#projects-title:focus').waitFor()
  await footer.getByRole('button').click()
  await details.getByRole('button', { name: 'Host Access' }).click()
  await page.getByRole('button', { name: 'Host Access', pressed: true }).waitFor()
  await page.getByText('Incomplete list. <b>Daemon busy</b>').waitFor()
  await button('Routes').click()
  await page.getByText('Routes unavailable').waitFor()
  await page.getByText('<b>Daemon busy</b>').waitFor()

  // The report failed. Machines come from the fallback, and are current.
  await refresh(() => {
    window.reply.projects.issues = []
    window.reply.inventory = null
    window.reply.inventoryError = 'Report unavailable'
  })
  await footer.getByRole('button').click()
  assert.deepEqual(await details.locator('.sections button').allInnerTexts(), ['Inventory'])
  await details.getByRole('button', { name: 'Inventory' }).click()
  await page.locator('#inventory-title:focus').waitFor()
  await button('Development').waitFor()
  assert.equal(await reads(), 2)
  assert.deepEqual(errors, [])
})

test('a failed read shows no old data, keeps its time and recovers from the details', async t => {
  const { page, errors, button, footer, details, reads, refresh, escape } = await open(t, ubuntu)
  await page.clock.setFixedTime(new Date('2026-01-02T03:04:05'))
  await refresh()
  const first = (await footer.innerText()).replace('Last Read ', '')
  assert.match(first, /3:04:05/)
  await page.clock.setFixedTime(new Date('2026-01-02T03:10:00'))
  await refresh(() => { window.next = () => { throw new Error() } })
  assert.equal(await page.getByText('Development').count(), 0)
  assert.match(await footer.innerText(), /Read Failed\s+Last Usable Read .*3:04:05/)
  await page.keyboard.press('7')
  await page.getByRole('heading', { name: 'Settings' }).waitFor()

  // Without a target, the same place offers another host.
  await refresh(() => {
    window.next = () => ({ stale: false, target: null, targetError: { kind: 'retry', message: 'WSL did not reply.' }, selectable: true, version: '', machines: null, doctor: null, inventory: null, projects: null, machineError: '', hostError: '', inventoryError: '', projectError: '' })
  })
  await footer.getByRole('button').click()
  await details.getByText('WSL did not reply.').waitFor()
  assert.match(await details.innerText(), /Last Attempt\s+3:10:00.*\s+Last Usable Read\s+3:04:05/)
  await details.getByRole('button', { name: 'Change Host' }).click()
  await page.getByRole('dialog', { name: 'Change Host' }).waitFor()
  await escape()

  await footer.getByRole('button').click()
  await page.clock.setFixedTime(new Date('2026-01-02T03:20:00'))
  await page.evaluate(() => { window.next = () => new Promise(done => { window.done = done }) })
  const before = await reads()
  await details.getByRole('button', { name: 'Retry' }).click()
  await details.getByText('Reading Host…').waitFor()
  assert.match(await footer.innerText(), /^Reading Host…$/)
  assert.match(await details.innerText(), /3:10:00/)
  await details.getByRole('button', { name: 'Retry' }).click({ force: true })
  assert.equal(await reads(), before + 1)
  await page.evaluate(() => window.done(window.reply))
  await details.getByText('Complete', { exact: true }).waitFor()
  assert.equal(await details.getByText('Last Usable Read').count(), 0)
  await escape()
  assert.match(await footer.innerText(), /^Last Read .*3:20:00/)
  assert.equal(await page.evaluate(() => document.activeElement.tagName), 'ARTICLE')
  assert.equal(await page.evaluate(() => window.calls.filter(c => c !== 'Targets').length), 0)
  assert.deepEqual(errors, [])
})

test('only the latest read sets the status, and a change keeps its result', async t => {
  const { page, errors, button, footer, refresh, escape, details } = await open(t, ubuntu)
  await page.evaluate(() => {
    const held = window.held = []
    window.next = () => new Promise((done, lost) => held.push({ done, lost }))
    window.answers.StopMachine = () => new Promise(done => { window.finish = done })
  })
  // A change starts a second read while the first one runs.
  await button('Refresh').click()
  await button('Development').click()
  await button('Stop').click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Stop' }).click()
  await page.evaluate(() => window.finish({ status: 'done', message: 'Development is stopped.', name: 'dev' }))
  await page.waitForFunction(() => window.held.length === 2)
  await page.evaluate(() => window.held[0].done({ ...window.reply, version: '', machineError: 'Late failure' }))
  await page.evaluate(() => new Promise(requestAnimationFrame))
  assert.equal(await footer.innerText(), 'Reading Host…')
  await page.evaluate(() => window.held[1].lost(new Error()))
  await footer.getByRole('button', { name: 'Read Failed' }).waitFor()
  await page.getByRole('region', { name: 'Notifications' }).getByText('Development is stopped.').waitFor()
  await refresh(() => { window.next = undefined })
  assert.equal(await page.locator('dialog').count(), 0)
  assert.match(await footer.innerText(), /^Last Read \d/)

  // Another host starts without the times of this one.
  await page.evaluate(() => {
    window.answers.SelectTarget = () => ({ target: null, error: { kind: 'retry', message: 'x' }, notice: '' })
    window.next = () => { throw new Error() }
  })
  await page.locator('.host-button').click()
  await button('Test Distribution').click()
  await footer.getByRole('button').click()
  await details.getByText('None on this host').waitFor()
  await escape()
  assert.deepEqual(errors, [])
})

test('read status fits the footer in both themes', async t => {
  const { page, errors, button, footer, details, refresh, escape } = await open(t, ubuntu)
  const resting = (await page.locator('footer').boundingBox()).height
  await refresh(() => {
    for (const s of window.reply.inventory.summary) if (s.resource !== 'Machines') Object.assign(s, { complete: false, problem: 'The daemon did not reply in time. ' + 'x'.repeat(400) })
    window.reply.doctor = null
    window.reply.hostError = 'scuro doctor did not finish.'
  })
  for (const theme of ['Dark', 'Light']) {
    if (theme === 'Light') await button('Use Light Theme').click()
    for (const [width, height] of [[740, 520], [1120, 760]]) {
      await page.setViewportSize({ width, height })
      assert.equal((await page.locator('footer').boundingBox()).height, resting)
      assert.ok(await page.locator('footer').evaluate(el => el.scrollWidth <= el.clientWidth))
      await footer.getByRole('button').click()
      assert.ok(await details.evaluate(el => el.scrollWidth <= el.clientWidth))
      if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/read-${theme}-${width}.png`.toLowerCase() })
      await escape()
    }
  }
  await page.setViewportSize({ width: 740, height: 520 })
  await refresh(() => { window.next = () => { throw new Error() } })
  assert.ok(await page.locator('footer').evaluate(el => el.scrollWidth <= el.clientWidth))
  assert.equal((await page.locator('footer').boundingBox()).height, resting)
  if (process.env.SHOTS) await page.screenshot({ path: process.env.SHOTS + '/read-failed.png' })
  assert.deepEqual(errors, [])
})
