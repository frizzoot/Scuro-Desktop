import assert from 'node:assert/strict'
import { test } from 'node:test'
import { desktop, ubuntu } from './fixture.mjs'

const calls = page => page.evaluate(() => window.calls)

test('Unusable images are deleted one by one, each with its own result', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  await page.getByTitle('Images: 1').click()
  await page.getByText('300 MiB').waitFor()
  const open = page.getByRole('button', { name: 'Delete Unusable Images' })
  assert.equal(await open.count(), 0, 'Every image is usable')
  await page.evaluate(() => {
    const bad = (ref, name, extra) => ({ ref, keep: '', name, tier: 'native', release: 1, error: 'No valid signature', owner: 'dev', stored_bytes: 100 * 1048576, ...extra })
    window.reply.inventory.images.push(bad('a', 'old-a'), bad('b', 'old-b'), bad('c', 'old-c'), bad('d', 'old-d'), bad('e', 'kept', { keep: 'A machine uses it.' }))
    const review = ref => ({ error: ref === 'd' ? 'The machine web uses this image.' : '', token: ref === 'd' ? '' : 'token-' + ref, kind: 'image', name: 'old-' + ref, bytes: 100 * 1048576, vaults: ref === 'a' ? ['dev'] : [], disks: [] })
    window.answers.PreviewDelete = review
    window.review = review
  })
  await page.keyboard.press('F5')
  await open.click()
  await dialog.getByText('3 of 4 can be deleted, 300 MiB').waitFor()
  await dialog.getByText('Vaults that last started with it: dev.').waitFor()
  await dialog.getByText('This image stays. The machine web uses this image.').waitFor()
  assert.equal(await dialog.getByText('kept').count(), 0)
  assert.ok((await calls(page)).every(c => c.startsWith('PreviewDelete')))
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await dialog.waitFor({ state: 'detached' })
  assert.ok((await calls(page)).every(c => c.startsWith('PreviewDelete')))

  await open.click()
  await dialog.getByText('3 of 4 can be deleted').waitFor()
  await page.evaluate(() => {
    window.calls = []
    // The second image has another review now, and Scuro refuses the third.
    window.answers.PreviewDelete = ref => ({ ...window.review(ref), ...ref === 'b' && { token: 'token-b2' } })
    window.answers.DeleteStorage = token => {
      if (token === 'token-c') return { status: 'rejected', message: 'Nothing was deleted. Another user signed it.', name: '' }
      window.reply.inventory.images = window.reply.inventory.images.filter(x => 'token-' + x.ref !== token)
      return { status: 'done', message: 'The image was deleted.', name: '' }
    }
  })
  await dialog.getByRole('button', { name: 'Delete 3 Images' }).click()
  await dialog.getByText('1 of 4 deleted').waitFor()
  assert.deepEqual(await calls(page), ['PreviewDelete a', 'DeleteStorage token-a', 'PreviewDelete b', 'PreviewDelete c', 'DeleteStorage token-c'])
  const rows = dialog.locator('tbody tr')
  assert.match(await rows.nth(0).innerText(), /Deleted/)
  assert.match(await rows.nth(1).innerText(), /was not deleted[^]*Review Changed/)
  assert.match(await rows.nth(2).innerText(), /Another user signed it[^]*Rejected/)
  assert.match(await rows.nth(3).innerText(), /Stays/)
  await dialog.getByRole('button', { name: 'Close' }).last().click()
  await dialog.waitFor({ state: 'detached' })
  assert.equal(await page.getByRole('button', { name: 'old-a', exact: true }).count(), 0)
  await page.getByRole('button', { name: 'Activity' }).click()
  await dialog.getByText('Delete Image old-a').waitFor()
  await dialog.getByText('Delete Image old-c').waitFor()
  assert.deepEqual(errors, [])
})

test('A closed window of the cleanup sends nothing more', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  await page.getByTitle('Images: 1').click()
  await page.evaluate(() => {
    for (const ref of ['a', 'b']) window.reply.inventory.images.push({ ref, keep: '', name: 'old-' + ref, tier: 'native', release: 1, error: 'No valid signature', owner: 'dev', stored_bytes: 0 })
    window.answers.PreviewDelete = ref => ({ error: '', token: 'token-' + ref, kind: 'image', name: ref, bytes: 0, vaults: [], disks: [] })
    window.answers.DeleteStorage = () => new Promise(done => window.answer = done)
  })
  await page.keyboard.press('F5')
  await page.getByRole('button', { name: 'Delete Unusable Images' }).click()
  await dialog.getByRole('button', { name: 'Delete 2 Images' }).click()
  await page.waitForFunction(() => window.answer)
  await dialog.getByText('the rest of the images stay').waitFor()
  await page.keyboard.press('Escape')
  await dialog.waitFor({ state: 'detached' })
  await page.evaluate(() => window.answer({ status: 'done', message: 'The image old-a was deleted.', name: '' }))
  await page.locator('footer').getByText('The image old-a was deleted.').waitFor()
  assert.deepEqual((await calls(page)).filter(c => c.startsWith('Delete')), ['DeleteStorage token-a'])
  assert.deepEqual(errors, [])
})

test('The policy of a machine is saved to a file', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  await page.evaluate(() => {
    window.answers.SavePolicy = () => ({ cancelled: true, file: '', error: '' })
    window.answers.PreviewRemove = () => ({ error: '', token: 'r', label: 'Web Server', name: 'web', projects: [], issues: [], vault_mib: 1024, disk_bytes: 0, rules: [], unknown: [] })
  })
  await page.getByRole('button', { name: 'Web Server', exact: true }).first().click()
  const save = dialog.locator('.commands').getByRole('button', { name: 'Save Policy' })
  await save.click()
  await page.waitForFunction(() => window.calls.includes('SavePolicy web-0'))
  assert.equal(await dialog.getByText('was saved').count(), 0)
  await page.evaluate(() => { window.answers.SavePolicy = () => ({ cancelled: false, file: '', error: 'Nothing was saved. web.json exists already.' }) })
  await save.click()
  await dialog.getByRole('alert').getByText('exists already').waitFor()

  // The review of a removal asks for it, because the policy goes too.
  await dialog.getByRole('button', { name: 'Remove Machine' }).click()
  await page.evaluate(() => { window.answers.SavePolicy = () => ({ cancelled: false, file: '/home/local/web.json', error: '' }) })
  await dialog.getByRole('alertdialog').getByRole('button', { name: 'Save Policy' }).click()
  await dialog.getByText('The policy of Web Server was saved to /home/local/web.json.').waitFor()
  await dialog.getByRole('alertdialog').waitFor()
  await dialog.getByRole('button', { name: 'Close Details' }).click()
  await dialog.waitFor({ state: 'detached' })

  await page.getByRole('row', { name: /Development/ }).first().click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Save Policy' }).click()
  await page.locator('footer').getByText('The policy of Development was saved').waitFor()
  assert.deepEqual(errors, [])
})

test('Build Image previews a recipe, guides signing-key setup, and launches in a terminal', async t => {
  const { page, errors } = await desktop(t, 'linux', { can_build: true })
  const dialog = page.getByRole('dialog')
  await page.getByTitle('Images: 1').click()
  const open = page.getByRole('button', { name: 'Build Image' })
  await open.waitFor()

  await page.evaluate(() => {
    window.trusted = false
    window.answers.PreviewBuild = req => ({
      error: '',
      token: window.trusted ? 'tok-ready' : 'tok-untrusted',
      name: req.name || req.recipe || 'workbench',
      backend: 'builder',
      backend_available: true,
      can_build: true,
      can_run: window.trusted,
      architecture: 'amd64',
      release: 'trixie',
      snapshot: '20261227T000000Z',
      source_date_epoch: 1798329600,
      packages: ['ca-certificates', 'curl', 'git', 'python3'],
      kernel: { kind: 'cpu', version: '6.18.71-scuro-cpu', release: 3, architecture: 'amd64', sha256: 'a'.repeat(64), erofs_zip: ['lz4'] },
      compression: 'lz4',
      compression_requested: 'lz4',
      signing: { key_present: true, trusted_for_name: window.trusted, signer_id: 'b'.repeat(64), enroll_hint: 'scuro image key-status -name workbench' },
      key_status: window.trusted ? null : { state: 'untrusted', action: 'Review a host-wide grant for workbench', next_command: 'scuro image trust-local -scope workbench', can_open: true },
      workload: { argv: ['/usr/bin/sleep', 'infinity'], uid: 1000, gid: 1000, login_home: '/scratch' },
      policy_preview: req.no_policy ? { action: 'none', path: '', rules: null } : {
        action: 'write',
        path: '/home/user/.config/scuro/policies/workbench.json',
        rules: { vcpus: 2, memory_mib: 2048, egress: ['example.com port 443'], routes: [], listen: [], host_exec: true },
      },
      builder_source: 'https://snapshot.debian.org/archive/debian/20261227T000000Z/',
      builder_security_source: 'https://snapshot.debian.org/archive/debian-security/20261227T000000Z/',
      builder_vm: { vcpus: 2, memory_mib: 2048, vault_mib: 6144, egress: ['deb.debian.org:443 (read-only)', 'snapshot.debian.org:443 (read-only)'] },
      warnings: [],
      shortfall: [],
      command: 'scuro build -y workbench',
    })
  })

  await open.click()
  await dialog.getByRole('combobox', { name: 'Recipe' }).selectOption('workbench')
  await dialog.getByRole('button', { name: 'Review Build' }).click()
  await dialog.getByText('Signing key is not trusted for workbench').waitFor()
  assert.deepEqual(await archives(dialog), [
    ['Archive', 'https://snapshot.debian.org/archive/debian/20261227T000000Z/'],
    ['Security Archive', 'https://snapshot.debian.org/archive/debian-security/20261227T000000Z/'],
  ])
  assert.equal(await dialog.getByRole('button', { name: 'Build in Terminal' }).isDisabled(), true)
  // The access of the machines is not the access of the builder VM.
  assert.deepEqual(await section(dialog, 'Machines from This Image'), [
    ['Policy', 'Writes a new policy /home/user/.config/scuro/policies/workbench.json'],
    ['Internet', 'example.com port 443'], ['Routes', 'None'], ['Accepts', 'No connections'], ['Host Commands', 'Allowed'],
  ])
  assert.deepEqual((await section(dialog, 'Isolated Builder VM'))[1], ['Network', 'deb.debian.org:443 (read-only) snapshot.debian.org:443 (read-only)'])

  await dialog.getByRole('button', { name: 'Open Key Setup in Terminal' }).click()
  await page.waitForFunction(() => window.calls.includes('OpenKeySetup tok-untrusted'))

  await page.evaluate(() => { window.trusted = true })
  await dialog.getByRole('button', { name: 'Re-check' }).click()
  await dialog.getByText('Ready to build in a terminal.').waitFor()
  assert.equal(await dialog.getByRole('button', { name: 'Build in Terminal' }).isDisabled(), false)

  await dialog.getByRole('button', { name: 'Build in Terminal' }).click()
  await page.waitForFunction(() => window.calls.includes('OpenBuild tok-ready'))
  await dialog.getByText('Build opened in a terminal').waitFor()

  // After refreshing once the build installs, New Machine with workbench appears.
  await page.evaluate(() => {
    window.reply.inventory.images.push({ ref: 'image-2', keep: '', name: 'workbench', tier: 'native', release: 1, error: '', owner: 'dev', stored_bytes: 120 * 1048576 })
  })
  await dialog.getByRole('button', { name: 'Refresh Images' }).click()
  await dialog.getByRole('button', { name: 'New Machine with workbench' }).click()
  await dialog.getByRole('heading', { name: 'New Machine' }).waitFor()
  assert.deepEqual(errors, [])
})

// The rows under one heading of a review, up to the next heading.
const section = (dialog, title) => dialog.getByRole('heading', { name: title }).evaluate(heading => {
  const rows = []
  for (let part = heading.nextElementSibling; part && part.tagName !== 'H3'; part = part.nextElementSibling) {
    for (const term of part.querySelectorAll('dt')) rows.push([term.textContent, term.nextElementSibling.innerText.replace(/\s+/g, ' ').trim()])
  }
  return rows
})

// The archives that the review of a build names, with their labels.
const archives = dialog => dialog.locator('dt').evaluateAll(terms => terms
  .filter(term => term.textContent.endsWith('Archive'))
  .map(term => [term.textContent, term.nextElementSibling.textContent.trim()]))

const vaultLayout = dialog => dialog.evaluate(el => Array.from(
  el.querySelectorAll('.dialog-title, .file-row, .file-row button, .check, .notification, .footer'),
  part => part.getBoundingClientRect().toJSON(),
))

async function assertVaultFits(dialog) {
  const overflow = await dialog.evaluate(el => [el, el.querySelector('.dialog-body'), el.querySelector('.notification'), el.querySelector('.footer')]
    .filter(part => part.scrollWidth > part.clientWidth + 1 || part.scrollHeight > part.clientHeight + 1 ||
      part.getBoundingClientRect().bottom > window.innerHeight)
    .map(part => part.className))
  assert.deepEqual(overflow, [], 'The dialog, file controls, notification, and actions all fit without scrolling')
}

test('Vault backup reports a failed image export without shifting its controls', async t => {
  const { page, errors } = await desktop(t, 'linux', { can_backup_vault: true })
  page.setDefaultTimeout(8000)
  await page.setViewportSize({ width: 465, height: 390 })
  const button = name => page.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    Object.assign(window.reply.inventory.vaults[0], { keep: '', in_use: false })
    window.answers.PrepareVaultJob = () => ({ token: 'job', name: 'dev', distribution: '', error: '' })
    window.answers.PickVaultFile = (_, key) => ({
      name: key ? 'recipient.pub' : '/home/operator/backup archives/' + 'long destination directory/'.repeat(5) + 'dev backup.scuro-vault',
      error: '',
    })
    window.answers.RunVaultJob = () => new Promise(done => window.finishVault = done)
    window.answers.CancelVaultJob = () => {
      window.imageExportError = 'Scuro stopped copying the image. The vault archive stays at the destination. ' +
        'To include the image with a future backup, retry using a new destination. '.repeat(5)
      window.finishVault?.({ status: 'partial', message: window.imageExportError })
    }
  })
  await button('Refresh').click()
  await page.keyboard.press('4')
  await button('Vaults').click()
  await page.getByRole('row', { name: /dev.*Detached/ }).waitFor()
  await button('dev').click()
  await button('Back Up Vault').click()
  assert.ok(await button('Save Backup').isDisabled())
  await button('Choose Destination').click()
  await button('Choose Public Key').click()
  await page.getByText('recipient.pub').waitFor()
  await page.getByRole('checkbox', { name: /matching image/ }).check()
  const dialog = page.getByRole('dialog', { name: /Back Up Vault/ })
  const before = await vaultLayout(dialog)
  await assertVaultFits(dialog)
  await button('Save Backup').click()
  await dialog.getByRole('status').getByText('Backing up vault…').waitFor()
  assert.deepEqual(await vaultLayout(dialog), before)
  await assertVaultFits(dialog)
  await button('Cancel').click()
  await dialog.getByRole('status').getByText('Vault backup saved · image export failed', { exact: true }).waitFor()
  assert.deepEqual(await vaultLayout(dialog), before)
  await assertVaultFits(dialog)
  await button('Copy details').click()
  await page.waitForFunction(() => window.actions.includes('copy ' + window.imageExportError))
  await assertVaultFits(dialog)
  assert.deepEqual(await vaultLayout(dialog), before)
  assert.ok((await calls(page)).includes('RunVaultJob job true'))
  await page.getByRole('dialog').getByRole('button', { name: 'Close', exact: true }).last().click()
  await page.waitForFunction(() => document.activeElement?.getAttribute('data-focus') === 'backup vault')
  assert.deepEqual(errors, [])
})

test('Vault verification explains a wrong key and confirms a matching one', async t => {
  const { page, errors } = await desktop(t, 'windows', { can_backup_vault: true })
  page.setDefaultTimeout(8000)
  await page.setViewportSize({ width: 465, height: 390 })
  const button = name => page.getByRole('button', { name, exact: true })
  await page.keyboard.press('4')
  await button('Vaults').click()
  await page.evaluate(() => {
    window.answers.PrepareVaultJob = () => ({ token: 'verify', name: '', distribution: 'Debian', error: '' })
    window.answers.PickVaultFile = (_, key) => {
      if (key && !window.triedVaultKey) {
        window.triedVaultKey = true
        return { error: 'Choose the private key through the selected WSL distribution’s Linux filesystem.' }
      }
      return {
        name: key ? 'identity.key' : 'C:/Users/Operator/Downloads/Recovery archives/desktop-test.scuro-vault',
        error: '',
      }
    }
    window.answers.RunVaultJob = () => ({
      status: 'rejected',
      message: 'This backup was made for the public recovery key with fingerprint 49bf92f542a2fbb654406eb9b3d8dc81',
    })
  })
  await button('Verify Backup').click()
  const dialog = page.getByRole('dialog', { name: 'Verify Backup' })
  await dialog.getByText('\\\\wsl.localhost\\Debian\\home', { exact: true }).waitFor()
  await dialog.getByRole('button', { name: 'Copy WSL directory path' }).waitFor()
  const chooseArchive = dialog.getByRole('button', { name: 'Choose Archive' })
  const chooseKey = dialog.getByRole('button', { name: 'Choose Private Key' })
  const verify = dialog.getByRole('button', { name: 'Verify Backup' })
  assert.ok(await verify.isDisabled())
  await chooseArchive.click()
  await dialog.getByText('desktop-test.scuro-vault', { exact: true }).waitFor()
  const beforePickerError = await vaultLayout(dialog)
  await chooseKey.click()
  await dialog.getByRole('alert').getByText(/selected WSL distribution/).waitFor()
  assert.deepEqual(await vaultLayout(dialog), beforePickerError)
  await assertVaultFits(dialog)
  await chooseKey.click()
  await dialog.getByText('identity.key', { exact: true }).waitFor()

  const archiveButton = await chooseArchive.boundingBox()
  const keyButton = await chooseKey.boundingBox()
  assert.equal(archiveButton.x, keyButton.x)
  assert.equal(archiveButton.width, keyButton.width)
  await assertVaultFits(dialog)

  const beforeVerification = await vaultLayout(dialog)
  await verify.click()
  const failed = dialog.getByRole('alert')
  await failed.getByText('Verification failed', { exact: true }).waitFor()
  await failed.getByText('This backup requires a different private recovery key.', { exact: false }).waitFor()
  await failed.getByText('49bf92f542a2fbb654406eb9b3d8dc81', { exact: true }).waitFor()
  assert.deepEqual(await vaultLayout(dialog), beforeVerification)
  await assertVaultFits(dialog)

  await dialog.getByRole('button', { name: 'Close', exact: true }).last().click()
  await dialog.waitFor({ state: 'detached' })
  await page.evaluate(() => {
    window.answers.RunVaultJob = () => ({ status: 'done', message: 'Scuro verified the vault archive and recovery key.' })
  })
  await button('Verify Backup').click()
  await chooseArchive.click()
  await chooseKey.click()
  const beforeSuccess = await vaultLayout(dialog)
  await verify.click()
  await dialog.getByText('Backup verified', { exact: true }).waitFor()
  await dialog.getByText('The archive and key match. Restore in a terminal to test unlock.').waitFor()
  assert.deepEqual(await vaultLayout(dialog), beforeSuccess)
  await assertVaultFits(dialog)
  assert.deepEqual((await calls(page)).filter(call => call.startsWith('RunVaultJob')), [
    'RunVaultJob verify false',
    'RunVaultJob verify false',
  ])
  assert.deepEqual(errors, [])
})

test('Build Image saves the recipe of a spec file only on request', async t => {
  const { page, errors } = await desktop(t, 'windows', { ...ubuntu, can_build: true })
  await page.keyboard.press('4')
  await page.getByRole('button', { name: 'Images', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await page.evaluate(() => {
    window.says = true
    window.answers.OpenSpecFile = () => ({ error: '', cancelled: false, ref: 'spec-1', file: 'C:\\Recipes\\spec.json' })
    window.answers.PreviewBuild = q => {
      window.asked = q
      return {
        error: '', token: 'tok', name: 'mytool', backend: 'builder', backend_available: true, can_build: true, can_run: true,
        architecture: 'amd64', release: 'trixie', snapshot: '20261227T000000Z', source_date_epoch: 1798329600, packages: ['git'],
        kernel: { kind: 'cpu', version: '6.18.71-scuro-cpu', release: 3, architecture: 'amd64', sha256: 'a'.repeat(64), erofs_zip: [] },
        compression: 'lz4', compression_requested: 'lz4', signing: { key_present: true, trusted_for_name: true, signer_id: 'b'.repeat(64), enroll_hint: '' },
        key_status: null, workload: { argv: ['/usr/bin/sleep', 'infinity'], uid: 1000, gid: 1000, login_home: '/scratch' },
        policy_preview: { action: 'none', path: '', rules: null }, saves_recipe: window.says ? q.save || !!q.recipe : null,
        builder_source: '', builder_security_source: '', builder_vm: null, warnings: [], shortfall: [], command: 'scuro build',
      }
    }
  })
  const recipe = () => dialog.locator('dt', { hasText: /^Recipe$/ }).locator('xpath=following-sibling::dd[1]')
  const save = dialog.getByRole('checkbox', { name: 'Save this recipe for future rebuilds' })
  const review = async () => {
    await dialog.getByRole('button', { name: 'Review Build' }).click()
    await dialog.getByText('Ready to build in a terminal.').waitFor()
    return page.evaluate(() => window.asked.save)
  }
  const back = () => dialog.getByRole('button', { name: 'Back' }).click()

  await page.getByRole('button', { name: 'Build Image', exact: true }).click()
  // Scuro saves its own recipes anyway, so there is no question for them.
  await dialog.getByRole('combobox', { name: 'Recipe' }).waitFor()
  assert.equal(await save.count(), 0)
  assert.equal(await review(), false)
  assert.match(await recipe().innerText(), /^Saved on Ubuntu when the image is installed/)
  await back()

  await dialog.getByRole('radio', { name: /From a spec file/ }).check()
  await dialog.getByRole('button', { name: 'Choose Spec File…' }).click()
  await dialog.getByRole('button', { name: 'Choose Another Spec File…' }).waitFor()
  assert.equal(await save.isChecked(), false)
  await dialog.getByText('Scuro keeps the recipe on Ubuntu when the image is installed.').waitFor()
  assert.equal(await review(), false)
  assert.equal(await recipe().innerText(), 'Not saved')
  await back()
  await save.check()
  assert.equal(await review(), true)
  assert.match(await recipe().innerText(), /^Saved on Ubuntu .*\n+The Debian release, the archive date,/)
  await back()

  // The choice does not stay for a built-in recipe, and an older Scuro says nothing.
  await dialog.getByRole('radio', { name: 'Built-in recipe' }).check()
  await page.evaluate(() => { window.says = false })
  assert.equal(await review(), false)
  assert.equal(await recipe().count(), 0)
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  await page.evaluate(() => { window.answers.BuildRecipes = () => ({ error: '', can_build: true, can_trust: true, can_save: false, recipes: [] }) })
  await page.getByRole('button', { name: 'Build Image', exact: true }).click()
  await dialog.getByRole('button', { name: 'Choose Spec File…' }).waitFor()
  assert.equal(await save.count(), 0)
  assert.deepEqual(errors, [])
})

test('Build Image offers programs for ARM only on a host that can translate them', async t => {
  const { page, errors } = await desktop(t, 'windows', { ...ubuntu, can_build: true })
  await page.keyboard.press('4')
  await page.getByRole('button', { name: 'Images', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await page.evaluate(() => {
    window.reply.inventory.images.push({ ref: 'image-arm', keep: '', name: 'workbench-arm64', tier: 'native', programs: 'arm64', release: 1, error: '', owner: 'dev', stored_bytes: 120 * 1048576 })
    window.answers.PreviewBuild = q => {
      window.asked = q
      return {
        error: '', token: 'tok', name: q.arm ? 'workbench-arm64' : 'workbench', backend: 'builder', backend_available: true, can_build: true, can_run: !q.arm,
        architecture: 'amd64', programs: q.arm ? 'arm64' : '', release: 'trixie', snapshot: '20261227T000000Z', source_date_epoch: 1798329600, packages: ['git'],
        kernel: { kind: 'cpu', version: '6.18.71-scuro-cpu', release: 3, architecture: 'amd64', sha256: 'a'.repeat(64), erofs_zip: [], programs: [] },
        kernel_problem: q.arm ? 'The signed CPU kernel 6.18.71-scuro-cpu cannot run programs for arm64.' : '',
        compression: 'lz4', compression_requested: 'lz4', signing: { key_present: true, trusted_for_name: true, signer_id: 'b'.repeat(64), enroll_hint: '' },
        key_status: null, workload: { argv: ['/usr/bin/sleep', 'infinity'], uid: 1000, gid: 1000, login_home: '/scratch' },
        policy_preview: { action: 'none', path: '', rules: null }, saves_recipe: true,
        builder_source: '', builder_security_source: '', builder_vm: null, warnings: [], shortfall: [], command: 'scuro build',
      }
    }
  })
  const arm = dialog.getByRole('checkbox', { name: 'Programs for 64-bit ARM (experimental)' })
  const programs = dialog.locator('dt', { hasText: /^Programs$/ }).locator('xpath=following-sibling::dd[1]')
  const asked = () => page.evaluate(() => window.asked.arm)

  await page.getByRole('button', { name: 'Build Image', exact: true }).click()
  await arm.waitFor()
  assert.equal(await arm.isChecked(), false)
  await dialog.getByText('The image name ends with -arm64.').waitFor()
  await dialog.getByRole('button', { name: 'Review Build' }).click()
  await dialog.getByText('Ready to build in a terminal.').waitFor()
  assert.equal(await asked(), false)
  assert.equal(await programs.count(), 0)
  await dialog.getByRole('button', { name: 'Back' }).click()

  await arm.check()
  await dialog.getByRole('button', { name: 'Review Build' }).click()
  await dialog.getByRole('heading', { name: 'Review Image Build: workbench-arm64' }).waitFor()
  assert.equal(await asked(), true)
  assert.equal(await programs.innerText(), 'arm64, translated in the machine')
  await dialog.getByText('cannot run programs for arm64').waitFor()
  assert.equal(await dialog.getByRole('button', { name: 'Build in Terminal' }).isDisabled(), true)
  await dialog.getByRole('button', { name: 'Back' }).click()
  assert.equal(await arm.isChecked(), true)
  await dialog.getByRole('radio', { name: /From a spec file/ }).check()
  await dialog.getByText('The image name ends with -arm64, unless you enter another name.').waitFor()
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  // An ARM host, or an older Scuro.
  await page.evaluate(() => { window.answers.BuildRecipes = () => ({ error: '', can_build: true, can_trust: true, can_save: true, can_arm: false, recipes: [{ name: 'workbench', description: 'Tools' }] }) })
  await page.getByRole('button', { name: 'Build Image', exact: true }).click()
  await dialog.getByRole('combobox', { name: 'Recipe' }).waitFor()
  assert.equal(await arm.count(), 0)
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  // The list and the details of the installed image say it too.
  await page.getByRole('button', { name: 'Refresh', exact: true }).click()
  const row = page.getByRole('row', { name: /workbench-arm64/ })
  await row.getByText('Native, arm64').waitFor()
  await row.getByRole('button', { name: /workbench-arm64/ }).click()
  await dialog.getByText('arm64, translated in the machine').waitFor()
  assert.deepEqual(errors, [])
})

test('Build Image handles rebuild identity, capacity re-check, and missing kernel', async t => {
  const { page, errors } = await desktop(t, 'linux', { can_build: true })
  await page.keyboard.press('4')
  await page.getByRole('button', { name: 'Images', exact: true }).click()
  const dialog = page.getByRole('dialog')

  await page.evaluate(() => {
    // Pre-existing workbench image installed before rebuild.
    window.reply.inventory.images.push({ ref: 'image-old', keep: '', name: 'workbench', tier: 'native', release: 1, error: '', owner: 'dev', stored_bytes: 120 * 1048576 })
    window.shortfall = ['The builder VM would exceed the vCPU limit of this host: it needs 2 vCPUs, and 4 of 4 vCPUs are already in use.']
    window.kernelMissing = false
    window.seq = 0
    window.answers.BuildRecipes = () => ({
      error: '', can_build: true, can_trust: true,
      recipes: [{ name: 'workbench', description: 'Immutable developer workbench' }],
    })
    window.answers.PreviewBuild = () => ({
      error: '',
      token: 'tok-' + (++window.seq),
      name: 'workbench',
      backend: 'builder',
      backend_available: true,
      can_build: true,
      can_run: window.shortfall.length === 0 && !window.kernelMissing,
      architecture: 'amd64',
      release: 'trixie',
      snapshot: '20261227T000000Z',
      source_date_epoch: 1798329600,
      packages: ['git'],
      kernel: { kind: 'cpu', version: window.kernelMissing ? '' : '6.18.71-scuro-cpu', release: window.kernelMissing ? 0 : 3, architecture: 'amd64', sha256: window.kernelMissing ? '' : 'a'.repeat(64), erofs_zip: ['lz4'] },
      compression: 'lz4',
      compression_requested: 'lz4',
      signing: { key_present: true, trusted_for_name: true, signer_id: 'b'.repeat(64), enroll_hint: '' },
      key_status: null,
      workload: { argv: ['/usr/bin/sleep', 'infinity'], uid: 1000, gid: 1000, login_home: '/scratch' },
      policy_preview: { action: 'reuse', path: '/home/user/.config/scuro/policies/workbench.json', rules: { vcpus: 2, memory_mib: 2048, egress: ['example.com port 443'], routes: [], listen: [], host_exec: false } },
      builder_source: 'https://snapshot.debian.org/archive/debian/20261227T000000Z/',
      builder_security_source: '',
      builder_vm: { vcpus: 2, memory_mib: 2048, vault_mib: 6144, egress: ['deb.debian.org:443 (read-only)'] },
      warnings: [],
      shortfall: window.shortfall,
      kernel_problem: window.kernelMissing ? 'no installed cpu kernel' : '',
      command: 'scuro build -y -backend builder workbench',
    })
  })

  await page.getByRole('button', { name: 'Refresh', exact: true }).click()
  await page.getByRole('row', { name: /workbench/ }).waitFor()
  await page.getByRole('button', { name: 'Build Image', exact: true }).click()
  await dialog.getByRole('combobox', { name: 'Recipe' }).selectOption('workbench')
  await dialog.getByRole('button', { name: 'Review Build' }).click()

  // Trusted key but capacity shortfall: Re-check must be available.
  await dialog.getByText('Host limits block the builder VM').waitFor()
  // This plan has no security archive, so there is no row for it.
  assert.deepEqual(await archives(dialog), [['Archive', 'https://snapshot.debian.org/archive/debian/20261227T000000Z/']])
  assert.equal(await dialog.getByRole('button', { name: 'Build in Terminal' }).isDisabled(), true)

  // Missing kernel notice is promoted when kernel is missing.
  await page.evaluate(() => { window.shortfall = []; window.kernelMissing = true })
  await dialog.getByRole('button', { name: 'Re-check' }).click()
  await dialog.getByText('CPU guest kernel unavailable').waitFor()
  assert.equal(await dialog.getByRole('button', { name: 'Build in Terminal' }).isDisabled(), true)

  // Resolve and re-check without reopening.
  await page.evaluate(() => { window.kernelMissing = false })
  await dialog.getByRole('button', { name: 'Re-check' }).click()
  await dialog.getByText('Ready to build in a terminal.').waitFor()
  await dialog.getByRole('button', { name: 'Build in Terminal' }).click()

  // Existing image must NOT be presented as the new build.
  await dialog.getByText('An image with this name is already installed. Check the terminal for the rebuild result.').waitFor()
  assert.equal(await dialog.getByRole('button', { name: 'New Machine with workbench' }).count(), 0)

  // Once a newer build replaces it, Desktop shows the updated message and New Machine button.
  await page.evaluate(() => {
    const img = window.reply.inventory.images.find(x => x.name === 'workbench')
    img.ref = 'image-new'
    img.release = 2
  })
  await dialog.getByRole('button', { name: 'Refresh Images' }).click()
  await dialog.getByText('Image workbench was updated').waitFor()
  await dialog.getByRole('button', { name: 'New Machine with workbench' }).waitFor()
  assert.deepEqual(errors, [])
})
