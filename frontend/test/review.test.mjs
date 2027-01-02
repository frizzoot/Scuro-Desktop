import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, ubuntu } from './fixture.mjs'

// What the window does with a second click, a late answer or an old reference.
async function open(t, ...args) {
  const { page, errors } = await desktop(t, ...args)
  return {
    page, errors, dialog: page.locator('dialog'),
    button: name => page.getByRole('button', { name, exact: true }),
    focused: locator => locator.evaluate(el => el === document.activeElement),
    calls: start => page.evaluate(start => window.calls.filter(c => c.startsWith(start)), start),
    frame: () => page.evaluate(() => new Promise(done => requestAnimationFrame(() => setTimeout(done, 30)))),
  }
}

test('a second click on Stop or Restart does not answer the question', async t => {
  const { page, errors, dialog, button, focused, calls } = await open(t)
  await page.evaluate(() => {
    for (const name of ['StopMachine', 'RestartMachine']) window.answers[name] = () => ({ status: 'done', message: 'Done.', name: 'dev' })
  })
  await button('Development').click()
  const question = dialog.getByRole('alertdialog')
  for (const name of ['Stop', 'Restart']) {
    const side = await button(name).elementHandle() // not the button in the question
    await side.click()
    await question.waitFor()
    assert.ok(await focused(question), 'The question has the focus')
    await side.dblclick()
    assert.deepEqual([...await calls('StopMachine'), ...await calls('RestartMachine')], [])
    await question.getByRole('button', { name: 'Cancel' }).click()
    await question.waitFor({ state: 'detached' })
    await page.waitForFunction(name => document.activeElement?.textContent.trim() === name, name)
  }
  await button('Stop').click()
  await question.getByRole('button', { name: 'Stop' }).click()
  await page.waitForFunction(() => window.calls.includes('StopMachine dev-1'))
  assert.deepEqual(errors, [])
})

test('only a change made here explains another boot', async t => {
  const { page, errors, dialog, button } = await open(t)
  const outside = dialog.getByText('was replaced outside Desktop')
  await page.evaluate(() => {
    window.answers.RestartMachine = () => { window.reply.machines[0].ref = 'dev-2'; return { status: 'done', message: 'Development restarted.', name: 'dev' } }
  })
  await button('Development').click()
  await button('Restart').click()
  await dialog.getByRole('alertdialog').getByRole('button', { name: 'Restart' }).click()
  await dialog.getByText('Development restarted.').waitFor()
  await page.waitForFunction(() => window.calls.includes('MachineDetails dev-2'))
  assert.equal(await outside.count(), 0)

  // The result of that change is still on screen when another boot replaces it.
  await page.evaluate(() => {
    let first = true
    window.answers.MachineDetails = () => {
      if (!first) return window.details
      first = false
      window.reply.machines[0].ref = 'dev-3'
      return { error: { kind: 'gone', message: 'Restarted' } }
    }
  })
  await page.keyboard.press('Escape')
  await button('Development').click()
  await outside.waitFor()
  assert.deepEqual(errors, [])
})

test('a refused or unconfirmed change explains no later boot', async t => {
  const { page, errors, dialog, button } = await open(t)
  const outside = dialog.getByText('was replaced outside Desktop')
  // The machine gets another boot while its details open.
  const boot = async ref => {
    await page.evaluate(ref => {
      window.answers.MachineDetails = () => {
        window.answers.MachineDetails = () => window.details
        window.reply.machines[0].ref = ref
        return { error: { kind: 'gone', message: 'Restarted' } }
      }
    }, ref)
    await page.keyboard.press('Escape')
    await button('Development').click()
    await page.waitForFunction(ref => window.calls.includes('MachineDetails ' + ref), ref)
  }
  const pause = async (status, message) => {
    await page.evaluate(([status, message]) => { window.answers.PauseMachine = () => ({ status, message, name: 'dev' }) }, [status, message])
    await button('Pause').click()
    await dialog.getByText(message).waitFor()
    await page.waitForFunction(() => !document.querySelector('.busy'))
  }
  await button('Development').click()
  // The result can still arrive, but only once.
  await pause('unknown', 'The result is not confirmed.')
  await boot('dev-2')
  assert.equal(await outside.count(), 0)
  await boot('dev-3')
  await outside.waitFor()

  await page.keyboard.press('Escape')
  await button('Development').click()
  assert.equal(await outside.count(), 0)
  // The read after the refusal finds the other boot.
  await page.evaluate(() => {
    window.answers.PauseMachine = () => { window.reply.machines[0].ref = 'dev-4'; return { status: 'rejected', message: 'Nothing changed.', name: 'dev' } }
  })
  await button('Pause').click()
  await outside.waitFor()
  assert.deepEqual(errors, [])
})

test('a refused edit stays in the form', async t => {
  const { page, errors, dialog, button } = await open(t)
  await page.evaluate(() => {
    window.answers.EditPolicy = () => ({
      error: '', token: 'd-1', label: 'Web Server', name: 'web', read_only: '', live: false, saved_differs: false, vcpus: 4, memory_mib: 8192, host_exec: false,
      egress: [], routes: [], listen: [], unlisted: [],
    })
    window.answers.ReviewEdit = () => ({ error: '', token: 'e-1', live: false, unclear: false, now: [], next: [{ kind: 'changed', text: 'resources.vcpus 6, was 4' }] })
    window.answers.ApplyPolicy = () => ({ status: 'rejected', message: 'Nothing was applied. Another action runs.', name: 'web', comparison: null })
  })
  await button('Web Server').click()
  await button('Edit Policy').click()
  await dialog.getByLabel('CPUs').fill('6')
  // Spaces are no hostname.
  await dialog.getByRole('group', { name: 'Routes' }).getByLabel('Port').fill('80')
  await dialog.getByRole('group', { name: 'Routes' }).getByLabel('Hostname').fill('  ')
  await button('Review Changes').click()
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('ReviewEdit')).length), 0)
  await dialog.getByRole('group', { name: 'Routes' }).getByLabel('Port').fill('')
  await dialog.getByRole('group', { name: 'Routes' }).getByLabel('Hostname').fill('')
  await button('Review Changes').click()
  await button('Save for Next Start').click()
  await dialog.getByText('Another action runs.').waitFor()
  assert.equal(await dialog.getByLabel('CPUs').inputValue(), '6')
  await page.evaluate(() => { window.answers.ApplyPolicy = () => ({ status: 'done', message: 'The policy of Web Server is saved.', name: 'web', comparison: null }) })
  await button('Review Changes').click()
  await button('Save for Next Start').click()
  await dialog.getByText('Policy Protections').waitFor()
  assert.deepEqual(errors, [])
})

test('a policy review follows its machine to the next boot', async t => {
  const { page, errors, dialog, button, calls } = await open(t)
  await page.evaluate(() => {
    const review = token => ({ error: '', problems: [], token, live: true, now: [{ kind: 'added', text: 'route to ' + token }], next: [], unclear: false, only_removes: false })
    window.answers.ReviewPolicy = () => ({ error: '', ref: 'file-2', file: 'web.json', valid: true, name: 'web', vcpus: 1, memory_mib: 1024 })
    window.answers.ComparePolicy = () => review('t-1')
    window.answers.ApplyPolicy = () => {
      window.reply.machines[0].ref = 'dev-2'
      return { status: 'changed', message: 'Review the changes again.', name: 'dev', comparison: review('t-2') }
    }
  })
  await page.keyboard.press('5')
  await button('Policies').click()
  await button('web').click()
  await dialog.getByRole('combobox').selectOption('dev')
  await button('Compare').click()
  await button('Apply Now').click()
  await dialog.getByText('route to t-2').waitFor()
  assert.equal(await dialog.getByRole('combobox').inputValue(), 'dev')
  await button('Apply Now').click()
  await button('Compare Again').click()
  await page.waitForFunction(() => window.calls.includes('ComparePolicy file-2 dev-2'))
  assert.deepEqual(await calls('ApplyPolicy'), ['ApplyPolicy t-1', 'ApplyPolicy t-2'])
  assert.deepEqual(errors, [])
})

test('no read replaces a change of host that runs', async t => {
  const { page, errors, button, frame } = await open(t, 'windows', ubuntu)
  await page.evaluate(() => {
    window.reads = 0
    window.answers.Overview = () => { window.reads++; return structuredClone(window.reply) }
    window.answers.SelectTarget = () => new Promise(done => { window.selected = done })
  })
  await page.keyboard.press('7')
  await page.getByLabel('Refresh on Return').selectOption('On')
  await page.keyboard.press('1')
  await page.locator('.host-button').click()
  // A read is due when the dialog closes, which is when the change starts.
  await page.evaluate(() => {
    const now = Date.now
    Date.now = () => now() + 60000
    window.dispatchEvent(new Event('focus'))
  })
  await button('Test Distribution').click()
  await page.getByText('Reading machines and host checks…').waitFor()
  await page.keyboard.press('F5')
  await page.keyboard.press('Control+r')
  await frame()
  assert.equal(await page.evaluate(() => window.reads), 0)
  await page.evaluate(() => {
    window.reply.target = { kind: 'wsl', distribution: 'Test Distribution', user: 'other', uid: 1001, name: '', address: '', port: 0, fingerprint: '' }
    window.selected({ target: window.reply.target, error: null, notice: 'This choice is not saved.' })
  })
  await button('Development').waitFor()
  await page.getByRole('region', { name: 'Notifications' }).getByText('This choice is not saved.').waitFor()
  assert.equal(await page.evaluate(() => window.reads), 1)
  assert.deepEqual(errors, [])
})

test('the webview never loads the page again', async t => {
  const { page, errors, button } = await open(t)
  await button('Development').click()
  const stopped = await page.evaluate(() => [{ key: 'F5' }, { key: 'r', ctrlKey: true }, { key: 'R', ctrlKey: true, shiftKey: true }, { key: 'n', ctrlKey: true }, { key: 'c', ctrlKey: true }]
    .map(key => !document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { ...key, bubbles: true, cancelable: true }))))
  assert.deepEqual(stopped, [true, true, true, true, false])
  assert.deepEqual(errors, [])
})

test('what Scuro did not say is unknown', async t => {
  const { page, errors, dialog, button } = await open(t)
  await page.evaluate(() => {
    const { inventory } = window.reply
    inventory.forwards[0].needs_key = null
    inventory.peers = [{ ref: 'peer-1', name: 'lab', address: 'a@b', key: '01', paired: 0 }]
    inventory.summary.find(s => s.resource === 'Routes').complete = false
    inventory.images.push({ ref: 'image-2', keep: '', name: 'old', tier: 'native', release: 1, error: 'No valid signature', owner: 'dev', stored_bytes: 0 })
    window.answers.PreviewDelete = () => ({ error: '', token: 'd-1', kind: 'image', name: 'old', bytes: 0, vaults: [], disks: [], imported: false, unknown: ['lab', 'box'] })
  })
  await page.keyboard.press('F5')
  await page.getByTitle('Forwards: 1').click()
  await page.getByRole('button', { name: 'dev', exact: true }).click()
  await dialog.getByText('Scuro did not say if the forward has a key.').waitFor()
  assert.equal(await dialog.getByText('Every program').count(), 0)
  await page.keyboard.press('Escape')

  await page.getByTitle('Peers: 1').click()
  assert.match(await page.locator('article tbody tr').innerText(), /lab\s+a@b\s+—/)

  await page.keyboard.press('4')
  await button('old').click()
  await button('Delete Image').click()
  await dialog.getByText('Scuro could not read lab, box, which can need this image too.').waitFor()
  await page.keyboard.press('Escape')
  await button('Delete Unusable Images').click()
  await dialog.getByText('Scuro could not read lab, box, which can need this image.').waitFor()
  assert.deepEqual(errors, [])
})

test('an amount can be zero, and CPUs are whole', async t => {
  const { page, errors, dialog, button, calls } = await open(t)
  await page.evaluate(() => { window.answers.PreviewMachine = setup => { window.setup = setup; return { error: 'Scuro cannot use these settings.', problems: [] } } })
  await button('New Machine').click()
  await page.getByLabel('Label', { exact: true }).fill('Lab')
  await dialog.getByRole('combobox', { name: 'CPUs' }).selectOption('other')
  const cpus = dialog.getByRole('spinbutton', { name: 'Number of CPUs' })
  for (const wrong of ['1.5', '0', '']) {
    await cpus.fill(wrong)
    await button('Review').click()
    assert.equal((await calls('PreviewMachine')).length, 0, wrong)
  }
  await cpus.fill('3')
  await dialog.getByRole('combobox', { name: 'Vault' }).selectOption('other')
  await dialog.getByRole('spinbutton', { name: /^Vault/ }).fill('0')
  await button('Review').click()
  await page.waitForFunction(() => window.setup)
  assert.deepEqual(await page.evaluate(() => [window.setup.vcpus, window.setup.vault_mib]), [3, 0])
  assert.deepEqual(errors, [])
})
