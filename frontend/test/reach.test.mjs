import assert from 'node:assert/strict'
import { test } from 'node:test'
import { desktop, inView } from './fixture.mjs'

const calls = page => page.evaluate(() => window.calls)

test('Checks of a machine show one answer each and change nothing', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  await page.getByRole('button', { name: 'Development', exact: true }).first().click()
  await dialog.getByText('Port 8080 not checked').waitFor()
  await page.evaluate(() => { window.calls = []; window.answers.CheckPort = () => new Promise(done => window.answer = done) })
  await dialog.getByRole('button', { name: 'Check Port 8080' }).click()
  await dialog.getByText('Checking…').waitFor()
  await dialog.getByRole('button', { name: 'Check Port 8080' }).click({ force: true })
  await page.evaluate(() => window.answer({ ok: false, message: 'No program in the machine accepted the connection.' }))
  await dialog.getByText('No program in the machine').waitFor()
  assert.equal(await dialog.getByText('Port 22').count(), 0, 'Check SSH covers port 22')
  await page.evaluate(() => { window.answers.CheckPort = () => ({ ok: true, message: '' }) })
  await dialog.getByRole('button', { name: 'Check Port 8080' }).click()
  await dialog.getByText('Port 8080 responded').waitFor()

  await dialog.getByRole('button', { name: 'Check Measured Boot' }).click()
  await dialog.getByText('Measured boot verified').waitFor()
  await page.evaluate(() => { window.answers.CheckBoot = () => ({ ok: false, message: 'The kernel differs.' }) })
  await dialog.getByRole('button', { name: 'Check Measured Boot' }).click()
  await dialog.getByText('The kernel differs.').waitFor()
  assert.equal(await dialog.getByText('Measured boot verified').count(), 0)
  assert.deepEqual(await calls(page), ['CheckPort dev-1 8080', 'CheckPort dev-1 8080', 'CheckBoot dev-1', 'CheckBoot dev-1'])
  await dialog.getByRole('button', { name: 'Close Details' }).click()
  await page.getByRole('button', { name: 'Activity' }).click()
  await page.getByText('No results yet.').waitFor()
  await page.keyboard.press('Escape')

  // A stopped machine has nothing to check.
  await page.getByRole('button', { name: 'Web Server', exact: true }).first().click()
  await dialog.getByRole('button', { name: 'Start', exact: true }).waitFor()
  assert.equal(await dialog.getByRole('button', { name: /^Check / }).count(), 0)
  assert.deepEqual(errors, [])
})

test('The check of the boot lists each part', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  await page.getByRole('button', { name: 'Development', exact: true }).first().click()
  const parts = dialog.getByRole('group').filter({ hasText: 'TPM Record' })
  const answer = (state, value, detail) => page.evaluate(([state, value, detail]) => {
    window.answers.CheckBoot = () => ({ ok: state === 'passed', message: detail ?? 'Verified.', parts: [
      { name: 'TPM Record', state: 'passed', value: 'Verified', detail: [] },
      { name: 'Image', state, value, detail: detail ? [detail] : [] },
      { name: 'Policy Now', state: '', value: '111111111111', detail: null },
    ] })
  }, [state, value, detail])
  await answer('passed', 'Matches')
  const check = dialog.getByRole('button', { name: 'Check Measured Boot' })
  const before = await check.boundingBox()
  await check.click()
  await parts.getByText('Matches').waitFor()
  assert.deepEqual(await check.boundingBox(), before, 'the button stays in its place')

  // A record with a valid signature alone is not a pass.
  await answer('failed', 'Does not match', 'The measured kernel is another one.')
  await check.click()
  await parts.getByText('The measured kernel is another one.').waitFor()
  assert.equal(await parts.locator('.state.ok').textContent(), 'Verified')
  assert.equal(await parts.locator('.state.error').textContent(), 'Does not match')
  assert.equal(await dialog.getByText('Measured boot verified').count(), 0)

  // An answer without parts takes the old list away.
  await page.evaluate(() => { window.answers.CheckBoot = () => ({ ok: false, message: 'The machine restarted.', parts: null }) })
  await check.click()
  await dialog.getByText('The machine restarted.').waitFor()
  assert.equal(await dialog.getByText('TPM Record').count(), 0)

  // So does a check that cannot run.
  await answer('passed', 'Matches')
  await check.click()
  await parts.getByText('Matches').waitFor()
  await page.evaluate(() => { window.answers.CheckBoot = () => { throw new Error('lost') } })
  await check.click()
  await dialog.getByText('Desktop could not run this check.').waitFor()
  assert.equal(await dialog.getByText('TPM Record').count(), 0)
  assert.equal(await dialog.getByText('Measured boot verified').count(), 0)
  assert.deepEqual(errors, [])
})

test('Logs and the console open in a terminal', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  await page.evaluate(() => window.reply.machines.push({ ...window.reply.machines[0], ref: 'old-1', name: 'old', label: 'Imported', actions: ['logs', 'console', 'stop'], host_ports: null }))
  await page.keyboard.press('F5')
  await page.getByRole('button', { name: 'Imported', exact: true }).first().click()
  await dialog.getByRole('button', { name: 'Open Console' }).click()
  await page.evaluate(() => { window.answers.OpenLogs = () => ({ error: 'The terminal did not open.', command: 'scuro logs -n 200 @old' }) })
  await dialog.getByRole('button', { name: 'Open Logs' }).click()
  await dialog.getByText('scuro logs -n 200 @old').waitFor()
  assert.ok(await dialog.getByRole('button', { name: 'Open Terminal' }).isDisabled())
  await dialog.getByRole('button', { name: 'Close Details' }).click()

  // The menu of a row has them too, but not the check of the boot.
  await page.getByRole('row', { name: /Development/ }).first().click({ button: 'right' })
  const items = await page.getByRole('menuitem').allInnerTexts()
  assert.deepEqual(items.map(x => x.trim()).slice(0, 4), ['Open Details', 'Open Terminal', 'Copy Files', 'Open Logs'])
  await page.evaluate(() => { window.answers.OpenLogs = () => ({ error: '', command: '' }) })
  await page.getByRole('menuitem', { name: 'Open Logs' }).click()
  await page.waitForFunction(() => window.calls.includes('OpenLogs dev-1'))
  assert.deepEqual(errors, [])
})

test('A forward is added and stopped after one question', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  const done = message => ({ status: 'done', message, name: '' })
  await page.getByTitle('Forwards: 1').click()
  await page.evaluate(() => { window.calls = [] })
  await page.getByRole('button', { name: 'Add Forward' }).click()
  // SSH has a terminal, and the other machines do not run.
  assert.deepEqual(await dialog.getByRole('combobox', { name: /^Machine/ }).locator('option').allInnerTexts(), ['Development'])
  assert.deepEqual(await dialog.getByLabel('Port in the Machine').locator('option').allInnerTexts(), ['8080'])
  await dialog.getByText('A browser cannot send this key.').waitFor()
  await dialog.getByText('continues after you close Desktop').waitFor()
  const local = dialog.getByLabel('Port on This Host')
  await local.fill('80')
  const add = dialog.getByRole('button', { name: 'Add Forward' })
  assert.ok(await add.isDisabled())
  await local.fill('9000')
  await page.evaluate(() => { window.answers.AddForward = () => ({ status: 'rejected', message: 'Nothing was added. A forward to dev:8080 exists.', name: '' }) })
  await add.click()
  await dialog.getByRole('alert').getByText('A forward to dev:8080 exists.').waitFor()
  await page.evaluate(d => { window.answers.AddForward = () => d }, done('The forward from 127.0.0.1:9000 to dev:8080 runs.'))
  await add.click()
  await dialog.waitFor({ state: 'detached' })
  await page.locator('footer').getByText('The forward from 127.0.0.1:9000').waitFor()
  assert.deepEqual(await calls(page), ['AddForward dev-1 8080 9000', 'AddForward dev-1 8080 9000'])

  await page.getByRole('button', { name: 'dev', exact: true }).click()
  await dialog.getByRole('heading', { name: 'Forward to dev:8080' }).waitFor()
  await dialog.getByText('shows the path of the key file').waitFor()
  await dialog.getByText('Active').waitFor()
  await dialog.getByRole('button', { name: 'Stop Forward' }).click()
  const question = dialog.getByRole('alertdialog')
  await question.getByText('lose the connection').waitFor()
  await question.getByRole('button', { name: 'Cancel' }).click()
  assert.equal((await calls(page)).length, 2)
  await dialog.getByRole('button', { name: 'Stop Forward' }).click()
  await page.evaluate(d => { window.answers.StopForward = () => { window.reply.inventory.forwards = []; return d } }, done('The forward to dev:8080 stopped.'))
  await question.getByRole('button', { name: 'Stop Forward' }).click()
  await dialog.waitFor({ state: 'detached' })
  await page.locator('footer').getByText('The forward to dev:8080 stopped.').waitFor()
  await page.getByText('No entries in this view.').waitFor()
  assert.deepEqual((await calls(page)).slice(2), ['StopForward forward-1'])

  // Without a port to reach, the button says why.
  await page.evaluate(() => { window.reply.machines[0].host_ports = [22] })
  await page.keyboard.press('F5')
  const none = page.getByRole('button', { name: 'Add Forward' })
  await page.waitForFunction(() => document.querySelector('[aria-disabled=true]'))
  assert.match(await none.getAttribute('title'), /No running machine/)
  assert.deepEqual(errors, [])
})

test('A check does not move the window, and a wait for SSH can be stopped', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.setViewportSize({ width: 1390, height: 860 })
  await page.getByRole('button', { name: 'Development', exact: true }).first().click()
  await dialog.getByText('Policy Protections').waitFor()
  const box = () => dialog.evaluate(el => { const b = el.getBoundingClientRect(); return [b.top, b.height] })
  const before = await box()
  assert.ok(before[0] > 40, 'The window has no room to move')
  await page.evaluate(() => { for (const name of ['CheckSSH', 'CheckBoot']) window.answers[name] = () => new Promise(done => window.answer = done) })
  for (const [name, ok] of [['Check Measured Boot', { ok: true, message: '' }], ['Check SSH', { ready: true, ended: false, detail: '' }]]) {
    await button(name).click()
    await dialog.getByText('Checking…').waitFor()
    assert.deepEqual(await box(), before, name)
    await page.evaluate(ok => window.answer(ok), ok)
    await dialog.getByText('Checking…').waitFor({ state: 'detached' })
    assert.deepEqual(await box(), before, name)
  }
  // A longer wait shows its reason at the bottom of the window.
  await button('Check SSH').click()
  await page.evaluate(() => window.answer({ ready: false, ended: false, detail: 'Not ready yet' }))
  await dialog.getByText('Not ready yet').waitFor()
  assert.deepEqual(await box(), before)
  assert.ok(await inView(dialog.getByText('Not ready yet')))
  await button('Cancel SSH Check').click()
  assert.deepEqual(await box(), before)
  // Another size centers the window again.
  await page.setViewportSize({ width: 1390, height: 900 })
  await page.waitForFunction(top => document.querySelector('dialog[open]').getBoundingClientRect().top > top + 10, before[0])
  assert.deepEqual(errors, [])
})

test('The actions of a machine stay at the side while its details scroll', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  const side = dialog.getByRole('group', { name: 'Actions' })
  await page.setViewportSize({ width: 740, height: 520 })
  await page.getByRole('button', { name: 'Development', exact: true }).first().click()
  await dialog.getByText('Port 8080 not checked').waitFor()
  assert.deepEqual((await side.getByRole('button').allInnerTexts()).map(x => x.trim()),
    ['Open Terminal', 'Copy Files', 'Open Logs', 'Stop', 'Restart', 'Pause', 'Block Network', 'Edit Policy', 'Save Policy', 'Edit Label', 'Remove Machine'])
  assert.equal(await side.locator('svg').count(), 11)
  assert.equal(await side.locator('hr').count(), 3)
  const top = () => side.evaluate(el => Math.round(el.getBoundingClientRect().top))
  const before = await top()
  assert.ok(await dialog.evaluate(el => { el.scrollTo(0, 9999); return el.scrollTop > 100 }))
  assert.equal(await top(), before)
  assert.ok(await side.evaluate(el => el.scrollHeight <= el.clientHeight && el.getBoundingClientRect().bottom <= el.closest('dialog').getBoundingClientRect().bottom))

  // The question is in view at the bottom, and the details stay where they are.
  // Nothing stops before the answer.
  const scrolled = await dialog.evaluate(el => el.scrollTop)
  await side.getByRole('button', { name: 'Stop' }).click()
  assert.ok(await inView(dialog.getByRole('alertdialog').getByRole('button', { name: 'Cancel' })))
  assert.equal(await dialog.evaluate(el => el.scrollTop), scrolled)
  assert.equal(await top(), before)
  await dialog.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click()
  assert.equal((await calls(page)).filter(c => c.startsWith('StopMachine')).length, 0)

  // The reason of a failed check names the check.
  await page.evaluate(() => { window.answers.CheckPort = () => ({ ok: false, message: 'No program accepted the connection.' }) })
  await dialog.getByRole('button', { name: 'Check Port 8080' }).click()
  await dialog.getByText('Port 8080 failed').waitFor()
  await dialog.getByText('Port 8080 No program accepted the connection.').waitFor()
  assert.ok(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth))

  // Removal is in a group of its own.
  await dialog.getByRole('button', { name: 'Close Details' }).click()
  await page.getByRole('button', { name: 'Web Server', exact: true }).first().click()
  assert.equal(await side.locator('hr:last-of-type + button').innerText(), 'Remove Machine')
  assert.deepEqual(errors, [])
})
