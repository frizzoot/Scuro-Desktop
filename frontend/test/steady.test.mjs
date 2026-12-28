import assert from 'node:assert/strict'
import { test } from 'node:test'
import { desktop, inView } from './fixture.mjs'

// What changes in a window has a place of its own, so the controls around it stay.
async function open(t, width = 1024, height = 680) {
  const app = await desktop(t)
  const { page } = app
  await page.setViewportSize({ width, height })
  const dialog = page.getByRole('dialog')
  const places = () => dialog.evaluate(el => [...el.querySelectorAll('button, input, select, summary, h3')]
    .filter(el => el.checkVisibility() && !el.closest('.notice, .dismiss'))
    .map(el => [(el.getAttribute('aria-label') || el.innerText || el.closest('label')?.innerText || el.tagName).trim(), el.getBoundingClientRect()])
    .map(([name, box]) => `${name} ${Math.round(box.left)},${Math.round(box.top)} ${Math.round(box.width)}`))
  return {
    ...app, dialog, places,
    button: name => dialog.getByRole('button', { name, exact: true }),
    answer: (name, value) => page.evaluate(([name, value]) => { window.answers[name] = () => value }, [name, value]),
    // Does one thing, waits for its result and compares every place.
    async still(act, result) {
      const before = await places()
      await act()
      await result.waitFor()
      assert.deepEqual(await places(), before)
      assert.ok(await inView(result), 'The result is out of view')
    },
  }
}

for (const [width, height] of [[1024, 680], [740, 520]]) {
  test(`answers, messages and questions of a machine move no control at ${width}`, async t => {
    const { page, errors, dialog, button, answer, still, places } = await open(t, width, height)
    await page.getByRole('button', { name: 'Development', exact: true }).first().click()
    await dialog.getByText('Policy Protections').waitFor()
    await answer('CheckPort', { ok: false, message: 'No program in the machine accepted the connection.' })
    await still(() => button('Check Port 8080').click(), dialog.getByText('No program in the machine'))
    await answer('OpenTerminal', { error: 'The terminal did not open.', command: 'scuro ssh @dev' })
    await still(() => button('Open Terminal').click(), dialog.getByText('The terminal did not open.'))
    await still(() => button('Stop').click(), dialog.getByRole('alertdialog').getByText('Stop Development?'))
    await dialog.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click()

    // The user can put the messages away.
    const before = await places()
    await button('Dismiss').click()
    assert.equal(await dialog.getByText(/No program in the machine|did not open/).count(), 0)
    assert.equal(await button('Dismiss').count(), 0)
    assert.deepEqual(await places(), before)
    assert.deepEqual(errors, [])
  })
}

test('messages and questions do not move the open network activity', async t => {
  const { page, errors, dialog, button, answer, still } = await open(t, 740, 520)
  await page.getByRole('button', { name: 'Development', exact: true }).first().click()
  await dialog.getByRole('tab', { name: 'Network Activity' }).click()
  await button('Allow Read-Only files.example.org:443').waitFor()
  await answer('OpenTerminal', { error: 'The terminal did not open.', command: 'scuro ssh @dev' })
  await still(() => button('Open Terminal').click(), dialog.getByText('The terminal did not open.'))
  await still(() => button('Stop').click(), dialog.getByRole('alertdialog').getByText('Stop Development?'))
  assert.deepEqual(errors, [])
})

test('each action of a machine keeps its place when the state changes', async t => {
  const { page, errors, dialog } = await open(t)
  const side = () => dialog.locator('.side button').evaluateAll(all => all.map(el => [el.innerText.trim(), Math.round(el.getBoundingClientRect().top)]))
  const possible = () => dialog.locator('.side button:enabled').allInnerTexts()
  await page.getByRole('button', { name: 'Web Server', exact: true }).first().click()
  await dialog.getByRole('button', { name: 'Start', exact: true }).waitFor()
  const stopped = await side()
  assert.ok(!(await possible()).includes('Open Terminal'))
  assert.match(await dialog.getByRole('button', { name: 'Open Terminal' }).getAttribute('title'), /\S/)
  await page.evaluate(() => {
    window.answers.StartMachine = () => {
      Object.assign(window.reply.machines.find(m => m.name === 'web'), { state: 'running', actions: ['logs', 'terminal', 'copy', 'stop', 'restart', 'pause', 'edit', 'save', 'label'] })
      return { status: 'done', message: 'Web Server is running.', name: 'web', plan: null }
    }
  })
  await dialog.getByRole('button', { name: 'Start', exact: true }).click()
  await dialog.getByRole('button', { name: 'Stop', exact: true }).waitFor()
  const running = await side()
  assert.deepEqual(running.map(([, top]) => top), stopped.map(([, top]) => top))
  assert.deepEqual(running.filter(([name]) => name !== 'Stop'), stopped.filter(([name]) => name !== 'Start'))
  assert.ok((await possible()).map(x => x.trim()).includes('Open Terminal'))
  assert.deepEqual(errors, [])
})

test('a refusal moves nothing in the forms, and Escape keeps a new machine', async t => {
  const { page, errors, dialog, button, answer, still } = await open(t)
  await page.getByRole('button', { name: 'New Machine' }).click()
  const label = dialog.getByLabel('Label', { exact: true })
  await label.fill('Lab')
  await answer('PreviewMachine', { error: 'Scuro refused these settings.', problems: ['resources: memory is too low'] })
  await still(() => button('Review').click(), dialog.getByText('memory is too low'))

  // Escape does not drop what the user entered.
  await still(() => page.keyboard.press('Escape'), dialog.getByText('This machine is not saved.'))
  assert.equal(await label.inputValue(), 'Lab')
  await answer('PreviewMachine', {
    error: '', token: 'plan-1', label: 'Lab', name: 'lab', image: 'debian', vcpus: 2, memory_mib: 2048, scratch_mib: 128, vault_mib: 6144,
    kernel: '', gpu_mode: 'none', egress: [], routes: [], listen: [], host_exec: false, credentials: [], unlisted: [], shortfall: [], warnings: [],
  })
  await button('Review').click()
  await button('Create and Start').waitFor()
  await page.keyboard.press('Escape')
  await button('Review').waitFor()
  assert.equal(await label.inputValue(), 'Lab')
  await button('Cancel').click()
  await dialog.waitFor({ state: 'detached' })

  // A form without changes closes.
  await page.getByRole('button', { name: 'New Machine' }).click()
  await label.waitFor()
  await page.keyboard.press('Escape')
  await dialog.waitFor({ state: 'detached' })

  await answer('EditPolicy', {
    error: '', token: 'd-1', label: 'Development', name: 'dev', read_only: '', live: true, saved_differs: false, vcpus: 2, memory_mib: 2048, host_exec: false,
    egress: [], routes: [], listen: [], unlisted: [], cpus_max: 8, memory_max: 16384,
  })
  await answer('ReviewEdit', { error: 'Scuro refused this edit.', problems: ['host_exec: not allowed on this host'] })
  await page.getByRole('button', { name: 'Development', exact: true }).first().click()
  await button('Edit Policy').press('Enter')
  const title = dialog.getByRole('heading', { name: 'Edit Policy' })
  await title.and(page.locator(':focus')).waitFor()
  assert.equal(await title.evaluate(el => getComputedStyle(el).outlineStyle), 'none', 'A title is not a control')
  await dialog.getByRole('checkbox', { name: 'Allow commands' }).check()
  await still(() => button('Review Changes').click(), dialog.getByText('not allowed on this host'))
  assert.deepEqual(errors, [])
})

test('the button to go back names where it goes', async t => {
  const { page, errors, dialog } = await open(t)
  await page.getByRole('button', { name: 'Development', exact: true }).first().click()
  await dialog.locator('.related button').first().click()
  const back = dialog.locator('.dialog-title button').first()
  assert.equal((await back.innerText()).trim(), 'Development')
  await back.click()
  await dialog.getByRole('heading', { name: 'Development' }).waitFor()
  assert.deepEqual(errors, [])
})

test('numbers line up at the right, with their headings', async t => {
  const { page, errors } = await open(t)
  await page.keyboard.press('2')
  await page.getByRole('heading', { name: 'Machines', exact: true }).waitFor()
  const ends = await page.locator('table.machines').evaluate(table => {
    const end = el => { const range = document.createRange(); range.selectNodeContents(el); return Math.round(range.getBoundingClientRect().right) }
    const at = [...table.querySelectorAll('thead th')].findIndex(th => /^Memory/.test(th.innerText.trim()))
    return [...table.querySelectorAll('tr')].map(row => end(row.children[at]))
  })
  assert.ok(ends.length > 2)
  assert.ok(ends.every(x => Math.abs(x - ends[0]) <= 1), String(ends))
  assert.deepEqual(errors, [])
})

test('a long question keeps its buttons in view in the smallest window', async t => {
  const { page, errors, dialog, button, answer } = await open(t, 740, 520)
  const names = Array.from({ length: 30 }, (_, i) => 'customer-portal-' + i)
  const question = dialog.getByRole('alertdialog')
  await answer('PreviewRemove', { error: '', token: 'r-1', label: 'Web Server', name: 'web', projects: names, issues: [], vault_mib: 6144, disk_bytes: 0, rules: names, unknown: [] })
  await page.getByRole('button', { name: 'Web Server', exact: true }).first().click()
  await button('Remove Machine').click()
  await question.waitFor()
  assert.ok(await inView(question.getByRole('button', { name: 'Cancel' })))
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' }) // A key does nothing before that.

  await answer('PreviewDelete', { error: '', token: 'd-1', kind: 'image', name: 'debian', bytes: 1, imported: false, vaults: names, disks: [], unknown: [], machine: '', use: '' })
  await page.evaluate(() => { window.reply.inventory.images[0].keep = '' })
  await page.keyboard.press('F5')
  await page.keyboard.press('4')
  await page.getByRole('row', { name: /debian/ }).locator('.name').click()
  await button('Delete Image').click()
  await question.waitFor()
  assert.ok(await inView(question.getByRole('button', { name: 'Cancel' })))
  assert.deepEqual(errors, [])
})
