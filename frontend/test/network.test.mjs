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

test('a refused site gets a reviewed rule, and the record shows a new connection', async t => {
  const { page, errors, dialog, box, refresh } = await open(t)
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    window.answers.ReviewRule = () => ({ error: '', problems: null, token: 'r-1', live: true, now: [{ kind: 'added', text: 'egress to files.example.org:443 (read-only)' }], next: [], unclear: false, only_removes: false, rule: 'files.example.org:443', live_only: false })
    window.answers.ApplyPolicy = () => window.outcome
    window.outcome = { status: 'rejected', message: 'Nothing was applied. Another action runs.', name: 'dev', comparison: null }
  })
  await box.locator('summary').click()
  const review = button('Review Rule for files.example.org:443')
  await review.waitFor()
  assert.equal(await dialog.getByRole('button', { name: /^Review Rule for/ }).count(), 1)
  await review.click()
  await dialog.getByText('Scuro has not looked up this name').waitFor()
  await dialog.getByText('None. The next start already allows this.').waitFor()
  await dialog.getByText('Other changes that wait for the next start stay as they are.').waitFor()
  await button('Cancel').click()
  await box.getByText('No rule for this destination').waitFor() // still open, and not read again

  // A refusal keeps the review on screen, but it cannot be sent again.
  await review.click()
  await button('Apply Now').click()
  await dialog.getByText('Another action runs.').waitFor()
  assert.equal(await button('Apply Now').count(), 0)
  await button('Review Again').click()

  await page.evaluate(() => { window.outcome = { status: 'done', message: 'The new network rules of Development are in force and saved.', name: 'dev', comparison: null } })
  await button('Apply Now').click()
  await box.getByText('Rule in force').waitFor()
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('ApplyPolicy')).length), 2)
  const says = async (change, text) => {
    await page.evaluate(change)
    await refresh.click()
    await box.locator('.since').getByText(text).waitFor()
  }
  await says(() => { window.network = { ...window.network } }, 'No new connection since the review')
  // Another site does not count, and neither does another result.
  await says(() => { window.network = { ...window.network, seq: 11, rows: [{ ...window.network.rows[1], seq: 11 }, { ...window.network.rows[0], result: 'Name not found', tone: 'error', seq: 10 }] } }, 'The machine tried again')
  // The row of a connection can be among the removed ones, also when a later failure is there.
  await says(() => { window.network = { ...window.network, dropped: 1 } }, 'Result unknown')
  await says(() => { window.network = { ...window.network, seq: 12, rows: [{ ...window.network.rows[1], site: 'files', result: 'Opened', tone: 'ok', seq: 12 }] } }, 'New connection observed')
  await says(() => { window.network = { ...window.network, epoch: 'f' } }, 'Result unknown')
  assert.doesNotMatch(await page.evaluate(() => JSON.stringify({ ...localStorage })), /example/)
  assert.deepEqual(errors, [])
})

test('a rule without a confirmed result has no evidence, and full access is an edit', async t => {
  const { page, errors, dialog, box } = await open(t)
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    window.answers.ReviewRule = () => ({ error: '', problems: null, token: 'r-1', live: true, now: [{ kind: 'added', text: 'egress' }], next: [], unclear: false, only_removes: false, rule: 'files.example.org:443', live_only: true })
    window.answers.ApplyPolicy = () => ({ status: 'unknown', message: 'The result is not confirmed.', name: 'dev', comparison: null })
    window.answers.EditPolicy = () => ({ ...window.recipe, token: 'd', label: 'Development', name: 'dev', read_only: '', live: true, saved_differs: false })
  })
  await box.locator('summary').click()
  await button('Review Rule for files.example.org:443').click()
  await dialog.getByText('Scuro cannot save this rule for the next start').waitFor()
  await dialog.getByText('ends when the machine stops').waitFor()
  await button('Apply Now').click()
  await dialog.getByText('The result is not confirmed.').waitFor()
  await box.getByText('No rule for this destination').waitFor()
  assert.equal(await box.locator('.since').count(), 0)
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('ApplyPolicy')).length), 1)

  await button('Edit Policy for api.example.com:443').click()
  await dialog.getByText('Full access to api.example.com:443 in place of read-only access').waitFor()
  await button('Review Changes').waitFor()
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('ReviewEdit')).length), 0)
  assert.deepEqual(errors, [])
})

test('a later policy edit ends the evidence for a rule', async t => {
  const { page, errors, dialog, box, reads } = await open(t)
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    const change = { error: '', problems: null, token: 'r-1', live: true, now: [{ kind: 'added', text: 'egress' }], next: [], unclear: false, only_removes: false, rule: 'files.example.org:443', live_only: false }
    window.answers.ReviewRule = () => change
    window.answers.ReviewEdit = () => ({ ...change, token: 'e-1', rule: '', only_removes: true, now: [{ kind: 'removed', text: 'egress' }] })
    window.answers.ApplyPolicy = () => window.outcome
    window.answers.EditPolicy = () => ({ ...window.recipe, token: 'd', label: 'Development', name: 'dev', read_only: '', live: true, saved_differs: false })
    window.outcome = { status: 'done', message: 'The new network rules are in force and saved.', name: 'dev', comparison: null }
  })
  const grant = async () => {
    await button('Review Rule for files.example.org:443').click()
    await button('Apply Now').click()
    await box.getByText('Rule in force').waitFor()
  }
  const edit = async () => {
    await button('Edit Policy').click()
    await dialog.getByRole('button', { name: /^Remove deb/ }).click()
    await button('Review Changes').click()
    await button('Apply Now').click()
  }
  await box.locator('summary').click()
  await grant()

  // A cancelled or refused edit changes nothing.
  await page.evaluate(() => { window.outcome = { ...window.outcome, status: 'rejected', message: 'Nothing was applied.' } })
  await edit()
  await dialog.getByText('Nothing was applied.').first().waitFor()
  await button('Cancel').click()
  await box.getByText('Rule in force').waitFor()

  for (const status of ['done', 'unknown']) {
    const before = await reads()
    await page.evaluate(status => { window.outcome = { ...window.outcome, status, message: 'The edit is ' + status + '.' } }, status)
    await edit()
    await dialog.getByText('The edit is ' + status + '.').first().waitFor()
    await box.getByText('No rule for this destination').waitFor()
    assert.equal(await box.locator('.since').count(), 0)
    assert.equal(await reads(), before + 1) // still open, so the list is new
    if (status === 'done') {
      await page.evaluate(() => { window.outcome = { ...window.outcome, message: 'Again.' } })
      await grant()
    }
  }
  assert.deepEqual(errors, [])
})
