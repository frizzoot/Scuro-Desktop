import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

const review = {
  error: '', problems: null, token: 'c-1', label: 'Web Copy', name: 'web-copy', image: 'debian', project: '', kernel: '6.18', source: 'Web Server', source_name: 'web',
  login_keys: 2, rules_differ: true, vcpus: 2, memory_mib: 2048, scratch_mib: 128, vault_mib: 6144, gpu_mode: 'none', volumes: [], egress: ['example.com:443 read-only'],
  full_internet: false, routes: [], listen: ['22 from host'], host_exec: false, shortfall: ['Not enough memory'], warnings: [],
}
const outcome = extra => ({ status: 'done', message: '', name: 'web-copy', plan: null, removal: null, comparison: null, deletion: null, ...extra })

async function open(t, able = true) {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.evaluate(({ able, review }) => {
    if (able) window.reply.machines.find(m => m.name === 'web').actions.push('clone')
    window.answers.PreviewClone = (ref, label) => ({ ...review, label })
  }, { able, review })
  await page.keyboard.press('F5')
  await page.waitForFunction(() => !document.querySelector('footer [aria-label=Refresh]').disabled)
  await page.getByRole('button', { name: 'Web Server', exact: true }).click()
  await button('Edit Label').waitFor()
  return { page, errors, dialog, button, calls: () => page.evaluate(() => window.calls.filter(c => /Clone/.test(c))) }
}

test('a copy is saved only after its review', async t => {
  const { page, errors, dialog, button, calls } = await open(t)
  await button('Clone Machine').click()
  const label = dialog.getByLabel('Label of the Copy')
  assert.equal(await label.inputValue(), 'Web Server Copy')
  await dialog.getByText('Memory, vault and disk are not copied.').waitFor()
  await label.fill(' Development ')
  await dialog.getByText('This label or hostname is in use: dev.').waitFor()
  await label.fill('Web Copy')
  await button('Review').click()
  for (const text of ['web-copy', 'example.com:443 read-only', 'The copy gets the saved rules', 'Not enough memory', 'New and empty', 'Public SSH keys of Web Server.'])
    await dialog.getByText(text).first().waitFor()
  await button('Back').click()
  assert.equal(await label.inputValue(), 'Web Copy')
  await button('Review').click()
  assert.deepEqual(await calls(), ['PreviewClone web-0 Web Copy', 'PreviewClone web-0 Web Copy'])

  // A refusal goes back to the label, with the reason.
  await page.evaluate(o => { window.answers.CloneMachine = () => o }, outcome({ status: 'rejected', message: 'Nothing was created. The VM changed after the preview.' }))
  await button('Save Stopped Copy').click()
  await dialog.getByText('The VM changed after the preview.').waitFor()
  await label.waitFor()

  await button('Review').click()
  await page.evaluate(o => {
    window.answers.CloneMachine = async () => { await new Promise(next => setTimeout(next, 200)); return o }
  }, outcome({ message: 'Web Copy was saved. It is stopped.' }))
  await button('Save Stopped Copy').dblclick()
  await dialog.getByText('Web Copy was saved. It is stopped.').waitFor()
  assert.ok(await button('Clone Machine').evaluate(el => el === document.activeElement))
  assert.equal((await calls()).filter(c => c === 'CloneMachine c-1').length, 2)
  assert.deepEqual(errors, [])
})

test('a preview that fails keeps the label', async t => {
  const { page, errors, dialog, button } = await open(t)
  await button('Clone Machine').click()
  await page.evaluate(() => { window.answers.PreviewClone = () => ({ error: 'The image debian is not installed.' }) })
  await button('Review').click()
  await dialog.getByRole('alert').getByText('The image debian is not installed.').waitFor()
  assert.equal(await dialog.getByLabel('Label of the Copy').inputValue(), 'Web Server Copy')
  await button('Cancel').click()
  await button('Edit Label').waitFor()
  assert.deepEqual(errors, [])
})

test('an older Scuro has no clone in Desktop', async t => {
  const { errors, button } = await open(t, false)
  assert.equal(await button('Clone Machine').count(), 0)
  assert.deepEqual(errors, [])
})

test('a saved copy can be opened only if it is the one that was reviewed', async t => {
  const { page, errors, dialog, button, calls } = await open(t)
  const clone = async found => {
    await page.evaluate(({ found, o }) => {
      window.reply.machines = window.reply.machines.filter(m => m.name !== 'web-copy')
      window.answers.CloneMachine = () => { window.reply.machines.push(...found); return o }
    }, { found, o: outcome({ message: 'Web Copy was saved. It is stopped.' }) })
    await button('Clone Machine').click()
    assert.ok((await dialog.boundingBox()).width <= 500)
    await dialog.getByLabel('Label of the Copy').fill('Web Copy')
    await button('Review').click()
    await dialog.getByRole('heading', { name: 'Review the Copy' }).waitFor()
    assert.ok((await dialog.boundingBox()).width > 700)
    await button('Save Stopped Copy').click()
    await dialog.getByText('Web Copy was saved. It is stopped.').waitFor()
  }
  const copy = { ref: 'copy-0', actions: ['start', 'edit', 'label'], name: 'web-copy', label: 'Web Copy', image: 'debian', state: 'stopped', spec: null }
  for (const found of [[], [{ ...copy, state: 'running' }], [{ ...copy, image: 'other' }], [{ ...copy, label: 'Other' }], [copy, copy], [{ ...copy, ref: '' }]]) {
    await clone(found)
    assert.equal(await button('Open web-copy').count(), 0, JSON.stringify(found))
  }
  await clone([copy])
  await button('Open web-copy').click()
  await dialog.getByRole('heading', { name: 'Web Copy' }).waitFor()
  await button('Back to Web Server').click()
  await dialog.getByRole('heading', { name: 'Web Server' }).waitFor()
  assert.equal((await calls()).filter(c => c.startsWith('CloneMachine')).length, 7)
  assert.equal(await page.evaluate(() => window.calls.some(c => c.startsWith('StartMachine'))), false)
  assert.deepEqual(errors, [])
})
