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

// The images that New Machine offers, and the policies that belong to two of them.
const shelf = () => {
  window.reply.inventory.policies = [
    { ref: 'f1', name: 'debian', file: 'debian.json', valid: true }, { ref: 'f2', name: 'workbench', file: 'workbench.json', valid: true },
    { ref: 'f3', name: 'web', file: 'web.json', valid: true }, { ref: 'f4', name: 'base', file: 'base.json', valid: true },
  ]
  const images = [
    { ...window.recipe.images[0], ssh: 'yes' }, { name: 'workbench', ssh: 'no' }, { name: 'web', ssh: 'unknown' },
    { name: 'own', ssh: 'unknown' }, { name: 'base', ssh: 'no', ends: true },
  ]
  Object.assign(window.recipe, { images, can_shell: true })
  const other = (ref, image, more) => ({ ...window.recipe, ref, image, name: image, needs: [], vault_mib: 0, scratch_mib: 4096, host_ssh: false, egress: [], ...more })
  const files = {
    '': window.recipe, f2: other('recipe-2', 'workbench', { host_exec: true, vcpus: 4 }), f3: other('recipe-3', 'web', { host_ssh: true, vcpus: 1 }),
    f4: other('recipe-4', 'base', { vcpus: 1, memory_mib: 512 }),
  }
  window.answers.ReadRecipe = ref => files[ref]
}

test('New Machine takes the policy that belongs to the image', async t => {
  const { page, errors, dialog, button, select, label, sent, count } = await open(t, shelf)
  await label.fill('Box')
  const from = () => select('Start From').locator('option:checked').innerText()
  const ssh = dialog.getByRole('checkbox', { name: 'Allow SSH from this host' })
  assert.ok(await ssh.isChecked())

  // The form follows the image and says so.
  await select('Image').selectOption('workbench')
  await dialog.getByRole('status').getByText('Start From is now workbench, the policy of this image. It sets the resources and the access.').waitFor()
  assert.deepEqual([await from(), await select('CPUs').inputValue(), await label.inputValue()], ['workbench', '4', 'Box'])
  // There is nothing that SSH could reach.
  assert.equal(await ssh.count(), 0)
  await dialog.getByText('The image workbench has no SSH server, so port 22 stays closed. To work in the machine, open its shell from its details.').waitFor()
  const form = await sent()
  assert.deepEqual([form.ref, form.image, form.host_ssh], ['recipe-2', 'workbench', false])
  await button('Back').click()

  await select('Image').selectOption('debian')
  await dialog.getByText('Start From is now Debian, the policy of this image.', { exact: false }).waitFor()
  assert.ok(await ssh.isChecked())

  // No policy has the name of this image. The form keeps its settings and says so.
  await select('Image').selectOption('own')
  await dialog.getByText('This host has no policy for the image own. The form has the settings of Debian, which is for the image debian. Check the resources and the access.').waitFor()
  await dialog.getByText('Scuro cannot confirm that this image has an SSH server.', { exact: false }).waitFor()
  assert.ok(await ssh.isChecked())

  // A policy that arrives late does not take the image back.
  await page.evaluate(() => {
    const now = window.answers.ReadRecipe
    window.answers.ReadRecipe = ref => ref === 'f2' ? new Promise(done => { window.late = () => done(now(ref)) }) : now(ref)
  })
  await select('Image').selectOption('workbench')
  await select('Image').selectOption('own')
  await page.evaluate(() => window.late())
  await dialog.getByText('This host has no policy for the image own.', { exact: false }).waitFor()
  assert.deepEqual([await from(), await select('Image').inputValue()], ['Debian (Default)', 'own'])
  // A file dialog without a choice is no choice of a policy.
  await page.evaluate(() => { window.answers.OpenRecipe = () => ({ cancelled: true, ref: '' }) })
  await button('Use Policy File').click()
  await button('Review').and(page.locator(':enabled')).waitFor()

  // This one only checks a host.
  await select('Image').selectOption('base')
  await dialog.getByText('base only checks a host').waitFor()
  await dialog.getByText('Its machine makes one web request and powers off.', { exact: false }).waitFor()
  assert.equal(await from(), 'base')
  await select('Image').selectOption('debian')
  await dialog.getByText('Start From is now Debian', { exact: false }).waitFor()
  assert.equal(await dialog.getByText('base only checks a host').count(), 0)
  assert.equal(await count('CreateMachine'), 0)
  assert.deepEqual(errors, [])
})

test('New Machine keeps the policy that the user picked and names the conflict', async t => {
  const { errors, dialog, button, select, label, sent } = await open(t, shelf)
  await label.fill('Box')
  const ssh = dialog.getByRole('checkbox', { name: 'Allow SSH from this host' })
  await select('Start From').selectOption('f3')
  await select('CPUs').and(dialog.locator(':enabled')).waitFor()
  assert.equal(await select('Image').inputValue(), 'web')
  assert.ok(await ssh.isChecked())
  await select('Image').selectOption('workbench')
  await dialog.getByText('The policy web is for the image web. The image workbench has a policy of its own.').waitFor()
  assert.equal(await select('Start From').inputValue(), 'f3')
  // This policy gives no way in, and the port for SSH stays closed.
  await dialog.getByText(/has no SSH server, so port 22 stays closed\. The policy does not allow commands from this host either/).waitFor()
  let form = await sent()
  assert.deepEqual([form.ref, form.image, form.host_ssh], ['recipe-3', 'workbench', false])
  await button('Back').click()
  // The setting of the policy comes back for another image.
  await select('Image').selectOption('own')
  assert.ok(await ssh.isChecked())
  await select('Image').selectOption('workbench')
  await button('Use Policy workbench').click()
  await dialog.getByText('Start From is now workbench', { exact: false }).waitFor()
  assert.equal(await dialog.getByText('has a policy of its own', { exact: false }).count(), 0)
  form = await sent()
  assert.deepEqual([form.ref, form.image], ['recipe-2', 'workbench'])
  assert.deepEqual(errors, [])
})
