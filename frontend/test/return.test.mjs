import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, ubuntu } from './fixture.mjs'

const stored = page => page.evaluate(() => JSON.parse(localStorage.getItem('scuro.display.v1')))
const pressed = (page, name) => page.locator('article').getByRole('button', { name, pressed: true }).waitFor()

test('the next window opens on the last screen and its tab', async t => {
  const { page, errors } = await desktop(t, 'windows', ubuntu)
  const screen = name => page.getByRole('navigation', { name: 'Screens' }).getByRole('button', { name }).and(page.locator('[aria-current=page]')).waitFor()
  await page.keyboard.press('3')
  await page.locator('article').getByRole('button', { name: 'Forwards' }).click()
  await pressed(page, 'Forwards')
  await page.reload()
  await screen('Network')
  await pressed(page, 'Forwards')
  // Another screen starts on its first tab again.
  await page.keyboard.press('4')
  await page.keyboard.press('3')
  await pressed(page, 'Routes')

  // A tab that the host panel opened also counts. A filter does not.
  await page.getByRole('complementary').getByRole('button', { name: 'GPUs' }).click()
  await page.reload()
  await pressed(page, 'GPUs')
  await page.getByRole('complementary').getByRole('button', { name: 'Errors' }).click()
  await page.getByLabel('Show Only Warnings and Errors').and(page.locator(':checked')).waitFor()
  await page.reload()
  await pressed(page, 'Host Checks')
  assert.equal(await page.getByLabel('Show Only Warnings and Errors').isChecked(), false)

  // A reset of the settings does not leave the screen.
  await page.keyboard.press('7')
  assert.ok(await page.getByRole('button', { name: 'Reset Display Settings' }).isDisabled(), 'The open screen counted as a setting')
  await page.getByRole('combobox', { name: 'Theme' }).selectOption({ label: 'Light' })
  await page.getByRole('button', { name: 'Reset Display Settings' }).click()
  await page.getByRole('button', { name: 'Reset', exact: true }).click()
  await page.getByRole('heading', { name: 'Settings', exact: true }).waitFor()
  await page.reload()
  await screen('Settings')

  for (const saved of ['{"page":"Nowhere","tab":"Disks"}', '{"page":"constructor"}', '{"page":7}', '{', 'null']) {
    await page.evaluate(text => localStorage.setItem('scuro.display.v1', text), saved)
    await page.reload()
    await screen('Home')
  }
  await page.evaluate(() => localStorage.setItem('scuro.display.v1', '{"page":"Assets","tab":"Forwards"}'))
  await page.reload()
  await pressed(page, 'Images')
  assert.equal((await stored(page)).tab, '')
  assert.deepEqual(errors, [])
})

test('a hostname, a command and an address can be copied', async t => {
  const { page, errors } = await desktop(t, 'windows', ubuntu)
  const copies = () => page.evaluate(() => window.actions.filter(a => a.startsWith('copy ')))
  const button = name => page.getByRole('button', { name, exact: true })
  await button('Development').click()
  await button('Copy Hostname').click()
  // The icon shows the result, so nothing below it moves.
  const row = page.locator('dd', { hasText: 'scuro ssh @dev' })
  const { height } = await row.boundingBox()
  await button('Copy SSH Command').click()
  await row.getByRole('status').getByText('Copied').waitFor()
  assert.equal((await row.boundingBox()).height, height)
  await page.evaluate(() => { window.answers.OpenTerminal = () => ({ error: 'The terminal did not open.', command: 'wsl.exe --exec scuro ssh @dev' }) })
  await button('Open Terminal').click()
  await button('Copy Command').click()
  assert.deepEqual(await copies(), ['copy dev', 'copy scuro ssh @dev', 'copy wsl.exe --exec scuro ssh @dev'])
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' })

  // SSH is not possible now, so there is no command for it.
  await button('Web Server').click()
  await button('Copy Hostname').waitFor()
  assert.equal(await button('Copy SSH Command').count(), 0)
  await page.evaluate(() => { window.runtime.ClipboardSetText = async () => { throw new Error('in use') } })
  await button('Copy Hostname').click()
  await page.getByText('Not Copied').waitFor()
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' })

  await page.evaluate(() => {
    window.runtime.ClipboardSetText = async text => { window.actions.push('copy ' + text); return true }
    window.reply.inventory.routes = [
      { from: 'dev', to: 'web', port: 443, status: 'Allowed', note: '' },
      { from: 'dev', to: 'model.lab', port: 8000, status: 'Remote', note: '' },
      { from: 'host', to: 'dev', port: 22, status: 'Allowed', note: '' } ]
  })
  await button('Refresh').click()
  await page.keyboard.press('3')
  await button('Forwards').click()
  await button('Copy 127.0.0.1:8080').click()
  await button('Routes').click()
  for (const name of ['dev to web on port 443', 'dev to model.lab on port 8000', 'This Host to dev on port 22']) {
    await button(name).click()
    await page.getByRole('dialog').getByText('Port', { exact: true }).waitFor()
    if (await button('Copy Address').count()) await button('Copy Address').click()
    await page.keyboard.press('Escape')
    await page.locator('dialog').waitFor({ state: 'detached' })
  }
  // The names of machines work only inside machines.
  assert.deepEqual((await copies()).slice(3), ['copy 127.0.0.1:8080', 'copy web.scuro:443', 'copy model.lab.scuro:8000'])
  assert.deepEqual(errors, [])
})

test('a return to the window reads the host again only as an option', async t => {
  const { page, errors } = await desktop(t, 'windows', ubuntu)
  await page.evaluate(() => {
    window.reads = 0
    window.answers.Overview = () => { window.reads++; return structuredClone(window.reply) }
    const now = Date.now
    window.later = 0
    Date.now = () => now() + window.later
    // Wait until the page had the time to start a read.
    window.comeBack = async seconds => {
      window.later += seconds * 1000
      window.dispatchEvent(new Event('focus'))
      await new Promise(done => setTimeout(done, 60))
      return window.reads
    }
  })
  const comeBack = seconds => page.evaluate(s => window.comeBack(s), seconds)
  assert.equal(await comeBack(60), 0)
  await page.keyboard.press('7')
  await page.getByLabel('Refresh on Return').selectOption('On')
  assert.equal(await comeBack(60), 1)
  assert.equal(await comeBack(5), 1) // the last read is recent
  assert.equal(await comeBack(6), 2)

  // A dialog keeps what it shows until it closes.
  await page.keyboard.press('1')
  await page.getByRole('button', { name: 'Development' }).first().click()
  assert.equal(await comeBack(60), 2)
  assert.equal(await comeBack(60), 2)
  await page.keyboard.press('Escape')
  await page.waitForFunction(() => window.reads === 3)
  assert.equal(await comeBack(5), 3)

  // One read is enough when the last one still runs.
  await page.evaluate(() => { window.answers.Overview = () => { window.reads++; return new Promise(done => { window.finish = () => done(structuredClone(window.reply)) }) } })
  assert.equal(await comeBack(60), 4)
  assert.equal(await comeBack(60), 4)
  await page.evaluate(() => window.finish())
  await page.reload()
  await page.keyboard.press('7')
  assert.equal(await page.getByLabel('Refresh on Return').inputValue(), 'true')
  assert.deepEqual(errors, [])
})
