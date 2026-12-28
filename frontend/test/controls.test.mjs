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
      return { status: 'done', message: action === 'pause' ? 'Your machines are paused.' : 'Your pause of the machines ended.', name: '' }
    }
  }, free)
  await button('Pause All').click()
  await dialog.getByText('This is not a backup or a snapshot.').waitFor()
  await dialog.getByText('the 2 machines of this account').waitFor()
  await dialog.getByText('Work that a graphics card already has can continue.').waitFor()
  assert.equal(await dialog.getByRole('button', { name: 'Cancel' }).evaluate(el => el === document.activeElement), true)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  assert.deepEqual(await calls(), [])

  await button('Pause All').click()
  await dialog.getByRole('button', { name: 'Pause All' }).click()
  await page.getByText('Your machines are paused.').first().waitFor()
  await box.getByText('You paused all machines. None can start. 2 of 2 are paused. 1 was paused by itself and stays paused.').waitFor()
  await box.getByText('It stays blocked while the machines are held.').waitFor()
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
  await box.getByText('The administrator of this host blocks it.').waitFor()
  await box.getByText('The administrator of this host holds them.').waitFor()

  await show({ ...free, network: true, host_network: true, blocked: true })
  await box.getByText('You blocked it. The administrator of this host blocks it.').waitFor()
  assert.equal(await button('Restore Networking').isEnabled(), true)

  await show({ ...free, machines: true, releasing: true, blocked: true, list: [{ ...free.list[1], held: true, problem: 'QMP unavailable' }] })
  await box.getByText('Resume incomplete').waitFor()
  await box.getByText('research: QMP unavailable').waitFor()
  assert.equal(await button('Resume All').isEnabled(), true)

  await show({ ...free, fixed: true })
  await box.getByText('Allowed').first().waitFor()
  assert.equal(await button('Pause All').isDisabled(), true)
  assert.match(await button('Pause All').getAttribute('title'), /cannot save/)

  await show({ ...free, list: [] })
  assert.equal(await box.count(), 0)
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
  await dialog.getByText('Scuro could not list them now.').waitFor()
  assert.equal(await dialog.getByText('0 machines').count(), 0)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await page.locator('dialog').waitFor({ state: 'detached' })
  await page.locator('footer').getByText('Partial Read').waitFor()
  await show({ ...free, list: [] })
  await box.waitFor({ state: 'detached' })
  assert.deepEqual(errors, [])
})
