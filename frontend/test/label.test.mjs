import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

const outcome = extra => ({ status: 'done', message: '', name: 'dev', plan: null, removal: null, comparison: null, deletion: null, ...extra })

async function open(t) {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  const button = name => dialog.getByRole('button', { name, exact: true })
  const calls = () => page.evaluate(() => window.calls.filter(c => c.startsWith('SetLabel')))
  // The host answers with an outcome and then lists the label.
  const answer = (result, label) => page.evaluate(({ result, label }) => {
    window.answers.SetLabel = async () => {
      await new Promise(next => setTimeout(next, 200)) // as long as a double click
      if (label) window.reply.machines[0].label = label
      return result
    }
  }, { result, label })
  await page.getByRole('button', { name: 'Development', exact: true }).click()
  await button('Edit Label').click()
  return { page, errors, dialog, button, calls, answer, input: dialog.getByLabel('Label', { exact: true }) }
}

test('change the label of a machine and keep its hostname', async t => {
  const { page, errors, dialog, button, calls, answer, input } = await open(t)
  await dialog.getByText('Stays the same').waitFor()
  assert.equal(await input.inputValue(), 'Development')
  assert.ok(await input.evaluate(el => el === document.activeElement && el.selectionStart === 0 && el.selectionEnd === el.value.length))
  for (const text of ['Development', ' Development ', '  ']) {
    await input.fill(text)
    assert.ok(await button('Save Label').isDisabled())
    await input.press('Enter')
  }
  await button('Cancel').click()
  assert.ok(await button('Edit Label').evaluate(el => el === document.activeElement))
  assert.deepEqual(await calls(), [])

  await button('Edit Label').click()
  await answer(outcome({ message: 'The label is now Customer Portal. The hostname is still dev.' }), 'Customer Portal')
  await input.fill(' Customer Portal ')
  await button('Save Label').dblclick()
  await dialog.getByText('The hostname is still dev.').waitFor()
  await dialog.getByRole('heading', { name: 'Customer Portal' }).waitFor()
  await dialog.getByText('Policy Protections').waitFor()
  assert.ok(await button('Edit Label').evaluate(el => el === document.activeElement))
  assert.deepEqual(await calls(), ['SetLabel dev-1 Customer Portal'])
  assert.equal(await dialog.getByText('restarted or was replaced').count(), 0)

  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Customer Portal', exact: true }).waitFor()
  await page.getByRole('button', { name: 'Activity', exact: true }).click()
  await dialog.getByText('Edit Label').waitFor()
  await dialog.getByText('Confirmed', { exact: true }).waitFor()
  assert.deepEqual(errors, [])
})

test('a label that another machine uses gives a warning and is allowed', async t => {
  const { page, errors, dialog, button, calls, answer, input } = await open(t)
  const warning = dialog.getByText(/You can still use the label/)
  await input.fill('dev') // its own hostname
  assert.equal(await warning.count(), 0)
  for (const [text, name] of [['Web Server', 'web'], ['research', 'research']]) {
    await input.fill(text)
    await dialog.getByText('Another machine has this label or hostname: ' + name).waitFor()
  }
  await dialog.getByText('@dev', { exact: true }).waitFor()
  await page.setViewportSize({ width: 740, height: 520 })
  assert.ok(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth))
  await answer(outcome({ message: 'The label is now research.' }), 'research')
  await input.press('Enter')
  await dialog.getByText('The label is now research.').waitFor()
  assert.deepEqual(await calls(), ['SetLabel dev-1 research'])
  assert.deepEqual(errors, [])
})

test('a refused label stays in the form, and an unconfirmed one is never sent again', async t => {
  const { errors, dialog, button, calls, answer, input } = await open(t)
  await answer(outcome({ status: 'rejected', message: 'Use a label without quotation marks or backslashes.' }))
  await input.fill('The "Lab"')
  await button('Save Label').click()
  await dialog.getByRole('alert').getByText(/without quotation marks/).waitFor()
  assert.equal(await input.inputValue(), 'The "Lab"')
  assert.ok(await input.evaluate(el => el === document.activeElement))

  await answer(outcome({ status: 'unknown', message: 'The result is not confirmed. The label of dev is Lab now.' }), 'Lab')
  await input.fill('Lab')
  await input.press('Enter')
  await dialog.getByText(/The result is not confirmed/).waitFor()
  await dialog.getByRole('heading', { name: 'Lab', exact: true }).waitFor()
  assert.equal(await input.count(), 0)
  assert.equal((await calls()).length, 2)
  assert.deepEqual(errors, [])
})
