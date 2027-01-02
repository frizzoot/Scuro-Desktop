import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, ubuntu } from './fixture.mjs'

// Helpers for the Activity dialog. Every test here counts the writes.
async function open(t, extra = ubuntu) {
  const { page, errors } = await desktop(t, 'windows', extra)
  const button = name => page.getByRole('button', { name, exact: true })
  const activity = page.getByRole('dialog', { name: 'Activity' })
  return {
    page, errors, button, activity,
    rows: activity.locator('ol > li'),
    notices: page.getByRole('region', { name: 'Notifications' }),
    writes: () => page.evaluate(() => window.calls.filter(c => /^(Create|Save|Start|Stop|Restart|Pause|Resume|Remove|Delete|Apply)/.test(c))),
    answer: (name, value) => page.evaluate(([name, value]) => { window.answers[name] = () => value }, [name, value]),
    // The dialog leaves the page just after it closes.
    escape: async () => {
      await page.keyboard.press('Escape')
      await page.locator('dialog').waitFor({ state: 'detached' })
    },
    // Leaves the request open until the test calls finish or lose.
    hold: name => page.evaluate(name => {
      window.answers[name] = () => new Promise((done, lost) => { window.finish = done; window.lose = () => lost(new Error()) })
    }, name),
  }
}
const plan = {
  error: '', token: 'plan-1', label: 'Lab', name: 'lab', image: 'debian', vcpus: 2, memory_mib: 2048, scratch_mib: 128, vault_mib: 6144,
  kernel: '', gpu_mode: 'none', egress: [], routes: [], listen: [], host_exec: false, credentials: [], unlisted: [], shortfall: [], warnings: [],
}
async function review({ page, button, answer }) {
  await answer('PreviewMachine', plan)
  await button('New Machine').click()
  await page.getByLabel('Label', { exact: true }).fill('Lab')
  await button('Review').click()
  await button('Create and Start').waitFor()
}

test('finds a lost create after a later change, without a second request', async t => {
  const app = await open(t)
  const { page, errors, button, activity, rows, notices, writes, answer, hold, escape } = app
  await review(app)
  await hold('CreateMachine')
  await button('Create and Start').dblclick()
  await escape()
  await notices.getByText('Creating Lab…').waitFor()
  const footer = await page.locator('footer').boundingBox()

  // The request in progress is not a result. Nothing else can start.
  await button('Activity').focus()
  await page.keyboard.press('Enter')
  await activity.getByText('In Progress').waitFor()
  assert.equal(await rows.count(), 0)
  assert.ok(await button('Clear History').isDisabled())
  await page.evaluate(() => window.lose())
  await rows.getByText('Unconfirmed', { exact: true }).waitFor()
  assert.equal(await activity.getByText('In Progress').count(), 0)
  await escape()
  assert.ok(await button('Activity').evaluate(el => document.activeElement === el))
  await notices.getByText(/not confirmed/).waitFor()
  await notices.getByRole('button', { name: 'Dismiss' }).click()
  await button('Refresh').click()

  await answer('StopMachine', { status: 'done', message: 'Development is stopped.', name: 'dev' })
  await button('Development').click()
  await button('Stop').click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Stop' }).click()
  await page.getByRole('dialog').getByText('Development is stopped.').waitFor()
  await escape()
  await notices.getByRole('button', { name: 'Dismiss' }).click()
  await notices.getByText('No notifications').waitFor()
  assert.deepEqual(await page.locator('footer').boundingBox(), footer)

  for (let i = 0; i < 2; i++) {
    await button('Activity').focus()
    await page.keyboard.press('Enter')
    await activity.waitFor()
    assert.equal(await rows.count(), 2)
    assert.match(await rows.nth(0).innerText(), /Stop dev\n[^]*\nSubmitted .+\nReceived .+\nConfirmed\n/i)
    assert.match(await rows.nth(1).innerText(), /Create and Start lab\n[^]*\nSubmitted .+\nReceived .+\nUnconfirmed\n/i)
    await activity.getByText('dev (UID 1000)').waitFor()
    assert.equal(await activity.getByRole('alert').count() + await activity.getByRole('status').count(), 0)
    if (!i) await escape()
  }
  await rows.nth(1).getByRole('button', { name: 'View Machines' }).click()
  await page.getByRole('heading', { name: 'Machines', exact: true }).waitFor()
  assert.ok(await page.getByRole('searchbox').evaluate(el => document.activeElement === el))
  assert.equal(await page.getByRole('dialog').count(), 0)
  assert.deepEqual(await writes(), ['CreateMachine plan-1', 'StopMachine dev-1'])

  // The other distribution also has a VM with this hostname.
  const target = { kind: 'wsl', distribution: 'Test Distribution', user: 'other', uid: 1001, name: '', address: '', port: 0, fingerprint: '' }
  await answer('SelectTarget', { target, error: null, notice: '' })
  await page.evaluate(target => {
    window.reply.target = target
    window.reply.machines[2] = { ...window.reply.machines[2], name: 'lab', ref: 'lab-0', label: 'Other Lab' }
  }, target)
  await page.locator('.host-button').click()
  await button('Test Distribution').click()
  await button('Other Lab').waitFor()
  await button('Activity').click()
  await activity.getByText('No results yet.').waitFor()
  await activity.getByText('other (UID 1001)').waitFor()
  assert.equal((await writes()).length, 2)
  assert.deepEqual(errors, [])
})

test('each submission path records one result with its own guidance', async t => {
  const app = await open(t)
  const { page, errors, button, activity, rows, writes, answer, escape } = app
  const canary = '/home/dev/CANARY <b>sk-secret</b>'
  const last = async (...texts) => {
    await button('Activity').click()
    for (const text of texts) assert.match(await rows.first().innerText(), text)
    const all = await activity.innerHTML()
    assert.doesNotMatch(all, /CANARY|sk-secret|plan-|r-1|d-1/)
    const count = await rows.count()
    await escape()
    return count
  }
  // The form stays open for these two, and each one is an attempt.
  await review(app)
  await answer('CreateMachine', { status: 'changed', message: canary, name: '', plan: { ...plan, token: 'plan-2' } })
  await button('Create and Start').click()
  await page.getByRole('alert').getByText(canary).waitFor()
  await answer('SaveMachine', { status: 'rejected', message: canary, name: '', plan: { ...plan, token: 'plan-3' } })
  await button('Save Stopped').click()
  await page.waitForFunction(() => window.calls.includes('SaveMachine plan-2'))
  await page.getByRole('dialog').getByRole('button', { name: 'Back', exact: true }).click()
  await button('Cancel').click()
  assert.equal(await last(/Save Stopped lab\n[^]*\nRejected\n/i, /was refused/), 2)

  await review(app)
  await answer('CreateMachine', { status: 'partial', message: canary, name: 'lab', plan: null })
  await button('Create and Start').click()
  await page.getByRole('dialog').waitFor({ state: 'detached' })
  assert.equal(await last(/Create and Start lab\n[^]*\nPartly Completed\n/i, /Look for the saved machine/), 3)

  const change = async (machine, action, outcome) => {
    await answer(action + 'Machine', outcome)
    await button(machine).click()
    await button(action).click()
    if (action === 'Restart') await page.getByRole('alertdialog').getByRole('button', { name: action }).click()
    await page.locator('dialog .operation').getByText(/CANARY|not confirmed/).waitFor()
    await escape()
  }
  await change('Development', 'Restart', { status: 'partial', message: canary, name: 'dev' })
  assert.equal(await last(/Restart dev\n[^]*\nPartly Completed\n/i, /Check the current state/), 4)
  await change('Development', 'Pause', { status: 'rejected', message: canary, name: 'dev' })
  assert.equal(await last(/Pause dev\n[^]*\nRejected\n/i), 5)
  // A reply without a known status proves nothing.
  await change('Research', 'Resume', { status: 'finished', message: canary, name: 'research' })
  assert.equal(await last(/Resume research\n[^]*\nUnconfirmed\n/i, /can still be running/), 6)
  await change('Web Server', 'Start', null)
  assert.equal(await last(/Start web\n[^]*\nUnconfirmed\n/i), 7)

  await answer('PreviewRemove', { error: '', token: 'r-1', label: 'Web Server', name: 'web', projects: [], issues: [], vault_mib: 0, disk_bytes: 0, rules: [], unknown: [] })
  await answer('RemoveMachine', { status: 'changed', message: canary, name: 'web', removal: { error: canary, token: '' } })
  await button('Web Server').click()
  await button('Remove Machine').click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Remove Machine' }).click()
  await page.locator('dialog .operation').getByText(canary).waitFor()
  await escape()
  assert.equal(await last(/Remove Machine web\n[^]*\nReview Changed\n/i, /nothing was sent/), 8)

  // The rules can be active without being saved.
  await answer('ReviewPolicy', { error: '', ref: 'file-2', file: 'web.json', valid: true, name: 'web', vcpus: 1, memory_mib: 1024 })
  await answer('ComparePolicy', { error: '', problems: [], token: 'plan-c', live: true, now: [{ kind: 'added', text: canary }], next: [], unclear: false, only_removes: false })
  await answer('ApplyPolicy', { status: 'partial', message: canary, name: 'dev', comparison: null })
  await page.keyboard.press('5')
  await button('Policies').click()
  await button('web').click()
  await page.getByRole('dialog').getByRole('combobox').selectOption('dev')
  await button('Compare').click()
  await button('Apply Now').click()
  await page.locator('dialog .operation').getByText(canary).waitFor()
  await escape()
  assert.equal(await last(/Apply Policy dev\n[^]*\nPartly Completed\n/i, /compare them/), 9)

  await page.evaluate(() => {
    window.reply.inventory.vaults = [{ ref: 'vault-2', keep: '', name: 'web', mib: 6144, mode: 'sealed', in_use: false, busy: false, owner_uid: 1000, error: '' }]
    window.reply.inventory.disks = [{ ref: 'disk-1', keep: '', name: 'Not a hostname', image: 'x', bytes: 1048576, in_use: false, unreadable: false, ephemeral: false, created: 0, owner_uid: 1000 }]
  })
  await button('Refresh').click()
  await page.keyboard.press('4')
  for (const [tab, name, title, status] of [['Vaults', 'web', 'Delete Vault', 'unknown'], ['Disks', 'Not a hostname', 'Delete Disk', 'done']]) {
    await answer('PreviewDelete', { error: '', token: 'd-1', kind: tab === 'Vaults' ? 'vault' : 'disk', name, mib: 1, bytes: 1, sealed: true, image: '', machine: '', use: '' })
    await answer('DeleteStorage', { status, message: canary })
    await button(tab).click()
    await button(name).click()
    await button(title).click()
    await page.getByRole('alertdialog').getByRole('button', { name: title }).click()
    await page.getByRole('dialog').waitFor({ state: 'detached' })
  }
  // A name that is not plain is left out.
  assert.equal(await last(/^Delete Disk\n[^]*\nConfirmed\n/i), 11)

  // The button opens the right list, also when another tab is open.
  await button('Images').click()
  await button('Activity').click()
  await rows.nth(1).getByRole('button', { name: 'View Vaults' }).click()
  await page.getByRole('button', { name: 'Vaults', pressed: true }).waitFor()
  assert.equal((await writes()).length, 11)
  const stored = await page.evaluate(() => JSON.stringify(localStorage))
  assert.doesNotMatch(stored, /CANARY|web|dev/)

  await page.reload()
  await page.getByText('8 GiB').waitFor()
  await button('Activity').click()
  await activity.getByText('No results yet.').waitFor()
  assert.deepEqual(errors, [])
})

test('Activity is bounded, and clearing it keeps the change in progress', async t => {
  const { page, errors, button, activity, rows, notices, writes, answer, hold, escape } = await open(t)
  await page.clock.setFixedTime(new Date('2026-01-02T03:04:05Z'))
  await answer('ResumeMachine', { status: 'rejected', message: 'Refused.', name: 'research' })
  await button('Research').click()
  for (let i = 1; i <= 21; i++) {
    await button('Resume').click()
    await page.waitForFunction(n => window.calls.filter(c => c.startsWith('Resume')).length === n, i)
    await button('Resume').and(page.locator(':enabled')).waitFor()
  }
  await escape()
  await button('Activity').click()
  assert.equal(await rows.count(), 20)
  await escape()

  await hold('ResumeMachine')
  await button('Research').click()
  await button('Resume').click()
  await escape()
  await button('Activity').click()
  await button('Clear History').click()
  await activity.getByText('No results yet.').waitFor()
  await activity.getByText('In Progress').waitFor()
  assert.ok(await activity.getByRole('button', { name: 'Close' }).evaluate(el => document.activeElement === el))
  await page.evaluate(() => window.finish({ status: 'done', message: 'Research is running.', name: 'research' }))
  await rows.getByText('Confirmed', { exact: true }).waitFor()
  assert.equal(await rows.count(), 1)
  await escape()
  await notices.getByText('Research is running.').waitFor()
  await button('Activity').click()
  await button('Clear History').click()
  await escape()
  await notices.getByText('Research is running.').waitFor()
  assert.equal((await writes()).length, 22)
  assert.deepEqual(errors, [])
})

test('a result belongs to the host and account that were verified', async t => {
  const { page, errors, button, activity, rows, notices, answer, hold, escape } = await open(t)
  const select = async name => {
    await page.locator('.host-button, article button').filter({ hasText: /Change Host/ }).first().click()
    await page.getByRole('dialog').getByRole('button', { name }).click()
  }
  const settled = async count => {
    await button('Activity').click()
    assert.equal(await rows.count(), count)
    await escape()
  }
  const failed = { stale: false, target: null, version: '', machines: null, doctor: null, inventory: null, machineError: '', hostError: '', inventoryError: '' }
  await answer('ResumeMachine', { status: 'done', message: 'Research is running.', name: 'research' })
  const resume = async () => {
    await button('Research').click()
    await button('Resume').click()
    await page.locator('dialog .operation').getByText('Research is running.').waitFor()
    await escape()
  }
  await resume()
  await button('Refresh').click()
  await settled(1)

  // A read that fails does not change the account. The lists are not available.
  await page.evaluate(failed => {
    window.answers.Overview = () => ({ ...failed, targetError: { kind: 'retry', message: 'WSL did not reply.' } })
  }, failed)
  await button('Refresh').click()
  await page.getByText('WSL did not reply.').waitFor()
  await button('Activity').click()
  assert.equal(await rows.count(), 1)
  await activity.getByText('Not verified now').waitFor()
  await activity.getByText(/The host is not verified/).waitFor()
  assert.equal(await activity.getByRole('button', { name: 'View Machines' }).getAttribute('aria-disabled'), 'true')
  await activity.getByRole('button', { name: 'View Machines' }).click({ force: true })
  assert.equal(await activity.count(), 1)
  await escape()

  // Another account answered. Its results are not the results on screen.
  await page.evaluate(() => { window.answers.Overview = () => structuredClone(window.reply) })
  await button('Refresh').click()
  await settled(1)
  await page.evaluate(failed => {
    window.answers.Overview = () => ({ ...failed, targetError: { kind: 'choose', message: 'A different Linux account.' } })
  }, failed)
  await button('Refresh').click()
  await page.getByText('A different Linux account.').waitFor()
  await notices.getByText('No notifications').waitFor()
  await settled(0)

  // A selection that Desktop refuses keeps the old host and its own name.
  await page.evaluate(() => { window.answers.Overview = () => structuredClone(window.reply) })
  await button('Retry').click()
  await resume()
  await answer('SelectTarget', { target: null, error: { kind: 'retry', message: 'Wait for the current action on Lab to finish.' }, notice: '' })
  await select('Test Distribution')
  await notices.getByText(/Wait for the current action/).waitFor()
  await button('Activity').click()
  await activity.getByText('Ubuntu', { exact: true }).waitFor()
  assert.equal(await rows.count(), 0)
  await escape()

  // The account changes during a request. The late result has no owner.
  await hold('ResumeMachine')
  await button('Research').click()
  await button('Resume').click()
  await escape()
  await page.evaluate(() => { window.reply.target = { kind: 'wsl', distribution: 'Ubuntu', user: 'dev', uid: 2000, name: '', address: '', port: 0, fingerprint: '' } })
  await button('Refresh').click()
  await page.locator('.shell:not(.busy)').waitFor()
  await page.evaluate(() => { window.reply.target = { kind: 'wsl', distribution: 'Ubuntu', user: 'dev', uid: 1000, name: '', address: '', port: 0, fingerprint: '' } })
  await button('Refresh').click()
  await page.evaluate(() => window.finish({ status: 'done', message: 'Late result.', name: 'research' }))
  await page.evaluate(() => new Promise(requestAnimationFrame))
  assert.equal(await page.getByText('Late result.').count(), 0)
  assert.equal(await page.getByRole('dialog').count(), 0)
  await settled(0)
  assert.deepEqual(errors, [])
})

test('Activity fits the window and stays readable in both themes', async t => {
  const { page, errors, button, activity, rows, answer, escape } = await open(t)
  await page.evaluate(() => { window.reply.machines[1].name = 'research-' + 'x'.repeat(50) })
  await button('Refresh').click()
  for (const status of ['done', 'partial', 'unknown', 'rejected', 'changed']) {
    await answer('ResumeMachine', { status, message: 'Result ' + status, name: 'other' })
    await button('Research').click()
    await button('Resume').click()
    await button('Resume').and(page.locator(':enabled')).waitFor()
    await escape()
  }
  for (const theme of ['Dark', 'Light']) {
    if (theme === 'Light') await button('Use Light Theme').click()
    for (const [width, height] of [[740, 520], [1120, 760]]) {
      await page.setViewportSize({ width, height })
      const bell = await button('Activity').boundingBox()
      const footer = await page.locator('footer').boundingBox()
      assert.equal(bell.width, bell.height)
      assert.ok(bell.y >= footer.y && bell.y + bell.height <= height)
      await button('Activity').click()
      assert.equal(await rows.count(), 5)
      assert.ok(await activity.evaluate(el => el.scrollWidth <= el.clientWidth))
      const clear = await button('Clear History').boundingBox()
      assert.ok(clear.y + clear.height <= height)
      if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/activity-${theme}-${width}.png`.toLowerCase() })
      await escape()
    }
  }
  assert.deepEqual(errors, [])
})

test('a late create does not replace another dialog or allow a second change', async t => {
  const app = await open(t)
  const { page, errors, button, activity, rows, notices, writes, hold, escape } = app
  await review(app)
  await hold('CreateMachine')
  await button('Create and Start').click()
  await escape()
  await review(app)
  await page.getByText('Wait for the current change to finish.').waitFor()
  assert.ok(await button('Create and Start').isDisabled())
  assert.ok(await button('Save Stopped').isDisabled())

  // The refusal is for the form that was closed. This one stays as it is.
  await page.evaluate(() => window.finish({ status: 'rejected', message: 'Nothing was created.', name: '', plan: null }))
  await button('Create and Start').and(page.locator(':enabled')).waitFor()
  assert.equal(await page.getByRole('dialog').getByText('Nothing was created.').count(), 0)
  await button('Create and Start').click()
  await escape()
  await notices.getByText('Creating Lab…').waitFor()
  await button('Web Server').click()
  await page.evaluate(() => {
    window.reply.machines.push({ ...window.reply.machines[0], ref: 'lab-1', name: 'lab', label: 'Lab' })
    window.finish({ status: 'done', message: 'Lab is running.', name: 'lab', plan: null })
  })
  await page.getByRole('dialog', { name: 'Web Server' }).getByRole('button', { name: 'Start' }).and(page.locator(':enabled')).waitFor()
  await page.getByText('4 machines').waitFor({ state: 'attached' })
  await escape()
  await notices.getByText('Lab is running.').waitFor()
  await button('Activity').click()
  await activity.waitFor()
  assert.equal(await rows.count(), 2)
  assert.equal((await writes()).length, 2)
  assert.deepEqual(errors, [])
})
