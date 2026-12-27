import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

async function open(t, prepare = () => {}) {
  const { page, errors } = await desktop(t)
  await page.evaluate(() => {
    window.answers.PreviewMachine = form => {
      window.sent = form
      return { ...window.recipe, ...form, token: 'plan-1', name: form.hostname || 'box', project: '', shortfall: [], warnings: [], kernel: '' }
    }
    window.answers.CreateMachine = () => ({ status: 'done', message: 'Box is running.', name: '', plan: null })
  })
  await page.evaluate(prepare)
  await page.keyboard.press('F5')
  await page.waitForFunction(() => !document.querySelector('.tools [aria-busy=true]'))
  const dialog = page.getByRole('dialog')
  const button = name => dialog.getByRole('button', { name, exact: true })
  const select = name => dialog.getByRole('combobox', { name, exact: true })
  await page.getByRole('button', { name: 'New Machine', exact: true }).click()
  await select('Memory').waitFor()
  return {
    page, errors, dialog, button, select,
    label: dialog.getByRole('textbox', { name: 'Label' }),
    options: name => select(name).locator('option').allInnerTexts(),
    count: name => page.evaluate(name => window.calls.filter(c => c.startsWith(name)).length, name),
    async sent() {
      await button('Review').click()
      await button('Create and Start').waitFor()
      return page.evaluate(() => window.sent)
    },
  }
}

test('New Machine sends each setting of the form for one review', async t => {
  const { page, errors, dialog, button, select, label, options, sent, count } = await open(t, () => {
    window.reply.projects = { list: [
      { ref: 'p1', name: 'work', status: 'Pass', reason: '', problem: '', members: [], routes: 0, checks: [] },
      { ref: 'p2', name: 'broken', status: 'Invalid', reason: '', problem: 'x', members: [], routes: 0, checks: [] },
    ], issues: [] }
    window.recipe.gpus = [{ addr: '0000:01:00.0', id: '10de:2484', driver: 'vfio-pci', state: 'free' }]
  })
  assert.ok(await button('Review').isDisabled())
  await label.fill('Box')
  await dialog.getByRole('textbox', { name: 'Hostname' }).fill('lab')
  // Scuro cannot add a machine to a project that it cannot read.
  assert.deepEqual(await options('Project'), ['None', 'work'])
  await select('Project').selectOption('work')
  assert.deepEqual(await options('GPU'), ['None', '0000:01:00.0 (Free)'])
  await select('GPU').selectOption('0000:01:00.0')
  await select('CPUs').selectOption('other')
  await dialog.getByRole('spinbutton', { name: 'Number of CPUs' }).fill('6')
  await select('Memory').selectOption('other')
  await dialog.getByRole('spinbutton', { name: 'Memory (GiB)' }).fill('1.5')
  await select('Vault').selectOption('16 GiB')
  // The image cannot run without a vault and a scratch disk.
  for (const name of ['Vault', 'Scratch Disk']) assert.ok(!(await options(name)).includes('None'))
  await select('Scratch Disk').selectOption('1 GiB')
  await dialog.getByRole('checkbox', { name: 'Allow SSH from this host' }).uncheck()
  await dialog.getByText(/you cannot open a terminal/).waitFor()

  // The policy has the sites of the image. Another choice adds them.
  const sources = dialog.getByRole('checkbox', { name: 'Allow the sites that the image installs from' })
  assert.equal(await sources.count(), 0)
  await select('Access').selectOption('web')
  assert.equal(await sources.count(), 0)
  // Full access needs a Scuro that has the feature.
  assert.ok(await select('Access').locator('option[value=full]').isDisabled())
  await select('Access').selectOption('sites')
  assert.ok(await sources.isChecked())
  await dialog.getByRole('textbox', { name: 'Site or Address Range' }).fill('10.0.0.0/8')
  await button('Add Site').click()
  // One that is typed but not added is part of the form.
  await dialog.getByRole('textbox', { name: 'Site or Address Range' }).fill('pypi.org')
  assert.deepEqual(await sent(), {
    ref: 'recipe-1', label: 'Box', hostname: 'lab', project: 'p1', image: 'debian', vcpus: 6, memory_mib: 1536, vault_mib: 16384, scratch_mib: 1024,
    internet: 'sites', sites: [{ host: '10.0.0.0/8', ports: '443', read_only: false }, { host: 'pypi.org', ports: '443', read_only: true }],
    sources: true, host_ssh: false, gpu: '0000:01:00.0',
  })
  // The review can go back to the same form.
  await button('Back').click()
  assert.equal(await select('CPUs').inputValue(), '6')
  await button('Remove 10.0.0.0/8 port 443').click()
  await sources.uncheck()
  const again = await sent()
  assert.deepEqual([again.sites.length, again.sources, again.memory_mib], [1, false, 1536])
  assert.equal(await count('CreateMachine'), 0)
  // Scuro names the settings that it cannot use.
  await button('Back').click()
  await page.evaluate(() => { window.answers.PreviewMachine = () => ({ error: 'Scuro cannot use these settings.', problems: ['resources.vcpus: 99 is outside 1-64'] }) })
  await button('Review').click()
  await dialog.getByRole('alert').getByText('resources.vcpus: 99 is outside 1-64').waitFor()
  assert.deepEqual(errors, [])
})

test('New Machine says what full access to any website allows', async t => {
  const { page, errors, dialog, button, select, label, sent } = await open(t, () => { Object.assign(window.recipe, { can_full_internet: true, routes: ['db port 5432', 'This host port 1234'] }) })
  await label.fill('Box')
  await dialog.getByText('deb.debian.org port 443 (read-only)').first().waitFor()
  assert.equal(await dialog.getByText(/send data to any/).count(), 0) // never the default
  await select('Access').selectOption({ label: 'Any Website, Full Access' })
  await dialog.getByText(/can send data to any public site on ports 22, 80 and 443\. This setting does not open the local network\./).waitFor()
  // It replaces the rules for the Internet, and the other rules stay.
  await dialog.getByText('This replaces the Internet rules of the policy: deb.debian.org port 443 (read-only); snapshot.debian.org port 443 (read-only).').waitFor()
  await dialog.getByText('db port 5432').waitFor()
  await dialog.getByText('This host port 1234').waitFor()
  assert.equal(await dialog.getByRole('checkbox', { name: 'Allow the sites that the image installs from' }).count(), 0)
  await page.evaluate(() => {
    window.answers.PreviewMachine = form => { window.sent = form; return { ...window.recipe, error: '', token: 'n-1', label: 'Box', name: 'box', egress: ['Any public site port 22, 80, 443'], full_internet: true } }
  })
  await button('Review').click()
  await dialog.getByText('Full Internet. This machine can send data to any site.', { exact: true }).waitFor()
  await dialog.getByText('This host port 1234').waitFor()
  assert.equal(await page.evaluate(() => window.sent.internet), 'full')
  assert.deepEqual(errors, [])
})

test('New Machine starts from another policy, image or file', async t => {
  const { page, errors, dialog, button, select, label, options, sent, count } = await open(t, () => {
    window.reply.inventory.policies = [
      { ref: 'f1', name: 'debian', file: 'debian.json', valid: true }, { ref: 'f2', name: 'web', file: 'web.json', valid: true },
      { ref: 'f3', name: 'web', file: 'web-2.json', valid: true }, { ref: 'f4', name: 'broken', file: 'broken.json', valid: false },
    ]
    const web = { ...window.recipe, ref: 'recipe-2', file: '/etc/scuro/policies/web.json', image: 'web', vcpus: 3, vault_mib: 0, scratch_mib: 0, gpu_mode: 'Card auto', egress: [] }
    window.answers.ReadRecipe = ref => ref === 'f2' ? web : ref ? { error: 'The file is gone', ref: '' } : window.recipe
  })
  await label.fill('Box')
  assert.deepEqual(await options('Start From'), ['Debian (Default)', 'web (web.json)', 'web (web-2.json)'])
  await select('CPUs').selectOption('8')
  await select('Start From').selectOption('f2')
  // The values are those of the new policy. The label stays.
  await dialog.getByText('No access').waitFor()
  assert.deepEqual([await select('CPUs').inputValue(), await select('Image').inputValue(), await label.inputValue()], ['3', 'web', 'Box'])
  assert.deepEqual(await options('GPU'), ['Card auto (From the Policy)', 'None'])
  assert.equal(await select('Vault').locator('option:checked').innerText(), 'None')
  await select('Start From').selectOption('f3')
  await dialog.getByRole('alert').getByText('The file is gone').waitFor()
  assert.equal(await select('Start From').inputValue(), 'f2')
  // An image can need storage that the policy does not have.
  await select('Image').selectOption('debian')
  assert.equal(await select('Vault').inputValue(), '4096')
  await select('Access').selectOption('none')
  assert.deepEqual(Object.entries(await sent()).filter(([k]) => ['ref', 'image', 'vcpus', 'vault_mib', 'internet', 'sources'].includes(k)).flat(),
    ['ref', 'recipe-2', 'image', 'debian', 'vcpus', 3, 'vault_mib', 4096, 'internet', 'none', 'sources', true])
  await dialog.getByText('/etc/scuro/policies/web.json').waitFor()
  await button('Back').click()

  const pick = file => page.evaluate(file => { window.answers.OpenRecipe = () => ({ ...window.recipe, ...file }) }, file)
  await pick({ cancelled: true, ref: '' })
  await button('Use Policy File').click()
  await button('Review').and(page.locator(':enabled')).waitFor()
  assert.equal(await select('Start From').inputValue(), 'f2')
  await pick({ ref: '', valid: false, problems: ['gpu.mode: <b>bad</b>'] })
  await button('Use Policy File').click()
  await dialog.getByText('gpu.mode: <b>bad</b>').waitFor()
  // A file without an image needs one of the installed images.
  await pick({ ref: 'recipe-3', file: 'C:\\Downloads\\<b>tools</b>.json', image: '' })
  await button('Use Policy File').click()
  await dialog.getByText(/It installs no tools/).waitFor()
  assert.equal(await select('Start From').locator('option:checked').innerText(), '<b>tools</b>.json')
  assert.ok(await button('Review').isDisabled())
  await select('Image').selectOption('web')
  await page.evaluate(() => { window.recipe.credentials = ['Sent only to pypi.org'] })
  assert.equal((await sent()).ref, 'recipe-3')
  await dialog.getByText(/cannot start until each one is set/).waitFor()
  await button('Create and Start').click()
  await page.getByText('Box is running.').waitFor()
  assert.equal(await count('CreateMachine plan-1'), 1)
  assert.deepEqual(errors, [])
})

test('New Machine recovers when Scuro cannot read the default policy', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  await page.evaluate(() => { window.answers.ReadRecipe = () => { throw new Error('lost') } })
  await page.getByRole('button', { name: 'New Machine', exact: true }).click()
  await dialog.getByRole('alert').getByText(/could not read the policy/).waitFor()
  await dialog.getByRole('textbox', { name: 'Label' }).fill('Box')
  assert.ok(await dialog.getByRole('button', { name: 'Review' }).isDisabled())
  await page.evaluate(() => { window.answers.ReadRecipe = () => window.recipe })
  await dialog.getByRole('button', { name: 'Read the Policy Again' }).click()
  await dialog.getByRole('button', { name: 'Review' }).and(page.locator(':enabled')).waitFor()
  assert.equal(await dialog.getByRole('alert').count(), 0)
  assert.deepEqual(errors, [])
})
