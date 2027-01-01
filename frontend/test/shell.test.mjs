import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

// A running machine of the image without an SSH server.
async function tools(t, change = {}, data = {}) {
  const { page, errors } = await desktop(t, 'linux', { can_build: true, ...data })
  await page.evaluate(change => {
    Object.assign(window.reply.machines[0], { ref: 'tools-1', label: 'Tools', image: 'workbench', ssh: 'no', host_ports: [], actions: ['logs', 'shell', 'copy', 'stop', 'restart', 'pause', 'edit'] }, change)
    Object.assign(window.details, { host_exec: true, copy: 'agent' })
  }, change)
  await page.keyboard.press('F5')
  const row = page.getByRole('button', { name: 'Tools', exact: true }).first()
  await row.waitFor()
  const dialog = page.getByRole('dialog')
  return {
    page, errors, row, dialog,
    button: name => dialog.getByRole('button', { name, exact: true }),
    calls: name => page.evaluate(name => window.calls.filter(c => c.startsWith(name)), name),
  }
}

test('A machine without SSH has a shell in the place of the terminal', async t => {
  const { page, errors, row, dialog, button, calls } = await tools(t)
  await row.click()
  const shell = button('Open Workbench Shell')
  await shell.waitFor()
  assert.equal(await button('Open Terminal').count(), 0)
  assert.equal(await button('Check SSH').count(), 0)
  await dialog.getByText('scuro exec -tty @dev').waitFor()

  // The machine can still start. The other terminals do not wait for it.
  await page.evaluate(() => { window.answers.OpenShell = () => new Promise(done => { window.finish = done }) })
  await shell.click()
  await button('Opening Workbench Shell…').waitFor()
  await button('Opening Workbench Shell…').click()
  await button('Open Logs').click()
  await page.evaluate(() => window.finish({ error: '', command: '', rebuild: '' }))
  await shell.waitFor()
  assert.deepEqual(await calls('Open'), ['OpenShell tools-1', 'OpenLogs tools-1'])
  assert.equal(await dialog.getByRole('alert').count(), 0)

  await page.evaluate(() => { window.answers.OpenShell = () => ({ error: 'The terminal did not open.', command: 'scuro exec -tty @dev', rebuild: '' }) })
  await shell.click()
  await dialog.getByRole('alert').getByText('The terminal did not open.').waitFor()
  assert.equal(await button('Review Rebuild').count(), 0)
  assert.deepEqual(errors, [])
})

test('An image with an older agent gets the review of a new build', async t => {
  const { page, errors, dialog, button, calls } = await tools(t)
  await page.evaluate(() => {
    window.answers.OpenShell = () => ({ error: 'The Scuro agent in the image workbench is too old to open a shell. Build the image again, then restart Tools.', command: '', rebuild: 'workbench' })
  })
  await page.evaluate(preview)
  // From the menu of the row, the details open and offer it.
  await page.getByRole('button', { name: 'Tools', exact: true }).first().click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Open Workbench Shell' }).click()
  await dialog.getByRole('alert').getByText('is too old to open a shell', { exact: false }).waitFor()
  await button('Review Rebuild').click()
  await dialog.getByRole('heading', { name: 'Review Rebuild: workbench' }).waitFor()
  assert.deepEqual(await page.evaluate(() => window.calls.filter(c => c.startsWith('OpenBuild'))), [])
  await button('Build in Terminal').and(page.locator(':enabled')).waitFor()
  // Without a new build, the details are still there, and nothing opens by itself.
  await button('Cancel').click()
  await button('Open Workbench Shell').waitFor()
  const asked = (await calls('OpenShell')).length

  // An image of the user has no recipe here. Its spec file is the way.
  await page.evaluate(() => { window.answers.BuildRecipes = () => ({ error: '', can_build: true, can_trust: true, recipes: [] }) })
  await button('Open Workbench Shell').click()
  await button('Review Rebuild').click()
  await dialog.getByRole('alert').getByText('Scuro has no recipe for the image workbench. Choose the spec file that it was built from.').waitFor()
  await button('Choose Spec File…').waitFor()
  assert.deepEqual([asked, (await calls('OpenShell')).length], [2, 3]) // the row and its details asked before
  assert.deepEqual(errors, [])
})

test('The shell says why it is not possible', async t => {
  const { page, errors, row, button } = await tools(t, { actions: ['logs', 'stop', 'restart'] })
  await page.evaluate(() => { Object.assign(window.details, { host_exec: false, copy: '' }) })
  await row.click()
  const shell = button('Open Workbench Shell')
  await shell.waitFor()
  assert.ok(await shell.isDisabled())
  await page.waitForFunction(() => document.querySelector('[data-action=shell]')?.title === 'The policy does not allow commands from this host')
  assert.deepEqual(errors, [])
})

test('A machine with SSH keeps its terminal next to the shell', async t => {
  const { page, errors, row, dialog, button, calls } = await tools(t, { image: 'debian', ssh: 'yes', host_ports: [22], actions: ['logs', 'terminal', 'shell', 'copy', 'stop'] })
  await row.click()
  await button('Open Terminal').click()
  await button('Open Shell').click()
  await dialog.getByText('scuro ssh @dev').waitFor()
  assert.deepEqual(await calls('Open'), ['OpenTerminal tools-1', 'OpenShell tools-1'])
  assert.deepEqual(errors, [])
})

test('A new machine waits for SSH only if its image can have a server', async t => {
  for (const [ssh, actions, checks] of [['no', ['shell', 'logs'], 0], ['unknown', ['terminal', 'logs'], 1]]) {
    const { page, errors } = await desktop(t)
    const dialog = page.getByRole('dialog')
    await page.evaluate(({ ssh, actions }) => {
      window.answers.PreviewMachine = form => ({ ...window.recipe, ...form, token: 'plan-1', name: 'box', project: '', shortfall: [], warnings: [], kernel: '' })
      window.answers.CheckSSH = () => ({ ready: false, ended: false, detail: 'Not ready yet' })
      window.answers.CreateMachine = () => {
        window.reply.machines.push({ ...window.reply.machines[0], ref: 'box-1', name: 'box', label: 'Box', image: 'own', ssh, actions })
        return { status: 'done', message: 'Box is running.', name: 'box', plan: null }
      }
    }, { ssh, actions })
    await page.getByRole('button', { name: 'New Machine', exact: true }).click()
    await dialog.getByRole('combobox', { name: 'Memory', exact: true }).waitFor()
    await dialog.getByRole('textbox', { name: 'Label' }).fill('Box')
    await dialog.getByRole('button', { name: 'Review', exact: true }).click()
    await dialog.getByRole('button', { name: 'Create and Start' }).click()
    await dialog.getByText('Box is running.').waitFor()
    await dialog.getByText('Hostname').waitFor()
    if (checks) await dialog.getByText('Scuro cannot confirm that the image own has an SSH server.', { exact: false }).waitFor()
    assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('CheckSSH')).length), checks)
    assert.deepEqual(errors, [])
  }
})

// The preview of a build of the Workbench image that can run.
const preview = () => {
  window.answers.PreviewBuild = req => ({ error: '', token: 't', name: req.recipe, backend: 'builder', backend_available: true, can_build: true, can_run: true, release: 'trixie', snapshot: '', architecture: 'amd64',
    packages: ['git'], kernel: { kind: 'cpu', version: '6.18', release: 3, sha256: 'a' }, compression: 'lz4', compression_requested: 'lz4', signing: { trusted_for_name: true, signer_id: 'b', enroll_hint: '' }, key_status: null,
    workload: { argv: [], uid: 1000, gid: 1000, login_home: '' }, policy_preview: { action: 'reuse', path: '' }, builder_vm: null, builder_source: '', builder_security_source: '', warnings: [], shortfall: [], kernel_problem: '' })
}

test('After a new build, the machine only needs a restart', async t => {
  const { page, errors, row, dialog, button, calls } = await tools(t)
  await page.evaluate(preview)
  await page.evaluate(() => {
    window.reply.inventory.vaults = []
    window.reply.inventory.images.push({ ref: 'image-old', keep: '', name: 'workbench', tier: 'native', release: 1, error: '', owner: 'dev', stored_bytes: 1 })
    window.answers.OpenShell = () => ({ error: 'The Scuro agent in the image workbench is too old to open a shell. Build the image again, then restart Tools.', command: '', rebuild: 'workbench', restart: false })
    window.answers.RestartMachine = () => {
      Object.assign(window.reply.machines[0], { ref: 'tools-2' })
      window.answers.OpenShell = () => ({ error: '', command: '', rebuild: '', restart: false })
      return { status: 'done', message: '', name: 'dev' }
    }
  })
  await page.keyboard.press('F5')
  await row.click()
  await button('Open Workbench Shell').click()
  await button('Review Rebuild').click()
  await button('Build in Terminal').and(page.locator(':enabled')).click()
  await dialog.getByText('An image with this name is already installed.', { exact: false }).waitFor()
  assert.equal(await button('Restart Tools').count(), 0)

  // The build ends, and the dialog leads to the question of the restart.
  await page.evaluate(() => {
    Object.assign(window.reply.inventory.images.at(-1), { ref: 'image-new', release: 2 })
    window.answers.OpenShell = () => ({ error: 'The image workbench has a new build, but Tools still runs the old one. Restart Tools, then open the shell.', command: '', rebuild: '', restart: true })
  })
  await button('Refresh Images').click()
  await dialog.getByText('Tools keeps the old build until you restart it.').waitFor()
  assert.equal(await button('New Machine with workbench').count(), 0)
  await button('Restart Tools').click()
  const question = page.getByRole('alertdialog', { name: 'Restart Tools' })
  await question.waitFor()
  await question.getByRole('button', { name: 'Cancel' }).click()

  // Without the restart, the shell offers it and no second build.
  await button('Open Workbench Shell').click()
  await dialog.getByRole('alert').getByText('Tools still runs the old one', { exact: false }).waitFor()
  assert.equal(await button('Review Rebuild').count(), 0)
  await button('Restart Tools').click()
  assert.deepEqual(await calls('Restart'), [])
  await question.getByRole('button', { name: 'Restart', exact: true }).click()
  await question.waitFor({ state: 'detached' })
  await button('Open Workbench Shell').click()
  await page.waitForFunction(() => window.calls.includes('OpenShell tools-2'))
  assert.equal(await dialog.getByRole('alert').count(), 0)
  assert.deepEqual(await calls('Restart'), ['RestartMachine tools-1'])
  assert.deepEqual(errors, [])
})

test('Guest Health follows a start without a refresh', async t => {
  const { page, errors, row, dialog, calls } = await tools(t, { health: 'starting' })
  const reads = () => page.evaluate(() => window.reads)
  await page.evaluate(() => {
    window.reads = 0
    window.answers.Overview = () => { window.reads++; return structuredClone(window.reply) }
    window.still = true
    window.answers.Waking = () => window.still
  })
  await row.click()
  await dialog.getByText('Starting', { exact: true }).waitFor()
  await page.waitForFunction(() => window.calls.includes('Waking tools-1'))
  assert.equal(await reads(), 0) // it asks about only this machine

  await page.evaluate(() => { window.still = false; window.reply.machines[0].health = 'ok' })
  await dialog.getByText('OK', { exact: true }).waitFor()
  assert.equal(await reads(), 1)
  const asked = (await calls('Waking')).length
  await page.waitForTimeout(3500)
  assert.equal((await calls('Waking')).length, asked)
  assert.deepEqual(errors, [])
})
