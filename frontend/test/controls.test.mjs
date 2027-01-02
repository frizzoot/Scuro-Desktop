import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

const free = { network: false, machines: false, releasing: false, host_network: false, host_machines: false, blocked: false, fixed: false, problem: '',
  list: [{ name: 'dev', state: 'running', held: false, gpu: true, problem: '' }, { name: 'research', state: 'paused', held: false, gpu: false, problem: '' }] }

async function open(t, controls) {
  const { page, errors } = await desktop(t, 'linux', { controls })
  const box = page.getByRole('group', { name: 'All My Machines' })
  const button = name => box.getByRole('button', { name, exact: true })
  return {
    page, errors, box, button, dialog: page.getByRole('alertdialog'),
    calls: () => page.evaluate(() => window.calls.filter(c => c.startsWith('ControlMachines'))),
    show: async next => {
      await page.evaluate(next => { window.reply.controls = next }, next)
      await page.keyboard.press('F5')
      await page.waitForFunction(() => !document.querySelector('footer [aria-label=Refresh]').disabled)
    },
  }
}

test('all machines are paused and resumed after a question', async t => {
  const { page, errors, box, button, dialog, calls } = await open(t, free)
  await page.evaluate(free => {
    window.answers.ControlMachines = action => {
      window.reply.controls = action === 'pause' ? { ...free, machines: true, blocked: true, list: free.list.map(m => ({ ...m, state: 'paused', held: m.name === 'dev' })) } : free
      return { status: 'done', message: action === 'pause' ? 'Your machines are paused.' : 'Your machines are no longer paused.', name: '' }
    }
  }, free)
  await button('Pause All').click()
  await dialog.getByText('A pause is not a backup or a snapshot.').waitFor()
  await dialog.getByText('the 2 machines of this account').waitFor()
  await dialog.getByText('A GPU can finish work that it has already received.').waitFor()
  assert.equal(await dialog.getByRole('button', { name: 'Cancel' }).evaluate(el => el === document.activeElement), true)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  assert.deepEqual(await calls(), [])

  await button('Pause All').click()
  await dialog.getByRole('button', { name: 'Pause All' }).click()
  await page.getByText('Your machines are paused.').first().waitFor()
  await box.getByText('You paused all machines. None can start. 2 of 2 are paused. 1 machine was already paused and stays paused.').waitFor()
  await box.getByText('It stays blocked while the machines are paused.').waitFor()
  await button('Block Networking').waitFor() // a separate hold
  await button('Resume All').click()
  await dialog.getByRole('button', { name: 'Resume All' }).click()
  await button('Pause All').waitFor()
  assert.deepEqual(await calls(), ['ControlMachines pause', 'ControlMachines resume'])
  await page.getByRole('button', { name: 'Activity' }).click()
  await page.getByRole('dialog').getByText('Pause All Machines').waitFor()
  assert.deepEqual(errors, [])
})

test('what is asked for and what is in force are separate', async t => {
  const { page, errors, box, button, show, calls } = await open(t, { ...free, host_network: true, host_machines: true, blocked: true })
  assert.equal(await button('Block Networking').isDisabled(), true)
  assert.equal(await button('Pause All').isDisabled(), true)
  await box.getByText('Root blocked it for all machines on this host.').waitFor()
  await box.getByText('Root paused all machines on this host.').waitFor()

  await show({ ...free, network: true, host_network: true, blocked: true })
  await box.getByText('You blocked it. Root blocked it for all machines on this host.').waitFor()
  assert.equal(await button('Restore Networking').isEnabled(), true)

  await show({ ...free, machines: true, releasing: true, blocked: true, list: [{ ...free.list[1], held: true, problem: 'QMP unavailable' }] })
  await box.getByText('Resume incomplete').waitFor()
  await box.getByText('research: QMP unavailable').waitFor()
  assert.equal(await button('Resume All').isEnabled(), true)

  await show({ ...free, fixed: true })
  await box.getByText('Scuro cannot save this setting').waitFor() // in words, not only on the button
  assert.equal(await button('Pause All').isDisabled(), true)
  assert.match(await button('Pause All').getAttribute('title'), /cannot save/)

  await show({ ...free, list: [] })
  assert.equal(await box.count(), 0)
  await page.evaluate(() => { window.reply.controlError = 'Scuro did not answer.' })
  await show(null)
  await box.getByText('Control status unavailable').waitFor()
  assert.equal(await box.getByText('Allowed').count(), 0)
  await page.evaluate(() => { window.reply.controlError = '' })
  await button('Retry').click()
  await box.waitFor({ state: 'detached' })
  assert.deepEqual(await calls(), [])
  assert.deepEqual(errors, [])
})

test('an older Scuro has no controls, and a result that is not confirmed is not repeated', async t => {
  const { page, errors, box, button, dialog, show, calls } = await open(t, null)
  assert.equal(await box.count(), 0)
  await show(free)
  await page.evaluate(() => { window.answers.ControlMachines = () => ({ status: 'unknown', message: 'The result is not confirmed.', name: '' }) })
  await button('Block Networking').click()
  await dialog.getByRole('button', { name: 'Block Networking' }).click()
  await page.getByText('The result is not confirmed.').first().waitFor()
  assert.deepEqual(await calls(), ['ControlMachines block'])
  assert.deepEqual(errors, [])
})

test('the controls stay when other lists fail', async t => {
  const { page, errors, box, button, dialog, show } = await open(t, { ...free, network: true, blocked: true })
  const lost = all => page.evaluate(all => {
    Object.assign(window.reply, { machines: null, inventory: null, machineError: 'The machines did not answer.', inventoryError: 'The machines did not answer.' })
    if (all) Object.assign(window.reply, { doctor: null, hostError: 'The machines did not answer.' })
  }, all)
  for (const all of [false, true]) {
    await lost(all)
    await show({ ...free, network: true, blocked: true })
    await page.getByText(all ? 'Scuro unavailable' : 'Machine list unavailable').waitFor()
    await box.getByText('You blocked it.').waitFor()
    await button('Restore Networking').click()
    await dialog.getByRole('button', { name: 'Restore Networking' }).waitFor()
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await page.locator('dialog').waitFor({ state: 'detached' })
  }
  assert.deepEqual(errors, [])
})

test('machines that Scuro could not list are not counted as none', async t => {
  const { page, errors, box, button, dialog, show } = await open(t, { ...free, list: [], problem: 'Cannot inspect live VMs: timeout' })
  await box.getByText('Cannot inspect live VMs').waitFor()
  await button('Pause All').click()
  await dialog.getByText('Scuro could not list the machines now.').waitFor()
  assert.equal(await dialog.getByText('0 machines').count(), 0)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await page.locator('dialog').waitFor({ state: 'detached' })
  await page.locator('footer').getByText('Partial Read').waitFor()
  await show({ ...free, list: [] })
  await box.waitFor({ state: 'detached' })
  assert.deepEqual(errors, [])
})

test('Machines has the same controls, for all machines and not only the listed ones', async t => {
  const list = ['a', 'b', 'c', 'd', 'e', 'f', 'a-very-long-hostname-of-a-machine'].map(name => ({ name, state: 'running', held: false, gpu: false, problem: '' }))
  const { page, errors, box, button, dialog, show } = await open(t, { ...free, list })
  await page.getByRole('button', { name: 'Machines', exact: true }).first().click()
  await page.getByLabel('Filter by State').selectOption('stopped')
  await box.getByText('All my machines').waitFor()
  await button('Block Networking').click()
  await dialog.getByText('the 7 machines of this account').waitFor()
  await dialog.getByText('a, b, c, d, e and 2 more').waitFor()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await page.locator('dialog').waitFor({ state: 'detached' })

  // The question names what stays, and the screen takes the focus when the group goes.
  await show({ ...free, network: true, machines: true, blocked: true, host_network: true })
  await page.evaluate(free => { window.answers.ControlMachines = () => { window.reply.controls = { ...free, list: [] }; return { status: 'done', message: 'Your block ended.', name: '' } } }, free)
  await button('Restore Networking').click()
  await dialog.getByText('stays blocked while the machines are paused').waitFor()
  await dialog.getByText('Root also blocked the network of all machines on this host').waitFor()
  await dialog.getByRole('button', { name: 'Restore Networking' }).click()
  await page.locator('dialog').waitFor({ state: 'detached' })
  await box.waitFor({ state: 'detached' })
  assert.notEqual(await page.evaluate(() => document.activeElement.tagName), 'BODY')
  assert.deepEqual(errors, [])
})

test('Activity leads to the controls', async t => {
  const { page, errors, box, button, dialog } = await open(t, { ...free, network: true, blocked: true })
  await page.evaluate(() => { window.answers.ControlMachines = () => ({ status: 'unknown', message: 'The result is not confirmed.', name: '' }) })
  await button('Restore Networking').click()
  await dialog.getByRole('button', { name: 'Restore Networking' }).click()
  await page.locator('dialog').waitFor({ state: 'detached' })
  await page.getByRole('button', { name: 'Machines', exact: true }).first().click()
  await page.getByRole('button', { name: 'Activity' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'View Block and Pause' }).click()
  await page.getByRole('heading', { name: 'Home', exact: true }).waitFor()
  assert.equal(await box.evaluate(e => e === document.activeElement), true)
  assert.deepEqual(errors, [])
})
