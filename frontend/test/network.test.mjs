import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

async function open(t) {
  const { page, errors } = await desktop(t)
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  const dialog = page.getByRole('dialog')
  const box = dialog.locator('details.network')
  await box.waitFor()
  return {
    page, errors, dialog, box, refresh: box.getByRole('button', { name: 'Refresh Network Activity' }),
    reads: () => page.evaluate(() => window.calls.filter(c => c === 'NetworkActivity dev-1').length),
  }
}

test('network activity is read only when the user asks', async t => {
  const { page, errors, box, refresh, reads } = await open(t)
  assert.equal(await reads(), 0)
  await box.locator('summary').click()
  await box.getByText('No rule for this destination').waitFor()
  assert.equal(await reads(), 1)
  await box.getByText('<b>api.example.com</b>:443').waitFor() // text from the guest stays text
  await box.getByText('too many new connections (2)').waitFor()
  assert.equal(await box.locator('table').count(), 2)
  assert.match(await box.locator('table').nth(1).innerText(), /Refused Requests on Open Connections[^]*Method not allowed/i)
  assert.equal(await box.getByText('old row').count(), 0)
  await box.locator('summary').click()
  await box.locator('summary').click()
  assert.equal(await reads(), 1)

  await page.evaluate(() => { window.network = { ...window.network, rows: [], dropped: 3 } })
  await refresh.click()
  await box.getByText('No connections yet.').waitFor()
  await box.getByText('removed 3 old rows').waitFor()
  await box.getByText('too many new connections (2)').waitFor() // also without a row
  assert.equal(await reads(), 2)
  assert.doesNotMatch(await page.evaluate(() => JSON.stringify({ ...localStorage })), /example/)
  assert.deepEqual(errors, [])
})

test('an older Scuro shows its refusals, and an error shows its reason', async t => {
  const { page, errors, box, refresh } = await open(t)
  await page.evaluate(() => { window.network = { error: null, missing: 'This version of Scuro does not record network activity.', rows: null, events: null } })
  await box.locator('summary').click()
  await box.getByText('does not record').waitFor()
  await box.getByText('example.com:443').waitFor()
  assert.equal(await refresh.count(), 0)

  await page.keyboard.press('Escape')
  await page.evaluate(() => { window.network = { error: { kind: 'retry', message: 'The machine belongs to another user.' }, missing: '', rows: null, events: null } })
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  await box.locator('summary').click()
  await box.getByText('another user').waitFor()
  assert.equal(await box.getByText('example.com:443').count(), 0)
  await refresh.waitFor()
  assert.deepEqual(errors, [])
})
