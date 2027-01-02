import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, inView, ubuntu } from './fixture.mjs'

const lab = { kind: 'ssh', distribution: '', user: 'ann', uid: 1000, name: 'Lab', address: '192.0.2.1', port: 2222, fingerprint: 'SHA256:' + 'aB3/'.repeat(10) + 'xyz' }
const entry = { name: 'Lab', user: 'ann', address: '192.0.2.1 port 2222', fingerprint: lab.fingerprint }

// open shows the dialog with the remote hosts that are in the list now.
async function open(t, platform, extra, hosts = [entry]) {
  const { page, errors } = await desktop(t, platform, extra)
  const dialog = page.getByRole('dialog')
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.evaluate(hosts => {
    window.hosts = hosts
    const first = window.answers.Targets
    window.answers.Targets = () => ({ ...first(), hosts: window.hosts })
    window.answers.SelectTarget = (kind, name) => {
      window.reply.target = window.chosen ?? window.reply.target
      return { target: window.reply.target, error: null, notice: '' }
    }
  }, hosts)
  await page.locator('.host-button').click()
  await page.getByRole('dialog', { name: 'Change Host' }).waitFor()
  await button('Add Host').waitFor()
  const calls = () => page.evaluate(() => window.calls.filter(c => /^(SelectTarget|CheckHost|AddHost|RemoveHost|PickKeyFile)/.test(c)))
  return { page, errors, dialog, button, calls }
}

test('each computer offers the hosts that it can use', async t => {
  const { page, errors, dialog, button, calls } = await open(t, 'linux')
  assert.match(await dialog.innerText(), /This Computer\s+In use as local\s+Remote Hosts\s+Add Host\s+Lab\s+ann@192\.0\.2\.1 port 2222/i)
  assert.equal(await dialog.getByText('WSL').count(), 0)
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  assert.equal(await dialog.getByText('This Computer').or(dialog.getByText('local', { exact: true })).count(), 0)
  await page.keyboard.press('Escape')
  await page.locator('.host-button').click()
  await page.evaluate(lab => { window.chosen = lab }, lab)
  await dialog.getByRole('button', { name: 'Lab ann@' }).click()
  await page.locator('.host-button').getByText('Lab · ann').waitFor()

  // A dialog covers the header, so it names the host too.
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  await dialog.locator('.dialog-title').getByText('Lab · ann').waitFor()
  await page.keyboard.press('Escape')
  await page.waitForFunction(() => !document.querySelector('dialog')) // a key before that is for the dialog
  await page.keyboard.press('7')
  await page.getByRole('tab', { name: 'Host' }).or(page.getByRole('button', { name: 'Host', exact: true })).last().click()
  const settings = page.locator('article')
  assert.match(await settings.innerText(), /Remote Host\s+Lab\s+Address\s+192\.0\.2\.1 port 2222\s+Host Key\s+SHA256:/)
  await settings.getByRole('button', { name: 'Change Host' }).click()
  await dialog.getByText('In use as ann').waitFor()
  await dialog.getByRole('button', { name: 'This Computer' }).click()
  assert.deepEqual(await calls(), ['SelectTarget ssh Lab', 'SelectTarget  '])
  assert.deepEqual(errors, [])
})

test('Windows lists its distributions and the remote hosts', async t => {
  const { errors, dialog, button, calls } = await open(t, 'windows', ubuntu, [])
  assert.match(await dialog.innerText(), /WSL Distributions\s+Use WSL Default\s+Ubuntu\s+In use as dev\s+Test Distribution[^]*Remote Hosts\s+Add Host\s+Desktop can manage Scuro on another Linux computer over SSH\./i)
  assert.equal(await dialog.getByText('This Computer').count(), 0)
  await button('Test Distribution').click()
  assert.deepEqual(await calls(), ['SelectTarget wsl Test Distribution'])
  assert.deepEqual(errors, [])
})

test('a host is added only after its key was compared', async t => {
  const { page, errors, dialog, button, calls } = await open(t, 'linux', {}, [])
  await button('Add Host').click()
  const field = name => dialog.getByLabel(name, { exact: true })
  assert.equal(await field('Name').evaluate(el => el === document.activeElement), true)
  assert.equal(await button('Check Host').isDisabled(), true)
  await field('Name').fill(' Lab ')
  await field('Address').fill('192.0.2.1')
  await field('Linux Account').fill('ann')
  await field('Port').fill('70000')
  assert.equal(await button('Check Host').isDisabled(), true)
  await field('Port').fill('2222')

  await page.evaluate(() => { window.answers.PickKeyFile = () => ({ name: '', error: 'This is the public key.' }) })
  await button('Choose Key File').click()
  await dialog.getByRole('alert').getByText('This is the public key.').waitFor()
  await page.evaluate(() => { window.answers.PickKeyFile = () => ({ name: 'lab key', error: '' }) })
  await button('Choose Key File').click()
  await dialog.getByText('lab key').waitFor()
  await page.evaluate(() => {
    window.requests = []
    window.answers.CheckHost = q => { window.requests.push(q); return { error: 'Lab did not answer in time.', token: '', address: '', key_type: '', fingerprint: '' } }
  })
  await button('Check Host').click()
  await dialog.getByRole('alert').getByText('Lab did not answer in time.').waitFor()
  await button('Use Default Keys').click()
  await page.evaluate(fingerprint => {
    window.answers.CheckHost = q => { window.requests.push(q); return { error: '', token: 'check-1', address: '192.0.2.1 port 2222', key_type: 'ED25519', fingerprint } }
    window.answers.AddHost = () => 'Lab did not accept the SSH key.'
  }, lab.fingerprint)
  await button('Check Host').click()
  await page.getByRole('dialog', { name: 'Compare Host Key' }).waitFor()
  assert.deepEqual(await page.evaluate(() => window.requests), [true, false].map(key_file => ({ name: ' Lab ', address: '192.0.2.1', port: 2222, user: 'ann', key_file })))
  assert.match(await dialog.innerText(), /Lab\s+Address\s+ann@192\.0\.2\.1 port 2222\s+Key Type\s+ED25519\s+Fingerprint\s+SHA256:/)
  assert.equal(await button('Add Host').isDisabled(), true)
  await dialog.getByLabel('Both fingerprints are the same').check()
  await button('Add Host').click()
  await dialog.getByRole('alert').getByText('did not accept the SSH key').waitFor()

  // The way back keeps the form, and a new check needs a new comparison.
  await button('Back').click()
  assert.equal(await field('Address').inputValue(), '192.0.2.1')
  await button('Check Host').click()
  assert.equal(await button('Add Host').isDisabled(), true)
  await page.setViewportSize({ width: 740, height: 520 })
  assert.ok(await inView(button('Add Host')))
  await page.evaluate(lab => { window.answers.AddHost = () => ''; window.chosen = lab }, lab)
  await dialog.getByLabel('Both fingerprints are the same').check()
  await button('Add Host').click()
  await page.locator('.host-button').getByText('Lab · ann').waitFor()
  assert.equal(await dialog.count(), 0)
  assert.deepEqual((await calls()).slice(-2), ['AddHost check-1 ' + lab.fingerprint, 'SelectTarget ssh Lab'])
  assert.deepEqual(errors, [])
})

test('a remote host is removed after a question', async t => {
  const { page, errors, dialog, button, calls } = await open(t, 'linux', { target: lab }, [entry, { ...entry, name: 'Office' }])
  await button('Remove Office').click()
  await page.getByRole('dialog', { name: 'Remove Host' }).getByText('its machines keep running').waitFor()
  await button('Cancel').click()
  const reads = () => page.evaluate(() => window.reads)
  await page.evaluate(() => {
    window.reads = 0
    const read = window.answers.Overview
    window.answers.Overview = () => { window.reads++; return read() }
    window.answers.RemoveHost = name => {
      window.hosts = window.hosts.filter(h => h.name !== name)
      if (name === 'Lab') window.reply.target = { kind: 'linux', distribution: '', user: 'local', uid: 1000, name: '', address: '', port: 0, fingerprint: '' }
      return ''
    }
  })
  await button('Remove Office').click()
  await button('Remove Host').click()
  await button('Remove Lab').waitFor()
  assert.equal(await button('Remove Office').count(), 0)
  assert.equal(await reads(), 0) // the selected host stays

  await button('Remove Lab').click()
  await button('Remove Host').click()
  await dialog.getByText('In use as local').waitFor()
  await page.keyboard.press('Escape')
  await page.locator('.host-button').getByText('local@workstation').waitFor()
  assert.deepEqual(await calls(), ['RemoveHost Office', 'RemoveHost Lab'])
  assert.deepEqual(errors, [])
})
