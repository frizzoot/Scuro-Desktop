import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, inView } from './fixture.mjs'

async function open(t) {
  const app = await desktop(t)
  const { page } = app
  await page.setViewportSize({ width: 740, height: 520 })
  await page.evaluate(() => {
    window.answers.EditPolicy = () => ({ error: '', token: 'd-1', label: 'Development', name: 'dev', read_only: '', live: false, saved_differs: false,
      vcpus: 2, memory_mib: 1024, host_exec: false, egress: ['example.com port 443'], routes: ['web port 443'], listen: ['Port 8080 from host'], unlisted: [] })
    window.answers.ReviewEdit = () => window.review
    window.review = { error: 'Scuro refused this edit.', problems: ['egress: not valid'] }
  })
  const dialog = page.getByRole('dialog')
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  return { ...app, dialog, button, escape: () => page.keyboard.press('Escape'), top: () => dialog.evaluate(el => el.scrollTop) }
}

test('Escape never drops the changes of a policy edit', async t => {
  const { page, errors, dialog, button, escape, top } = await open(t)
  const allow = dialog.getByRole('checkbox', { name: 'Allow commands' })
  await button('Edit Policy').click()
  await allow.check()
  for (let i = 0; i < 3; i++) await escape()
  await dialog.getByText('This edit has changes.').waitFor()
  assert.ok(await allow.isChecked())

  // The reason of a refusal is in view above the buttons, and nothing scrolls.
  const before = await top()
  assert.ok(before > 0)
  await button('Review Changes').click()
  await dialog.getByText('Scuro refused this edit.').waitFor()
  assert.equal(await top(), before)
  assert.ok(await inView(dialog.getByText('Scuro refused this edit.')))
  await escape()
  assert.ok(await allow.isChecked())

  // From the review, Escape goes back to the form.
  await page.evaluate(() => { window.review = { error: '', token: 'e-1', live: false, unclear: false, now: [], next: [{ kind: 'added', text: 'host_exec' }] } })
  await button('Review Changes').click()
  await button('Back to Edit').waitFor()
  await escape()
  assert.ok(await allow.isChecked())

  // Without changes, Escape closes the window, as in other forms.
  await allow.uncheck()
  assert.equal(await dialog.getByText('This edit has changes.').count(), 0)
  await escape()
  await dialog.waitFor({ state: 'detached' })
  assert.deepEqual(errors, [])
})

test('a policy edit takes only a rule with a valid port', async t => {
  const { errors, dialog, button } = await open(t)
  await button('Edit Policy').click()
  const row = name => dialog.getByRole('group', { name, exact: true })
  await dialog.getByLabel('Hostname').fill('db')
  await dialog.getByLabel('Site or Address Range').fill('a.example')
  for (const [name, add, label, valid, bad] of [
    ['Routes', 'Add Route', 'Port', '5432', ['0', '70000', '1.5', '']],
    ['Accepts', 'Add Accepted Port', 'Port', '5432', ['0', '70000', '1.5', '']],
    ['Internet', 'Add Site', 'Ports', '80, 443', ['', ' ']],
  ]) {
    const port = row(name).getByLabel(label, { exact: true })
    for (const text of bad) {
      await port.fill(text)
      assert.ok(await button(add).isDisabled(), name + ' ' + text)
    }
    await port.fill(valid)
    await button(add).click()
    await row(name).getByText('New').waitFor()
  }
  assert.deepEqual(errors, [])
})

test('a double click opens one terminal', async t => {
  const { page, errors, button } = await open(t)
  const opened = () => page.evaluate(() => window.calls.filter(c => c.startsWith('OpenTerminal')).length)
  await button('Open Terminal').dblclick()
  assert.equal(await opened(), 1)
  // A terminal that opens slowly does not start again.
  await page.evaluate(() => { window.answers.OpenTerminal = () => new Promise(next => { window.finish = () => next({ error: '', command: '' }) }) })
  await button('Open Terminal').click()
  await button('Open Terminal').click()
  assert.equal(await opened(), 2)
  await page.evaluate(() => window.finish())
  await button('Open Terminal').click()
  assert.equal(await opened(), 3)
  assert.deepEqual(errors, [])
})
