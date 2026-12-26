import { test } from 'node:test'
import assert from 'node:assert/strict'
import { upgradeName, upgradeRows, upgradeSteps } from '../src/desktop.ts'
import { desktop } from './fixture.mjs'

const item = (component, name, state, more = {}) => ({
  component, name, state, installed: '', available: '', reason: '', action: 'none', waits_for: null, needs_restart: false, command: '', note: '', ...more,
})
const upgrades = {
  outdated: 5, items: [
    item('programs', 'Helper', 'outdated', { installed: 'v0.1.0', available: 'v0.2.0', reason: 'The installed version is not running yet', action: 'manual', note: 'Stop the VMs', command: 'sudo systemctl restart scuro-helper.service' }),
    item('kernel', 'cpu', 'outdated', { installed: '6.12-scuro-cpu', available: '6.18-scuro-cpu', reason: 'The Scuro package has a newer release', action: 'install' }),
    item('images', 'debian', 'outdated', { installed: 'Release 2', available: 'Release 3', reason: 'The Scuro package has a newer release', action: 'install', waits_for: ['dev'] }),
    item('gpu', 'driver', 'current', { installed: '595.10' }),
    item('images', 'disk', 'unknown', { installed: 'Release 1', note: 'An imported disk has its own system' }),
    item('machines', 'dev', 'outdated', { reason: 'Uses an outdated debian image', action: 'upgrade_vault', needs_restart: true }),
    item('machines', 'web', 'current'),
    item('machines', 'research', 'outdated', { reason: 'Uses an outdated CPU kernel', action: 'restart', needs_restart: true }),
  ],
}

test('each component says what happens to it', () => {
  const machines = [{ name: 'dev', label: 'Development' }]
  const of = (u, all = [u]) => upgradeSteps(u, all, machines).join(' ')
  const old = (component, more) => item(component, 'dev', 'outdated', more)
  assert.equal(of(old('kernel', { action: 'rebuild', reason: 'Linux 6.18 is newer' })), 'Linux 6.18 is newer. The upgrade builds it on this host.')
  assert.equal(of(old('images', { action: 'install', waits_for: ['dev', 'db'] })), 'Stop Development, db first. Their vaults open only with the installed image.')
  assert.equal(of(old('machines', { action: 'upgrade_vault' })), 'Its encrypted vault opens only with the old versions. The upgrade changes the vault to open with the new ones.')
  assert.equal(of(old('machines', { action: 'upgrade_vault', needs_restart: true })), 'Stop this machine before the upgrade. Its encrypted vault can change only while the machine is stopped.')
  // Without another old component, the new ones are installed already.
  const restart = old('machines', { action: 'restart', needs_restart: true })
  assert.equal(of(restart), 'Restart this machine.')
  assert.equal(of(restart, [restart, old('kernel')]), 'Restart this machine after the upgrade.')
  // Only the words of Scuro remain for a step that Desktop does not know.
  assert.equal(of(old('kernel', { action: 'new', note: 'See the guide.' })), 'See the guide.')
  assert.equal(of(item('kernel', 'cpu', 'current')), '')

  assert.deepEqual(upgradeRows(upgrades.items).map(u => upgradeName(u, machines)),
    ['Helper', 'CPU Kernel', 'Image debian', 'Machine Development', 'Machine research', 'Image disk', 'GPU Driver'])
})

test('Upgrades lists the old components first and opens the upgrade in a terminal', async t => {
  const { page, errors } = await desktop(t, 'linux', { upgrades })
  const button = name => page.getByRole('button', { name, exact: true })
  await button('Upgrades 5').click()
  await page.locator('article').getByRole('button', { name: 'Upgrades', pressed: true }).waitFor()
  await page.getByText('5 of 7 components are outdated').waitFor()
  await page.getByText('1 not compared').waitFor()
  const rows = page.locator('.upgrades .finding')
  assert.equal(await rows.count(), 7)
  const text = async i => (await rows.nth(i).innerText()).replace(/\s+/g, ' ')
  assert.equal(await text(1), 'Outdated CPU Kernel Installed 6.12-scuro-cpu Available 6.18-scuro-cpu The Scuro package has a newer release. The upgrade installs it from the Scuro package.')
  assert.match(await text(2), /Stop Development first\. Its vault opens only with the installed image\.$/)
  assert.match(await text(4), /Machine Research Uses an outdated CPU kernel\. Restart this machine after the upgrade\.$/)
  assert.match(await text(5), /^Not Compared Image disk/)
  assert.match(await text(6), /^Current GPU Driver Installed 595\.10$/)
  await button('Copy Command').click()

  // A component with details leads to them, and Esc comes back to the link.
  await button('Machine Development').click()
  const details = page.getByRole('dialog')
  await details.getByText('Stop this machine before the upgrade.').waitFor()
  await page.keyboard.press('Escape')
  await button('Machine Development').and(page.locator(':focus')).waitFor()
  await button('Image debian').click()
  await details.getByRole('heading', { name: 'Image debian' }).waitFor()
  await page.keyboard.press('Escape')
  assert.equal(await button('Image disk').count(), 0)

  await button('Open Upgrade').click()
  await page.waitForFunction(() => window.calls.at(-1) === 'OpenUpgrade')
  assert.equal(await page.getByRole('alert').count(), 0)
  await page.evaluate(() => { window.answers.OpenUpgrade = () => ({ error: 'The terminal did not open.', command: 'scuro upgrade' }) })
  await button('Open Upgrade').click()
  await page.getByRole('alert').getByText('scuro upgrade').waitFor()
  assert.deepEqual(await page.evaluate(() => window.actions), ['copy sudo systemctl restart scuro-helper.service'])

  // The next window opens here again.
  await page.reload()
  await page.getByText('5 of 7 components are outdated').waitFor()
  await page.locator('article').getByRole('button', { name: 'GPUs' }).click()
  await page.locator('article').getByRole('button', { name: 'Upgrades' }).click()
  await button('Open Upgrade').waitFor()
  assert.deepEqual(errors, [])
})

test('a current host and a missing plan look different', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  await button('Upgrades 0').click()
  await page.getByText('No component is outdated').waitFor()
  await page.evaluate(() => Object.assign(window.reply, { upgrades: null, upgradeError: 'Update Scuro, then refresh.' }))
  await button('Refresh').click()
  await button('Upgrades Unknown').waitFor()
  await page.getByRole('heading', { name: 'Upgrades unavailable' }).waitFor()
  await page.getByText('Update Scuro, then refresh.').waitFor()
  await page.keyboard.press('1')
  await page.getByRole('button', { name: /^Partial Read/ }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Upgrades' }).click()
  await page.locator('article').getByRole('button', { name: 'Upgrades', pressed: true }).waitFor()
  assert.deepEqual(errors, [])
})

test('all rows of the host panel fit in the smallest window', async t => {
  const { page, errors } = await desktop(t, 'linux', { upgrades })
  for (const [width, height] of [[740, 520], [1120, 520], [1120, 590], [1120, 600]]) {
    await page.setViewportSize({ width, height })
    for (const side of ['nav', '.host-panel']) assert.ok(await page.locator(side).evaluate(el => el.scrollHeight <= el.clientHeight), side + ' at ' + width + ' by ' + height)
  }
  assert.deepEqual(errors, [])
})
