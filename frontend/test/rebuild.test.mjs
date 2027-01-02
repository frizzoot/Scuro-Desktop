import { test } from 'node:test'
import assert from 'node:assert/strict'
import { archiveDate, rebuildResult, renewable } from '../src/desktop.ts'
import { desktop, inView } from './fixture.mjs'

const rebuild = (more = {}) => ({
  state: 'rebuildable', recipe: 'workbench of Scuro', problems: null, review: 'sha256:a', snapshot: '20261201T000000Z', newer_snapshot: '20261227T000000Z', new_packages: false, signer: 'b'.repeat(64),
  changes: {
    kernel: { installed: '6.18.60-scuro-cpu', new: '6.18.71-scuro-cpu', changes: true }, agent_changes: true, debian: 'trixie', packages: ['git', 'python3'], packages_known: true, added: null, removed: null,
    builder: { vcpus: 2, memory_mib: 2048, vault_mib: 6144, reads: ['deb.debian.org', 'snapshot.debian.org'] },
  },
  used_by: ['dev'], ...more,
})
const item = (more = {}, of = {}) => ({
  component: 'images', name: 'workbench', state: 'outdated', installed: 'Release 2', available: '', reason: 'Contains an outdated guest agent', action: 'manual', waits_for: null, needs_restart: false,
  command: 'scuro upgrade -image workbench', note: 'The isolated builder can build it again from its saved recipe', ready: false, rebuild: rebuild(of), ...more,
})
// What Scuro answers about this one image.
const review = (more = {}, of = {}) => ({
  error: '', token: 't', image: item({ action: 'rebuild', available: 'New Build', command: '', note: '', ready: true }, of), key_status: null, shortfall: [], warning: '', can_run: true, command: '', ...more,
})
const installed = { ref: 'image-old', keep: '', name: 'workbench', tier: 'native', release: 2, error: '', owner: 'dev', stored_bytes: 1048576 }

// A host with the image workbench, which the machine Development uses.
async function host(t, answer = review(), upgrade = item()) {
  const { page, errors } = await desktop(t, 'linux', { can_build: true, upgrades: { outdated: 1, items: [upgrade] } })
  await page.evaluate(({ answer, installed }) => {
    window.reply.inventory.images.push(installed)
    Object.assign(window.reply.machines[0], { image: 'workbench' })
    window.review = answer
    window.answers.PreviewRebuild = () => structuredClone(window.review)
  }, { answer, installed })
  const button = name => page.getByRole('button', { name, exact: true })
  await button('Refresh').click()
  return { page, errors, button, dialog: page.getByRole('dialog'), calls: name => page.evaluate(name => window.calls.filter(c => c.startsWith(name)), name) }
}
const start = '20261227T000000Z'

test('only another installed build on the same host proves a rebuild', () => {
  const data = (images) => ({ inventory: images && { images } })
  const before = { host: 'Ubuntu · dev', ref: 'old' }
  const result = (images, host = 'Ubuntu · dev', was = before) => rebuildResult(data(images), 'workbench', host, was)
  assert.equal(result([{ name: 'workbench', ref: 'old' }]), 'same')
  assert.equal(result([{ name: 'workbench', ref: 'new' }]), 'new')
  assert.equal(result([{ name: 'workbench', ref: 'new', error: 'Damaged' }]), 'waiting')
  assert.equal(result([{ name: 'workbench', ref: 'new' }], 'Debian · dev'), 'waiting')
  assert.equal(result([{ name: 'workbench', ref: 'new' }], 'Ubuntu · dev', null), 'waiting')
  assert.equal(result([]), 'waiting')
  assert.equal(result(null), 'waiting')

  const list = (...items) => ({ upgrades: { items } })
  assert.ok(renewable(list(item()), 'workbench'))
  assert.ok(renewable(list(item({ state: 'current' })), 'workbench')) // for its newer packages
  assert.ok(!renewable(list(item({ state: 'current' }, { newer_snapshot: '' })), 'workbench'))
  assert.ok(!renewable(list(item({ rebuild: null })), 'workbench'))
  assert.ok(!renewable(list(item({}, { state: 'blocked', changes: null })), 'workbench')) // nothing to compare
  assert.ok(!renewable(list(item()), 'debian'))
  assert.ok(!renewable({ upgrades: null }, 'workbench'))

  assert.match(archiveDate(start), /27/)
  assert.equal(archiveDate('unpinned'), 'unpinned')
})

test('Upgrades leads to the review, and only a new build is a success', async t => {
  const { page, errors, button, dialog, calls } = await host(t)
  await button('Upgrades 1').click()
  const row = page.locator('.upgrades .finding')
  assert.match((await row.innerText()).replace(/\s+/g, ' '), /^Outdated Image workbench Installed Release 2 Contains an outdated guest agent\. The isolated builder can build it again from its saved recipe\. Scuro has newer packages of .*27.* for it\. Review Rebuild$/)
  await row.getByRole('button', { name: 'Review Rebuild of workbench' }).click()
  await dialog.getByRole('heading', { name: 'Review Rebuild: workbench' }).waitFor()
  await dialog.getByText('Ready to build in a terminal.').waitFor()
  const facts = (await dialog.locator('dl').allInnerTexts()).join(' ').replace(/\s+/g, ' ')
  for (const text of ['Installed Build Release 2 Contains an outdated guest agent', 'Recipe workbench of Scuro', 'Installed 6.18.60-scuro-cpu New 6.18.71-scuro-cpu', 'Guest Agent From the installed Scuro Changes', 'Stays the same Packages (2) git, python3',
    'Host local@workstation', '2 vCPUs, 2 GiB memory and a 6 GiB encrypted vault', 'Only reads from deb.debian.org and snapshot.debian.org', 'Used By Development']) assert.ok(facts.includes(text), text + ' in ' + facts)
  assert.deepEqual(await calls('OpenRebuild'), [])
  for (const [width, height] of [[1120, 680], [740, 520]]) {
    await page.setViewportSize({ width, height })
    assert.ok(await inView(button('Rebuild in Terminal')), width + ' by ' + height)
    assert.ok(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth), width + ' by ' + height)
  }
  await page.setViewportSize({ width: 1120, height: 680 })

  await button('Rebuild in Terminal').click()
  await dialog.getByText('The rebuild opened in a terminal').waitFor()
  await dialog.getByText('The installed image is still the earlier build.', { exact: false }).waitFor()
  await dialog.getByText('Waiting for the build in the terminal…').waitFor()
  assert.equal(await button('Rebuild in Terminal').count(), 0)
  await button('Refresh Images').click()
  await dialog.getByText('The installed image is still the earlier build.', { exact: false }).waitFor()

  await page.evaluate(() => {
    Object.assign(window.reply.inventory.images.at(-1), { ref: 'image-new', release: 3 })
    window.reply.upgrades = { outdated: 1, items: [{ component: 'machines', name: 'dev', state: 'outdated', installed: '', available: '', reason: 'Uses an outdated workbench image', action: 'restart', waits_for: null, needs_restart: true, command: '', note: '' }] }
  })
  await button('Refresh Images').click()
  await dialog.getByText('Image workbench has a new build').waitFor()
  await dialog.getByText('Machine Development: Uses an outdated workbench image. Restart this machine.').waitFor()
  assert.deepEqual(await calls('OpenRebuild'), ['OpenRebuild t'])
  await dialog.locator('.actions.sticky').getByRole('button', { name: 'Close' }).click()
  await page.getByText('1 of 1 component is outdated').waitFor()
  assert.deepEqual(errors, [])
})

test('A rebuild that needs a review asks for it, also after each change', async t => {
  const { page, errors, button, dialog, calls } = await host(t, review({}, {
    state: 'needs_review', problems: ['No recipe is saved for this image'],
    changes: { ...rebuild().changes, packages_known: false, kernel: { installed: '6.18.71-scuro-cpu', new: '6.18.71-scuro-cpu', changes: false }, agent_changes: false },
  }))
  await button('Upgrades 1').click()
  await button('Review Rebuild of workbench').click()
  await dialog.getByText('No recipe is saved for this image').waitFor()
  await dialog.getByText('Compare the rebuild, then confirm it.').waitFor()
  const agree = dialog.getByRole('checkbox', { name: 'I compared the recipe and the packages' })
  assert.ok(await button('Rebuild in Terminal').isDisabled())
  await agree.check()
  await dialog.getByText('Ready to build in a terminal.').waitFor()
  assert.equal(await dialog.getByText('Stays the same').count(), 2) // the kernel and the agent, and not the unknown packages

  // Other packages are another rebuild, so the answer does not count for it.
  await page.evaluate(() => Object.assign(window.review.image.rebuild, { snapshot: '20261227T000000Z', newer_snapshot: '', new_packages: true }))
  await dialog.getByRole('checkbox', { name: /^Use the newer packages of/ }).check()
  await dialog.getByText('Compare the rebuild, then confirm it.').waitFor()
  assert.equal(await agree.isChecked(), false)
  assert.ok(await dialog.getByRole('checkbox', { name: /^Use the newer packages of .*27/ }).isChecked())
  assert.deepEqual(await calls('PreviewRebuild'), ['PreviewRebuild workbench false', 'PreviewRebuild workbench true'])

  // A terminal that does not open uses the review too.
  await page.evaluate(() => { window.answers.OpenRebuild = () => ({ error: 'The terminal did not open.', command: 'scuro upgrade -image workbench' }) })
  await agree.check()
  await button('Rebuild in Terminal').click()
  await dialog.getByRole('alert').getByText('The terminal did not open.').waitFor()
  await dialog.getByText('Review the rebuild again to retry.').waitFor()
  assert.ok(await button('Rebuild in Terminal').isDisabled())
  await button('Re-check').click()
  await dialog.getByText('Compare the rebuild, then confirm it.').waitFor()
  await dialog.getByText('Scuro has a newer CPU kernel.', { exact: false }).waitFor({ state: 'detached' })
  await button('Cancel').click()
  await page.evaluate(() => window.reply.upgrades.items.push({ component: 'kernel', name: 'cpu', state: 'outdated', installed: '', available: '', reason: '', action: 'install', waits_for: null, needs_restart: false, command: '', note: '' }))
  await button('Refresh').click()
  await button('Review Rebuild of workbench').click()
  await dialog.getByText('Scuro has a newer CPU kernel.', { exact: false }).waitFor()
  await button('Cancel').click()
  assert.ok(await button('Review Rebuild of workbench').evaluate(el => el === document.activeElement))
  assert.deepEqual(errors, [])
})

test('A rebuild that is not possible says why, and what helps', async t => {
  const { page, errors, button, dialog, calls } = await host(t, review({
    can_run: false, key_status: { state: 'untrusted', action: 'Review a grant', next_command: 'scuro image trust-local -scope workbench', can_open: true },
    shortfall: ['Host vCPU limit would be exceeded.'],
  }, { state: 'blocked', problems: ['This host does not trust your signing key for this name'] }))
  await button('Upgrades 1').click()
  await button('Review Rebuild of workbench').click()
  await dialog.getByText('This host does not trust your signing key for this name').waitFor()
  await dialog.getByText('Host vCPU limit would be exceeded.').waitFor()
  assert.ok(await button('Rebuild in Terminal').isDisabled())
  await button('Open Key Setup in Terminal').click()
  assert.deepEqual(await calls('OpenKeySetup'), ['OpenKeySetup t'])

  const next = async (more, of) => {
    await page.evaluate(next => { window.review = next }, review(more, of))
    await button('Re-check').click()
  }
  await next({ can_run: false, old_services: true })
  await dialog.getByText('The Scuro services are older than the programs').waitFor()
  assert.ok(await button('Rebuild in Terminal').isDisabled())

  // A machine with an encrypted vault must stop first.
  await next({ can_run: false, image: item({ action: 'rebuild', ready: false, waits_for: ['dev'] }) })
  await dialog.getByText('Stop Development first. Its vault opens only with the installed image.').waitFor()
  assert.ok(await button('Rebuild in Terminal').isDisabled())

  await next({ can_run: false, image: item({ state: 'current', action: 'none', ready: false, reason: '' }) })
  await dialog.getByText('This image is current').waitFor()
  await dialog.getByText('You can still build it again with the newer packages.').waitFor()
  await dialog.getByText('Nothing to build.').waitFor()

  await page.evaluate(() => { window.answers.PreviewRebuild = () => ({ error: 'There is no image workbench on this host.', token: '' }) })
  await button('Re-check').click()
  await dialog.getByRole('alert').getByText('There is no image workbench on this host.').waitFor()
  assert.equal(await dialog.locator('dl').count(), 0)

  // Without a recipe, the file that the image was built from is the way.
  await page.evaluate(next => {
    window.answers.PreviewRebuild = () => next
    window.answers.BuildRecipes = () => ({ error: '', can_build: true, can_trust: true, recipes: [] })
  }, review({ can_run: false }, { state: 'blocked', problems: ['There is no recipe for this image'], changes: null, recipe: '' }))
  await button('Re-check').click()
  await button('Build From a Spec File…').click()
  await dialog.getByRole('heading', { name: 'Rebuild Image: workbench' }).waitFor()
  await button('Choose Spec File…').waitFor()
  await button('Cancel').click()
  await dialog.waitFor({ state: 'detached' })
  assert.deepEqual(errors, [])
})

test('The details of an image and a shell lead to the same review', async t => {
  const { page, errors, button, dialog, calls } = await host(t)
  await page.keyboard.press('4')
  await page.getByRole('button', { name: 'Images', exact: true }).click()
  await page.getByRole('row', { name: /workbench/ }).getByRole('button').first().click()
  await dialog.getByText('Scuro Versions').waitFor()
  await button('Review Rebuild').click()
  await dialog.getByText('Ready to build in a terminal.').waitFor()
  await button('Cancel').click()
  await button('Review Rebuild').and(page.locator(':focus')).waitFor()
  await page.keyboard.press('Escape')

  await page.evaluate(() => {
    window.reply.inventory.vaults = []
    window.reply.machines[0].actions.push('shell')
    Object.assign(window.details, { host_exec: true })
    window.answers.OpenShell = () => ({ error: 'The Scuro agent in the image workbench is too old to open a shell.', command: '', rebuild: 'workbench', restart: false })
  })
  await button('Refresh').click()
  await page.keyboard.press('2')
  await page.getByRole('button', { name: 'Development', exact: true }).first().click()
  await button('Open Workbench Shell').click()
  await button('Review Rebuild').click()
  await button('Rebuild in Terminal').and(page.locator(':enabled')).click()
  await page.evaluate(() => { Object.assign(window.reply.inventory.images.at(-1), { ref: 'image-new' }) })
  await button('Refresh Images').click()
  await button('Restart Development').click()
  await page.getByRole('alertdialog', { name: 'Restart Development' }).waitFor()
  assert.deepEqual(await calls('OpenBuild'), [])
  assert.deepEqual(errors, [])
})
