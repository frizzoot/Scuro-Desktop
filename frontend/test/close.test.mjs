import test from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

const running = [{ ref: 'dev-1', name: 'dev', label: 'Development' }, { ref: 'research-1', name: 'research', label: 'Research' }]
const none = { change: '', copying: '', distribution: '', machines: [] }

async function open(t, closing) {
  const { page, errors } = await desktop(t, 'windows')
  await page.evaluate(closing => {
    window.answers.Closing = () => closing
    window.answers.KeepMachines = () => ''
    window.answers.Leave = () => {}
  }, { ...none, ...closing })
  const question = page.getByRole('alertdialog', { name: 'Close Scuro Desktop?' })
  return {
    page, errors, question,
    button: name => question.locator('.actions').getByRole('button', { name, exact: true }),
    ask: () => page.evaluate(() => window.events.closing()),
    calls: () => page.evaluate(() => window.calls.filter(c => /^(KeepMachines|StopMachine|Leave)/.test(c))),
  }
}

test('machines can keep running without the window', async t => {
  const { page, errors, question, button, ask, calls } = await open(t, { distribution: 'Ubuntu', machines: running })
  await page.keyboard.press('Control+k') // another dialog is open
  await ask()
  await question.getByText('Development and Research are running in Ubuntu.').waitFor()
  assert.ok(await button('Keep Running').evaluate(b => b === document.activeElement))
  await ask()
  assert.equal(await question.count(), 1)
  await button('Cancel').click()
  await page.locator('dialog.closing').waitFor({ state: 'detached' })
  assert.deepEqual(await calls(), [])
  await page.evaluate(() => { window.answers.KeepMachines = () => 'Desktop could not keep the machines running.' })
  await ask()
  await button('Keep Running').click()
  await question.getByRole('alert').getByText('could not keep').waitFor()
  await button('Close Anyway').waitFor()
  await page.evaluate(() => { window.answers.KeepMachines = () => '' })
  await button('Keep Running').click()
  await page.waitForFunction(() => window.calls.includes('Leave'))
  assert.deepEqual(await calls(), ['KeepMachines', 'KeepMachines', 'Leave'])
  assert.deepEqual(errors, [])
})

test('machines stop one after the other before the window closes', async t => {
  const { page, errors, question, button, ask, calls } = await open(t, { distribution: 'Ubuntu', machines: running })
  await page.evaluate(() => {
    window.answers.StopMachine = ref => ref === 'dev-1'
      ? { status: 'done', message: 'Development is stopped.', name: 'dev' }
      : { status: 'failed', message: 'Research did not stop.', name: 'research' }
  })
  await ask()
  await button('Stop and Close').click()
  await question.getByRole('alert').getByText('Research did not stop.').waitFor()
  await question.getByText('Research is running in Ubuntu.').waitFor()
  assert.deepEqual(await calls(), ['StopMachine dev-1', 'StopMachine research-1'])
  await page.evaluate(() => { window.answers.StopMachine = () => ({ status: 'done', message: 'Stopped.', name: '' }) })
  await button('Stop and Close').click()
  await page.waitForFunction(() => window.calls.includes('Leave'))
  assert.deepEqual(await calls(), ['StopMachine dev-1', 'StopMachine research-1', 'StopMachine research-1', 'Leave'])
  assert.deepEqual(errors, [])
})

test('Cancel ends the stops, and the window stays', async t => {
  const { page, errors, question, button, ask, calls } = await open(t, { distribution: 'Ubuntu', machines: running })
  await page.evaluate(() => { window.answers.StopMachine = () => new Promise(done => { window.finish = () => done({ status: 'done', message: 'Development is stopped.', name: 'dev' }) }) })
  await ask()
  await button('Stop and Close').click()
  await question.getByText('Stopping.').waitFor()
  await button('Cancel').click()
  await page.locator('dialog.closing').waitFor({ state: 'detached' })
  await page.evaluate(() => window.finish())
  await page.locator('footer').getByText('Development is stopped.').waitFor()
  assert.deepEqual(await calls(), ['StopMachine dev-1'])
  assert.deepEqual(errors, [])
})

test('a change and a copy ask before the window closes', async t => {
  const { page, errors, question, button, ask, calls } = await open(t, { change: 'Development', copying: 'Research' })
  await ask()
  await question.getByText('Scuro is still working on Development.').waitFor()
  await question.getByText('The copy with Research is not finished.').waitFor()
  assert.equal(await button('Keep Running').count(), 0)
  assert.ok(await button('Cancel').evaluate(b => b === document.activeElement))
  await button('Close Anyway').click()
  await page.waitForFunction(() => window.calls.includes('Leave'))
  assert.deepEqual(await calls(), ['Leave'])
  assert.deepEqual(errors, [])
})

test('without a question, no dialog opens', async t => {
  const { page, errors, question, ask } = await open(t, {})
  await ask()
  await page.waitForTimeout(100)
  assert.equal(await question.count(), 0)
  assert.deepEqual(errors, [])
})

test('the question names the machine with a terminal in Live View', async t => {
  const { page, errors, question, button, ask, calls } = await open(t, { terminal: 'Development' })
  await ask()
  await question.getByText('The terminal of Development in Live View closes with the window, and the programs that run in it stop.').waitFor()
  await button('Cancel').click()
  await page.locator('dialog.closing').waitFor({ state: 'detached' })
  assert.deepEqual(await calls(), [])
  assert.deepEqual(errors, [])
})
