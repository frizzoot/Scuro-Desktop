import assert from 'node:assert/strict'
import { test } from 'node:test'
import { desktop } from './fixture.mjs'

// Two hosts are paired. This one can connect only to the first.
const pair = async page => {
  await page.evaluate(() => {
    const { inventory } = window.reply
    inventory.peers = [
      { ref: 'peer-1', name: 'lab', address: 'agent@10.0.0.21', fingerprint: '0123 4567 89ab cdef 0123 4567', paired: 1794700800 },
      { ref: 'peer-2', name: 'laptop', address: '', fingerprint: 'ffff ffff ffff ffff ffff ffff', paired: 0 },
    ]
    inventory.routes.push(
      { from: 'dev', to: 'model-server.lab', port: 8080, status: 'Remote', note: 'Remote policy and availability are not verified' },
      { from: 'laptop/app', to: 'dev', port: 9000, status: 'Remote', note: 'Remote caller permission. The connection is not verified' })
  })
  await page.keyboard.press('F5')
  await page.getByTitle('Peers: 2').waitFor()
}

test('A paired host shows its connections and answers a check', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  await page.getByTitle('Peers: 0').click()
  await page.getByText('No entries in this view.').waitFor()
  await page.getByText('Pair a host in a terminal').waitFor()

  await pair(page)
  const rows = page.locator('article tbody tr')
  assert.match(await rows.nth(0).innerText(), /lab\s+agent@10\.0\.0\.21\s+1\s/)
  assert.match(await rows.nth(1).innerText(), /laptop\s+None\s+1\s+Unknown/)
  await page.getByRole('button', { name: 'lab', exact: true }).click()
  await dialog.getByRole('heading', { name: 'Paired Host lab' }).waitFor()
  await dialog.getByText('0123 4567 89ab cdef 0123 4567').waitFor()
  assert.deepEqual(await page.evaluate(() => window.calls), [], 'Opening the details asked the other host')

  // One check at a time. It does not change anything, so it is no activity.
  await page.evaluate(() => { window.answers.CheckPeer = () => new Promise(done => window.answer = done) })
  await dialog.getByRole('button', { name: 'Check Connection' }).click()
  await dialog.getByText('Checking…').waitFor()
  await dialog.getByRole('button', { name: 'Check Connection' }).click({ force: true })
  await page.evaluate(() => window.answer({ ok: false, message: 'Cannot reach lab: connection refused.' }))
  await dialog.getByRole('status').getByText('connection refused').waitFor()
  await page.evaluate(() => { window.answers.CheckPeer = () => ({ ok: true, message: 'lab answered.' }) })
  await dialog.getByRole('button', { name: 'Check Connection' }).click()
  await dialog.getByRole('status').getByText('lab answered.').waitFor()
  assert.equal(await dialog.getByRole('status').getByText('lab answered.').innerText(), 'lab answered.', 'The name of the host changed')
  assert.deepEqual(await page.evaluate(() => window.calls), ['CheckPeer peer-1', 'CheckPeer peer-1'])

  // A route leads to its machine and its host, and back.
  await dialog.getByRole('button', { name: 'dev to model-server.lab' }).click()
  await dialog.getByText('model-server.lab.scuro:8080').waitFor()
  await dialog.getByRole('button', { name: 'lab', exact: true }).click()
  await dialog.getByRole('heading', { name: 'Paired Host lab' }).waitFor()
  await dialog.getByRole('button', { name: 'Close' }).click()

  // This host cannot connect to a host without an address. A program there
  // does not use a name that this host knows.
  await page.getByRole('button', { name: 'laptop', exact: true }).click()
  await dialog.getByText('this host cannot connect to laptop').waitFor()
  assert.equal(await dialog.getByRole('button', { name: 'Check Connection' }).count(), 0)
  await dialog.getByRole('button', { name: 'laptop/app to dev' }).click()
  await dialog.getByRole('heading', { name: 'laptop/app to dev' }).waitFor()
  assert.equal(await dialog.getByText('.scuro:').count(), 0)
  assert.deepEqual(errors, [])
})

test('The policy form takes a machine on a paired host', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  await page.evaluate(() => {
    window.answers.EditPolicy = () => ({ ...window.recipe, error: '', token: 'draft-1', label: 'Development', name: 'dev', read_only: '', live: true, saved_differs: false })
    window.answers.ReviewEdit = (_, edits) => { window.edits = edits; return { error: '', problems: null, token: 'review-1', live: true, now: [{ kind: 'added', text: 'remote' }], next: null, unclear: false, only_removes: false } }
  })
  const edit = async () => {
    await page.getByRole('button', { name: 'Development', exact: true }).first().click()
    await dialog.getByRole('button', { name: 'Edit Policy' }).click()
    await dialog.getByText('The other machine must also accept the connection.').waitFor()
  }
  await edit()
  assert.equal(await dialog.getByText('paired host').count(), 0, 'The form names paired hosts, but there are none')
  await dialog.getByRole('button', { name: 'Close Details' }).click()
  await page.locator('dialog').waitFor({ state: 'detached' })

  await pair(page)
  await edit()
  await dialog.getByText('web.lab').waitFor()
  await dialog.getByText('lab/web').waitFor()
  await dialog.getByLabel('Hostname').fill('model-server.lab')
  await dialog.getByRole('group', { name: 'Routes' }).getByLabel('Port').fill('8080')
  await dialog.getByRole('button', { name: 'Review Changes' }).click()
  await dialog.getByRole('button', { name: 'Back to Edit' }).waitFor()
  assert.deepEqual(await page.evaluate(() => window.edits.add_routes), [{ to: 'model-server.lab', port: 8080 }])
  assert.deepEqual(errors, [])
})
