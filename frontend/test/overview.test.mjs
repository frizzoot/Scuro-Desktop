import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, ubuntu } from './fixture.mjs'

test('inventory, host checks and refresh', async t => {
  const { page, errors } = await desktop(t)
  assert.equal(await page.locator('.caption').count(), 0)
  const rows = page.locator('tbody tr')
  assert.equal(await rows.count(), 3)
  const button = name => page.getByRole('button', { name, exact: true })
  const screen = name => page.locator('nav').getByRole('button', { name })
  await button('Development').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByText('16 GiB').waitFor()
  assert.doesNotMatch(await dialog.innerText(), /-1%/)
  // Text from Scuro stays text. A policy setting is not an observation.
  await dialog.getByText('<b>deb.debian.org</b> 443 [read-only]').waitFor()
  await dialog.getByText('+ egress to example.com:443').waitFor()
  await page.keyboard.press('Escape')
  await page.getByRole('heading', { name: 'Home', exact: true }).waitFor()
  assert.ok(await button('Development').evaluate(el => document.activeElement === el))
  const counts = page.getByRole('group', { name: 'Machine counts' })
  assert.deepEqual(await counts.locator('span').allTextContents(), ['3 machines', '1 running', '1 paused', '1 stopped'])
  assert.equal(await counts.locator('button, a, [tabindex]').count(), 0)
  await button('View All Machines').click()
  await button('Memory').click()
  assert.match(await rows.first().innerText(), /Research/)
  await button('Memory').click()
  assert.match(await rows.first().innerText(), /Development/)
  await page.keyboard.press('/')
  assert.ok(await page.getByRole('searchbox').evaluate(el => document.activeElement === el))
  await page.getByRole('searchbox').fill('dev')
  assert.equal(await rows.count(), 1)
  await page.getByRole('searchbox').clear()
  await page.getByLabel('Filter by State').selectOption('paused')
  assert.match(await rows.innerText(), /Research/)
  await screen('Home').click()
  await button('Routes 2 1 blocked').click()
  await rows.getByText('Waiting', { exact: true }).waitFor()
  await page.getByLabel('Filter by Status').selectOption('Blocked')
  assert.equal(await rows.count(), 1)
  assert.match(await rows.innerText(), /No matching listen rule/)
  await button('Host Access').click()
  await page.getByText('Open', { exact: true }).waitFor()
  await button('Forwards').click()
  await page.getByText('127.0.0.1:8080').waitFor()
  await page.keyboard.press('4')
  await rows.getByText('Usable', { exact: true }).waitFor()
  await button('Vaults').click()
  await rows.getByText('Attached', { exact: true }).waitFor()
  await button('Disks').click()
  await page.getByText('No entries in this view.').waitFor()
  await screen('Access').click()
  await button('Policies').click()
  await page.getByText('Missing image').waitFor()
  await screen('Host').click()
  await page.getByRole('checkbox').check()
  assert.equal(await page.locator('.finding').count(), 1)
  await page.getByText('Check the service').waitFor()
  await page.getByLabel('Use Light Theme').click()
  await page.getByLabel('Use Dark Theme').waitFor()
  await page.setViewportSize({ width: 740, height: 520 })
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))

  for (let key = 1; key <= 7; key++) {
    await page.keyboard.press(String(key))
    await page.locator('nav button').nth(key-1).and(page.locator('[aria-current=page]')).waitFor()
    assert.ok(await page.evaluate(() => document.querySelector('article').scrollWidth <= document.querySelector('article').clientWidth))
  }
  await page.getByLabel('Table Spacing').selectOption({ label: 'Compact' })
  await screen('Machines').click()
  const refresh = page.getByRole('button', { name: 'Refresh' })
  await page.evaluate(() => { window.reply.machines = [] })
  await refresh.click()
  await page.getByText('No machines on this host').waitFor()
  await page.evaluate(() => {
    window.reply.machines = null
    window.reply.machineError = '<b>Service unavailable</b>'
  })
  await refresh.click()
  await page.getByText('<b>Service unavailable</b>').waitFor()
  assert.equal(await page.locator('article b').count(), 0)
  await page.evaluate(() => {
    window.reply.inventory.summary.find(s => s.resource === 'Routes').complete = false
    window.reply.inventory.routes = []
  })
  await refresh.click()
  await screen('Network').click()
  await page.getByText(/Incomplete list/).waitFor()
  await page.getByText('No entries were returned.').waitFor()
  await page.evaluate(() => {
    window.reply.inventory = null
    window.reply.inventoryError = 'Report unavailable'
    window.reply.machines = [{ ref: '', actions: [], name: 'fallback', image: '', label: '', state: 'running' }]
    window.reply.machineError = ''
  })
  await refresh.click()
  await page.getByText('Report unavailable').waitFor()
  await screen('Machines').click()
  await page.getByText('fallback', { exact: true }).waitFor()
  assert.match(await page.locator('.host-button').innerText(), /This Computer · local/)
  assert.deepEqual(errors, [])
})

test('Home searches every machine and links to the reported inventory', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  await page.getByText('6 vCPUs').waitFor()
  await page.getByText('12 GiB RAM').waitFor()
  assert.match(await page.locator('.machines tbody tr').first().innerText(), /26%/)
  assert.doesNotMatch(await page.locator('.machines').innerText(), /-1%/)
  const first = page.locator('.route-link').first()
  assert.match(await first.innerText(), /Blocked/)
  await first.click()
  await page.getByRole('dialog').getByText('No matching listen rule').waitFor()
  await page.keyboard.press('Escape')
  await page.evaluate(() => {
    for (let i = 0; i < 4; i++) window.reply.machines.push({
      ...window.reply.machines[0], name: 'node-' + i, ref: 'node-' + i, label: 'Node ' + i, image: 'Alpine', state: 'unknown',
    })
    window.reply.inventory.summary.find(s => s.resource === 'Routes').complete = false
  })
  await button('Refresh').click()
  await button('Routes Unknown').waitFor()
  await button('Policies 2 1 invalid').waitFor()
  await page.getByText('4 unknown', { exact: true }).waitFor()
  await page.getByText('— vCPUs').waitFor()
  assert.equal(await button('Node 3').count(), 0)
  await page.keyboard.press('/')
  const search = page.getByRole('searchbox')
  assert.ok(await search.evaluate(el => document.activeElement === el))
  await search.fill('alpine')
  await page.getByText('7 machines', { exact: true }).waitFor()
  assert.equal(await page.locator('.fleet tbody tr').count(), 4)
  await search.fill('node-3')
  await button('Node 3').click()
  await page.getByRole('dialog').getByText('Hostname').waitFor()
  await page.keyboard.press('Escape')
  await search.fill('no such machine')
  await page.getByText('No machines match this search.').waitFor()
  await button('Guest Kernels 1').click()
  await page.getByRole('button', { name: 'Guest Kernels', pressed: true }).waitFor()
  await page.keyboard.press('1')
  await button('GPUs 0').click()
  await page.getByRole('button', { name: 'GPUs', pressed: true }).waitFor()
  assert.deepEqual(errors, [])
})

test('Home keeps the window frame and project rows in view', async t => {
  const { page, errors } = await desktop(t, 'windows', ubuntu)
  await page.evaluate(() => {
    window.reply.projects.list = [{ ref: 'p', name: 'stack', status: 'Incomplete', reason: 'no_members', members: [], routes: 0, checks: [] }]
    window.reply.doctor.kernel = '6.12-microsoft-standard-WSL2-x86_64'
  })
  await page.getByRole('button', { name: 'Refresh' }).click()
  const project = page.getByRole('button', { name: 'stack' })
  await project.waitFor()
  const host = page.getByRole('complementary', { name: 'Inventory and host checks' })
  for (const [width, height] of [[1120, 760], [1024, 680], [881, 620], [740, 520]]) {
    await page.setViewportSize({ width, height })
    await page.locator(width > 960 ? '.shell:not(.panelOnly)' : '.shell.panelOnly').waitFor()
    const heading = await page.getByRole('heading', { name: 'Home', exact: true }).boundingBox()
    const counts = await page.getByRole('group', { name: 'Machine counts' }).boundingBox()
    assert.ok(counts.x >= heading.x + heading.width)
    assert.ok(Math.abs(counts.y + counts.height / 2 - heading.y - heading.height / 2) <= 1)
    const machines = await page.locator('.fleet').boundingBox()
    const panel = await host.boundingBox()
    assert.ok(panel.x >= machines.x + machines.width)
    assert.equal(panel.x + panel.width, width)
    assert.equal(panel.width, width > 960 ? (await page.locator('nav').boundingBox()).width : 48)
    const footer = await page.locator('footer').boundingBox()
    assert.equal(footer.y + footer.height, height)
    assert.ok(await page.locator('.shell').evaluate(el => {
      const frame = getComputedStyle(el, '::after')
      return frame.pointerEvents === 'none' && ['Top','Right','Bottom','Left'].every(side => parseFloat(frame['border' + side + 'Width']) >= 2) // one pixel can be cut off
    }))
    assert.ok(await page.locator('article, .overview .panel').evaluateAll(els => els.every(el => el.scrollWidth <= el.clientWidth)))
    assert.ok(await page.locator('.machines .state, .machines td:nth-child(3)').evaluateAll(
      cells => cells.every(cell => {
        const range = document.createRange()
        range.selectNodeContents(cell)
        return range.getClientRects().length === 1
      })
    ))
    if (width === 1120) {
      const row = await project.boundingBox()
      assert.ok(row.y + row.height <= footer.y)
    }
  }
  assert.deepEqual(errors, [])
})

test('display settings persist locally and reset without changing hosts', async t => {
  const { page, errors } = await desktop(t, 'windows', ubuntu)
  await page.keyboard.press('7')
  for (const [setting, label] of [
    ['Theme', 'Light'], ['Table Spacing', 'Compact'], ['Sidebar', 'Icons Only'], ['Host Panel', 'Icons Only'],
    ['Background', 'Solid'], ['Animations', 'Off'], ['Machines on Home', '3'],
  ]) await page.getByRole('combobox', { name: setting }).selectOption({ label })
  await page.reload()
  await page.locator('.shell.light.compact.railOnly.panelOnly.solid.still').waitFor()
  // The button in the title bar goes back to the dark theme that was in use.
  const theme = page.getByRole('combobox', { name: 'Theme' })
  await theme.selectOption({ label: 'Soft Dark' })
  await page.getByRole('button', { name: 'Use Light Theme' }).click()
  await page.reload()
  await page.getByRole('button', { name: 'Use Dark Theme' }).click()
  await page.locator('.shell.soft:not(.light)').waitFor()
  // With a solid background, the two dark themes are still different.
  const color = () => page.locator('article').evaluate(el => getComputedStyle(el).backgroundColor)
  const softer = await color()
  await theme.selectOption({ label: 'Dark', exact: true })
  assert.notEqual(await color(), softer)
  await theme.selectOption({ label: 'Soft Dark' })
  await page.keyboard.press('1')
  await page.evaluate(() => {
    window.reply.machines.push({ ...window.reply.machines[0], ref: 'four', label: 'Fourth' })
  })
  await page.getByRole('button', { name: 'Refresh' }).click()
  await page.getByText('3 of 4').waitFor()
  await page.locator('nav').getByRole('button', { name: 'Settings' }).click()
  // The question changes nothing until it is answered.
  const reset = page.getByRole('button', { name: 'Reset Display Settings' })
  const question = page.getByRole('alertdialog', { name: 'Reset Display Settings' })
  await reset.click()
  await question.getByRole('button', { name: 'Cancel' }).click()
  assert.ok(await reset.evaluate(el => document.activeElement === el))
  assert.notEqual(await page.locator('.shell').getAttribute('class'), 'shell')
  await reset.click()
  await question.getByRole('button', { name: 'Reset' }).click()
  assert.ok(await reset.isDisabled())
  await page.keyboard.press('1')
  await page.getByText('4 of 4').waitFor()
  assert.equal(await page.locator('.shell').getAttribute('class'), 'shell')
  assert.deepEqual(await page.evaluate(() => window.calls), [])
  assert.deepEqual(errors, [])
})

test('activity line follows pending reads and reduced motion', async t => {
  const { page, errors } = await desktop(t)
  await page.evaluate(() => {
    window.answers.Overview = () => new Promise(resolve => { window.finishRead = () => resolve(window.reply) })
  })
  await page.getByRole('button', { name: 'Refresh' }).click()
  await page.waitForFunction(() => typeof window.finishRead === 'function')
  const line = () => page.locator('.shell').evaluate(el => getComputedStyle(el, '::before').animationName)
  assert.equal(await line(), 'reading')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  assert.equal(await line(), 'none')
  await page.evaluate(() => window.finishRead())
  await page.locator('.shell.busy').waitFor({ state: 'detached' })
  assert.deepEqual(errors, [])
})

test('Tab focus stays distinct on colored controls, dialog buttons and rows', async t => {
  const { page, errors } = await desktop(t, 'windows', ubuntu)
  const button = name => page.getByRole('button', { name, exact: true })
  // Rows and the actions at the side are flush, so their ring is inside.
  async function tabTo(target, row = false, inside = row) {
    await page.keyboard.press('Tab')
    await target.and(page.locator(':focus-visible')).waitFor()
    const style = await target.evaluate((el, row) => {
      const s = getComputedStyle(row ? el.closest('tr') : el)
      return { outline: s.outlineColor, width: s.outlineWidth, offset: s.outlineOffset,
        background: s.backgroundColor, shadow: s.boxShadow, radius: s.borderRadius }
    }, row)
    assert.equal(style.radius, '0px')
    assert.equal(style.width, '2px')
    assert.notEqual(style.outline, style.background)
    assert.notEqual(style.shadow, 'none')
    assert.ok(!style.shadow.includes(style.outline))
    assert.ok(inside ? parseFloat(style.offset) < 0 : parseFloat(style.offset) > 0)
    return style.outline
  }

  const outlines = new Set()
  for (const theme of ['dark', 'light']) {
    if (theme === 'light') await button('Use Light Theme').click()
    await page.locator('article').focus()
    outlines.add(await tabTo(button('New Machine')))
    await page.keyboard.press('Enter')
    await page.getByLabel('Label', { exact: true }).fill('Focus test')
    await page.getByRole('combobox', { name: 'Start From' }).focus()
    await tabTo(button('Use Policy File'))
    await page.getByRole('combobox', { name: 'Access' }).focus()
    await tabTo(button('Review'))
    await button('Cancel').click()
    await page.locator('dialog').waitFor({ state: 'detached' })
    await button('Guest RAM').focus()
    await tabTo(button('Development'), true)
    await page.keyboard.press('Enter')
    await button('Close Details').and(page.locator(':focus')).waitFor()
    await tabTo(button('Open Terminal'), false, true)
    await tabTo(button('Copy Files'), false, true)
    await tabTo(button('Open Logs'), false, true)
    await tabTo(button('Stop'), false, true)
    await page.keyboard.press('Escape')
    await page.locator('dialog').waitFor({ state: 'detached' })
  }
  assert.equal(outlines.size, 2)
  await page.emulateMedia({ forcedColors: 'active' })
  await page.locator('article').focus()
  await page.keyboard.press('Tab')
  assert.equal(await button('New Machine').evaluate(el => getComputedStyle(el).outlineStyle), 'solid')
  assert.deepEqual(errors, [])
})

test('Windows title bar uses native controls outside the drag area', async t => {
  const { page, errors } = await desktop(t, 'windows', ubuntu)
  const button = name => page.getByRole('button', { name, exact: true })
  const drag = el => getComputedStyle(el).getPropertyValue('--wails-draggable').trim()
  await button('Maximize').waitFor()
  assert.equal(await page.locator('.brand span').evaluate(drag), 'drag')
  assert.equal(await page.locator('.connection').evaluate(drag), 'drag')
  for (const value of await page.locator('header button, header button svg path').evaluateAll(
    els => els.map(el => getComputedStyle(el).getPropertyValue('--wails-draggable').trim())
  )) assert.equal(value, 'no-drag')

  await button('Minimize').click()
  await button('Maximize').click()
  await button('Restore').click()
  await page.locator('.brand').dblclick()
  await button('Restore').waitFor()
  await button('Refresh').dblclick()
  await page.locator('.host-button').dispatchEvent('dblclick')
  await button('Close').click()
  assert.deepEqual(await page.evaluate(() => window.actions), ['minimize', 'maximize', 'restore', 'maximize', 'quit'])

  for (const [width, height] of [[740, 520], [1120, 760]]) {
    await page.setViewportSize({ width, height })
    const header = await page.locator('header').boundingBox()
    const footer = await page.locator('footer').boundingBox()
    assert.equal(header.x + header.y, 0)
    assert.equal(header.width, width)
    assert.equal(header.height, 40)
    assert.equal(footer.y + footer.height, height)
    assert.equal(footer.width, width)
    const close = await button('Close').boundingBox()
    assert.equal(close.x + close.width, width)
  }
  assert.deepEqual(errors, [])
})

test('screens have distinct backgrounds and accents, including with reduced motion', async t => {
  const { page, errors } = await desktop(t)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  const background = () => page.locator('.backdrop .shown').evaluate(el => getComputedStyle(el).background)
  const visible = () => page.locator('.backdrop div').evaluateAll(all => all.filter(el => getComputedStyle(el).visibility === 'visible').length)
  const backgrounds = new Set()
  for (const theme of ['dark', 'light']) {
    if (theme === 'light') await page.getByLabel('Use Light Theme').click()
    const accents = new Set()
    for (let i = 1; i <= 7; i++) {
      await page.keyboard.press(String(i))
      await page.locator(`nav [aria-current][aria-keyshortcuts="${i}"]`).waitFor()
      const now = await background()
      assert.match(now, /radial-gradient/)
      assert.doesNotMatch(now, /url\(/)
      backgrounds.add(now)
      assert.equal(await visible(), 1)
      accents.add(await page.locator('nav [aria-current]').evaluate(el => getComputedStyle(el).color))
      assert.equal(await page.evaluate(() => document.getAnimations().length), 0)
    }
    assert.equal(accents.size, 7)
  }
  assert.equal(backgrounds.size, 7)
  // With motion, the screens blend, and the last one wins.
  await page.keyboard.press('5')
  const access = await background()
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  for (const key of ['2', '4', '3', '1', '5']) await page.keyboard.press(key)
  await page.waitForFunction(() => !document.getAnimations().length)
  assert.equal(await background(), access)
  assert.equal(await visible(), 1)
  assert.deepEqual(errors, [])
})

test('create a machine, wait for SSH and open a terminal', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  const count = name => page.evaluate(name => window.calls.filter(c => c.startsWith(name)).length, name)
  await page.evaluate(() => {
    window.plan = {
      error: '', token: 'plan-1', label: 'My Box', name: 'my-box', image: 'debian', vcpus: 2, memory_mib: 2048, scratch_mib: 128, vault_mib: 6144,
      kernel: '', gpu_mode: 'none', egress: ['deb.debian.org port 443 (read-only)'], routes: [], listen: ['Port 22 from this host'],
      host_exec: false, credentials: ['Sent only to api.example.com'], unlisted: [], shortfall: [], warnings: ['There is no SSH key'],
    }
    window.answers.PreviewMachine = () => ({ ...window.plan, error: 'The label cannot be used' })
  })
  await button('New Machine').click()
  await page.getByLabel('Label', { exact: true }).fill('  My Box ')
  await page.keyboard.press('Enter')
  await dialog.getByText('The label cannot be used').waitFor()
  assert.equal(await page.getByLabel('Label', { exact: true }).inputValue(), '  My Box ')
  await page.evaluate(() => { window.answers.PreviewMachine = form => { window.sent = form; return window.plan } })
  await button('Review').click()
  await dialog.getByText('Kept when the machine stops').waitFor()
  for (const text of ['my-box', 'Sent only to api.example.com', 'There is no SSH key', 'Port 22 from this host']) await dialog.getByText(text, { exact: true }).waitFor()
  assert.deepEqual(await page.evaluate(() => window.sent), {
    ref: 'recipe-1', label: 'My Box', hostname: '', project: '', image: 'debian', vcpus: 2, memory_mib: 2048, vault_mib: 6144, scratch_mib: 128,
    internet: 'policy', sites: [], sources: false, host_ssh: true, gpu: 'policy',
  })
  assert.equal(await count('CreateMachine'), 0)

  // The host changed since the preview. The new proposal needs a new review.
  await page.evaluate(() => {
    const plan = { ...window.plan, token: 'plan-2', shortfall: ['Not enough memory'] }
    window.answers.CreateMachine = () => ({ status: 'changed', message: 'Review it again.', name: '', plan })
  })
  await button('Create and Start').click()
  await dialog.getByText('Not enough memory').waitFor()
  assert.ok(await button('Create and Start').isDisabled())
  assert.ok(await button('Save Stopped').isEnabled())
  await button('Back').click()
  await button('Review').click()

  await page.setViewportSize({ width: 740, height: 520 })
  const submit = await button('Create and Start').boundingBox()
  assert.ok(submit.y + submit.height <= 520)
  await page.evaluate(() => {
    window.answers.CreateMachine = () => new Promise(done => { window.finish = done })
    window.answers.CheckSSH = () => ({ ready: false, ended: false, detail: 'Not ready yet' })
  })
  await button('Create and Start').dblclick()
  assert.equal(await count('CreateMachine'), 2)
  await page.evaluate(() => {
    window.reply.machines.push({ ...window.reply.machines[0], ref: 'box-1', name: 'my-box', label: 'My Box' })
    window.finish({ status: 'done', message: 'My Box is running.', name: 'my-box', plan: null })
  })
  await dialog.getByText('My Box is running.').waitFor()
  await dialog.getByText('Not ready yet').waitFor()
  await button('Cancel SSH Check').click()
  const checks = await count('CheckSSH box-1')
  await page.evaluate(() => { window.answers.CheckSSH = () => ({ ready: true, ended: false, detail: '' }) })
  await button('Check SSH').click()
  await dialog.getByText('SSH responded').waitFor()
  assert.equal(await count('CheckSSH box-1'), checks + 1)
  await button('Open Terminal').click()
  await page.evaluate(() => { window.answers.OpenTerminal = () => ({ error: 'The terminal did not open.', command: 'scuro ssh @my-box' }) })
  await button('Open Terminal').click()
  await dialog.getByRole('alert').getByText('scuro ssh @my-box').waitFor()
  assert.equal(await count('StopMachine'), 0)
  assert.deepEqual(errors, [])
})

test('a result that is not confirmed never repeats a request', async t => {
  const { page, errors } = await desktop(t, 'windows', ubuntu)
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  await page.evaluate(() => {
    window.answers.StopMachine = () => new Promise((_, lost) => { window.lose = lost })
    window.answers.StartMachine = () => {
      window.reply.machines[2] = { ...window.reply.machines[2], ref: 'web-1', state: 'running', actions: ['terminal', 'stop'] }
      return { status: 'done', message: 'Web Server is running.', name: 'web', plan: null }
    }
  })
  const footer = page.locator('footer')
  const resting = await footer.boundingBox()
  await button('Development').click()
  await button('Stop').click()
  await button('Cancel').click()
  assert.ok(!await page.evaluate(() => window.calls.some(c => c.startsWith('Stop'))))
  await button('Stop').click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Stop' }).click()
  await dialog.getByText('Stopping Development…').waitFor()
  assert.ok(await button('Stop').isDisabled())
  await page.keyboard.press('Escape')
  await page.getByRole('region', { name: 'Notifications' }).getByText('Stopping Development…').waitFor()
  assert.ok(await page.locator('.host-button').isDisabled())
  await page.evaluate(() => window.lose(new Error()))
  await page.getByRole('region', { name: 'Notifications' }).getByText(/not confirmed/).waitFor()
  assert.ok(await page.locator('.host-button').isEnabled())
  assert.deepEqual(await footer.boundingBox(), resting)
  assert.equal(await page.evaluate(() => window.calls.filter(c => c.startsWith('Stop')).length), 1)

  await button('Web Server').click()
  await button('Start').click()
  await dialog.getByText('Web Server is running.').waitFor()
  await dialog.getByText('SSH responded').waitFor()
  assert.equal(await dialog.getByText('was replaced outside').count(), 0)
  // Another boot replaces it outside Desktop. Then it disappears.
  await page.evaluate(() => {
    let first = true
    window.answers.MachineDetails = () => {
      if (!first) return window.details
      first = false
      window.reply.machines[0].ref = 'dev-2'
      return { error: { kind: 'gone', message: 'Restarted' } }
    }
  })
  await page.keyboard.press('Escape')
  await button('Development').click()
  await dialog.getByText('was replaced outside Desktop').waitFor()
  await dialog.getByText('+ egress to example.com:443').waitFor()
  await page.keyboard.press('Escape')
  await page.evaluate(() => {
    window.answers.MachineDetails = () => {
      window.reply.machines.shift()
      return { error: { kind: 'gone', message: 'Gone' } }
    }
  })
  await button('Development').click()
  await page.getByText('Development is no longer listed on this host.').waitFor()
  assert.equal(await dialog.count(), 0)
  assert.deepEqual(errors, [])
})

test('a change of host discards everything from the previous one', async t => {
  const { page, errors } = await desktop(t, 'windows', ubuntu)
  const button = name => page.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    window.first = structuredClone(window.reply)
    window.answers.Overview = () => new Promise(done => { window.late = done })
  })
  await button('Refresh').click()
  await page.locator('.host-button').click()
  await page.evaluate(() => {
    window.answers.SelectTarget = () => new Promise(done => { window.selected = done })
  })
  await button('Test Distribution').click()
  await page.getByText('Reading machines and host checks…').waitFor()
  assert.equal(await page.getByText('Development').count(), 0)
  await page.evaluate(() => {
    const target = { kind: 'wsl', distribution: 'Test Distribution', user: 'other', uid: 1001, name: '', address: '', port: 0, fingerprint: '' }
    window.answers.Overview = () => ({ ...window.first, target, machines: ['Second Host', 'B', 'C', 'D', 'E'].map(label => ({ ...window.first.machines[0], name: 'n-' + label.toLowerCase(), ref: label, label })) })
    window.selected({ target, error: null, notice: 'This choice is not saved.' })
  })
  await button('Second Host').waitFor()
  const notices = page.getByRole('region', { name: 'Notifications' })
  await notices.getByText('This choice is not saved.').waitFor()
  await page.setViewportSize({ width: 740, height: 520 })
  const top = await notices.boundingBox()
  await page.locator('article').evaluate(el => { el.scrollTop = el.scrollHeight })
  assert.ok(await page.locator('article').evaluate(el => el.scrollTop > 0))
  assert.deepEqual(await notices.boundingBox(), top)
  await page.keyboard.press('7')
  await notices.getByText('This choice is not saved.').waitFor()
  await notices.getByRole('button', { name: 'Dismiss' }).click()
  await notices.getByText('No notifications').waitFor()
  await page.keyboard.press('1')
  await page.evaluate(() => window.late(window.first))
  await page.evaluate(() => new Promise(requestAnimationFrame))
  assert.equal(await page.getByText('Development').count(), 0)
  assert.match(await page.locator('.host-button').innerText(), /Test Distribution · other/)

  await page.evaluate(() => {
    const targetError = { kind: 'choose', message: 'The selected WSL distribution is no longer available.' }
    window.answers.SelectTarget = () => ({ target: null, error: targetError, notice: '' })
    window.answers.Overview = () => ({ stale: false, target: null, targetError, version: '', machines: null, doctor: null, inventory: null, machineError: '', hostError: '', inventoryError: '' })
  })
  await page.locator('.host-button').click()
  await button('Use WSL Default').click()
  await page.getByRole('alert').getByText('no longer available').waitFor()
  assert.equal(await page.getByText('no longer available').count(), 1)
  await page.getByRole('alert').getByRole('button', { name: 'Change Host' }).click()
  await page.getByRole('dialog').waitFor()
  assert.deepEqual(errors, [])
})

test('a long notice stays on one line and shows in full under the pointer', async t => {
  const { page, errors } = await desktop(t, 'windows', ubuntu)
  await page.setViewportSize({ width: 740, height: 520 })
  const resting = await page.locator('footer').boundingBox()
  await page.evaluate(() => {
    window.answers.SelectTarget = () => ({ notice: 'This choice is not saved. ' + 'x'.repeat(1200) })
  })
  await page.locator('.host-button').click()
  await page.getByRole('button', { name: 'Test Distribution' }).click()
  const notices = page.getByRole('region', { name: 'Notifications' })
  await notices.getByText(/This choice is not saved/).waitFor()
  assert.deepEqual(await page.locator('footer').boundingBox(), resting)
  assert.ok(await page.locator('footer, .messages').evaluateAll(els => els.every(el => el.scrollWidth <= el.clientWidth)))
  const whole = notices.locator('.whole')
  assert.equal(await whole.count(), 0)
  await notices.locator('p').hover()
  assert.match(await whole.innerText(), /^This choice is not saved\. x{1200}$/)
  const box = await whole.boundingBox()
  assert.ok(box.x >= 0 && box.x + box.width <= 740 && box.y >= 0 && box.y + box.height <= resting.y + 4)
  assert.deepEqual(await page.locator('footer').boundingBox(), resting)
  await whole.hover() // the text can be read and selected
  assert.equal(await whole.count(), 1)
  await page.keyboard.press('Escape')
  assert.equal(await whole.count(), 0)
  await notices.locator('p').hover()
  await page.mouse.move(300, 100)
  assert.equal(await whole.count(), 0)
  await notices.getByRole('button', { name: 'Dismiss' }).click()
  await notices.getByText('No notifications').waitFor()
  assert.deepEqual(errors, [])
})

const webPolicy = {
  error: '', cancelled: false, ref: 'file-2', file: '/home/dev/web.json', valid: true, problems: [], name: 'web',
  vcpus: 2, memory_mib: 1024, scratch_mib: 0, vault_mib: 6144, gpu_mode: 'none', volumes: [], egress: ['<b>example.com</b> port 443'],
  routes: ['db port 5432'], listen: [], local_ports: [], host_exec: true, credentials: [], limits: ['Connections: 20 per second, bursts of 40'],
  image_rules: ['Signed image required'], required: ['Boot TPM'], turned_off: ['Vault seal'], unlisted: ['network.future'],
}

test('review a policy, compare it with a machine and apply it', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  const count = name => page.evaluate(name => window.calls.filter(c => c.startsWith(name)).length, name)
  await page.evaluate(doc => {
    window.answers.ReviewPolicy = ref => ref === 'file-2' ? doc
      : { error: '', ref: '', file: '/home/dev/sandbox.json', valid: false, problems: ['image: is required', 'name: is required'], name: '' }
    window.answers.ComparePolicy = () => new Promise(done => { window.compared = done })
    window.answers.OpenApply = () => ({ error: '', command: '' })
  }, webPolicy)
  await page.keyboard.press('5')
  await button('Policies').click()
  await button('sandbox').click()
  await dialog.getByText('image: is required').waitFor()
  assert.equal(await dialog.getByRole('combobox').count(), 0)
  await page.keyboard.press('Escape')

  // A search must not change which file a row opens.
  await page.getByRole('searchbox').fill('web')
  await button('web').click()
  for (const text of ['<b>example.com</b> port 443', 'Vault seal', 'network.future', '/home/dev/web.json']) await dialog.getByText(text, { exact: true }).waitFor()
  assert.ok(await button('Compare').isDisabled())
  await dialog.getByRole('combobox').selectOption({ label: 'Development (dev)' })
  await button('Compare').click()
  // A late answer for another machine is dropped.
  await page.evaluate(() => { window.late = window.compared })
  await dialog.getByRole('combobox').selectOption({ label: 'Web Server (web)' })
  await page.evaluate(() => window.late({ error: '', live: true, now: [{ kind: 'added', text: 'late' }], next: [], unclear: false }))
  assert.equal(await dialog.getByText('late').count(), 0)
  await button('Compare').click()
  await page.evaluate(() => window.compared({ error: '', live: false, now: [], next: [{ kind: 'removed', text: 'route to db:5432' }], unclear: false }))
  await dialog.getByText('route to db:5432').waitFor()
  assert.equal(await dialog.getByText('Changes Now').count(), 0)
  assert.equal(await dialog.getByText('Scuro uses a copy').count(), 0)

  await dialog.getByRole('combobox').selectOption({ label: 'Development (dev)' })
  await button('Compare').click()
  await page.evaluate(() => window.compared({
    error: '', live: true, unclear: false,
    now: [{ kind: 'added', text: 'egress to example.com:443' }, { kind: 'changed', text: 'host commands on' }], next: [{ kind: 'added', text: 'route to api:80' }],
  }))
  await dialog.getByText('Changes Now').waitFor()
  await dialog.getByText(/Scuro uses a copy for dev/).waitFor()
  assert.equal(await count('OpenApply'), 0)
  await button('Apply in Terminal').click()
  await dialog.getByText(/The terminal opened/).waitFor()
  assert.equal(await count('OpenApply file-2 dev-1'), 1)
  await button('Compare Again').click()
  await page.evaluate(() => window.compared({ error: '', live: true, now: [], next: [], unclear: false }))
  await dialog.getByText(/already uses these rules/).waitFor()
  assert.equal(await button('Apply in Terminal').count(), 0)
  await button('Compare Again').click()
  await page.evaluate(() => window.compared({ error: 'resources changed. Stop and start dev' }))
  await dialog.getByText('resources changed. Stop and start dev').waitFor()

  // A review with a token is applied here. A newer state needs a new review.
  const review = { error: '', token: 't-1', live: true, unclear: false, only_removes: true, now: [{ kind: 'removed', text: 'route to db:5432' }], next: [] }
  await button('Compare Again').click()
  await page.evaluate(r => window.compared(r), review)
  await dialog.getByText('These changes only remove access.').waitFor()
  assert.equal(await button('Apply in Terminal').count(), 0)
  await page.evaluate(r => {
    window.answers.ApplyPolicy = () => ({ status: 'changed', message: 'Review the changes again.', name: 'dev', comparison: { ...r, token: 't-2', only_removes: false, now: [{ kind: 'added', text: 'route to api:80' }] } })
  }, review)
  await button('Apply Now').click()
  await dialog.getByText('Review the changes again.').waitFor()
  await dialog.getByText('route to api:80').waitFor()
  await page.evaluate(() => { window.answers.ApplyPolicy = () => new Promise(done => { window.finish = done }) })
  await button('Apply Now').dblclick()
  await dialog.getByText('Applying the policy to Development…').waitFor()
  assert.ok(await dialog.getByRole('combobox').isDisabled())
  await page.evaluate(() => window.finish({ status: 'partial', message: 'The rules are active, but Scuro could not save them.', name: 'dev', comparison: null }))
  await dialog.getByRole('alert').getByText('could not save them').waitFor()
  assert.equal(await count('ApplyPolicy t-1'), 1)
  assert.equal(await count('ApplyPolicy t-2'), 1)
  assert.equal(await button('Apply Now').count(), 0)
  await page.keyboard.press('Escape')

  // A cancelled file dialog leaves the screen as it was.
  await page.evaluate(doc => {
    window.answers.CheckPolicyFile = () => ({ cancelled: true })
    window.picked = { ...doc, ref: 'file-3', name: 'picked' }
  }, webPolicy)
  await button('Check Policy File').click()
  assert.equal(await dialog.count(), 0)
  await page.evaluate(() => { window.answers.CheckPolicyFile = () => window.picked })
  await button('Check Policy File').click()
  await dialog.getByText('Policy picked').waitFor()
  await dialog.getByRole('combobox').selectOption({ label: 'Web Server (web)' })
  await button('Compare').click()
  assert.equal(await count('ComparePolicy file-3 web-0'), 1)
  await page.setViewportSize({ width: 740, height: 520 })
  assert.ok(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth))
  assert.deepEqual(errors, [])
})

test('remove a stopped machine after a review', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const review = page.getByRole('alertdialog')
  const count = name => page.evaluate(name => window.calls.filter(c => c.startsWith(name)).length, name)
  await page.evaluate(() => {
    window.review = { error: '', token: 'r-1', label: 'Web Server', name: 'web', projects: ['work'], issues: [], vault_mib: 6144, disk_bytes: 0, rules: ['dev → web:443'], unknown: ['disks'] }
    window.answers.PreviewRemove = () => ({ ...window.review, error: 'web was replaced.' })
    window.answers.RemoveMachine = () => ({
      status: 'changed', message: 'The review is out of date, because the storage, the rules or the projects changed. Review the removal again.', name: 'web', plan: null,
      removal: { ...window.review, token: 'r-2', vault_mib: 0, unknown: [] },
    })
  })
  await button('Development').click()
  await button('Stop').waitFor()
  assert.ok(await button('Remove Machine').isDisabled())
  await page.keyboard.press('Escape')
  await button('Web Server').click()
  await button('Remove Machine').click()
  await page.getByText('web was replaced.').waitFor()
  assert.equal(await review.count(), 0)
  await page.evaluate(() => { window.answers.PreviewRemove = () => window.review })
  await button('Remove Machine').click()
  for (const text of ['6 GiB', 'work', 'dev → web:443', 'Save Policy']) await review.getByText(text, { exact: true }).waitFor()
  await review.getByText(/Unknown/).waitFor()
  await review.getByRole('button', { name: 'Cancel' }).click()
  assert.equal(await review.count(), 0)
  assert.equal(await count('RemoveMachine'), 0)

  await button('Remove Machine').click()
  await review.getByRole('button', { name: 'Remove Machine' }).click()
  await page.getByText(/The review is out of date/).waitFor()
  await review.waitFor()
  assert.equal(await review.getByText('6 GiB').count(), 0)
  await page.evaluate(() => {
    window.answers.RemoveMachine = () => {
      window.reply.machines.pop()
      return { status: 'done', message: 'Web Server was removed. Its vault stays on the host.', name: '', plan: null, removal: null }
    }
  })
  await review.getByRole('button', { name: 'Remove Machine' }).dblclick()
  await page.getByRole('region', { name: 'Notifications' }).getByText('Its vault stays on the host.').waitFor()
  assert.equal(await count('RemoveMachine r-2'), 1)
  assert.equal(await page.getByRole('dialog').count(), 0)
  assert.equal(await page.getByText('no longer listed').count(), 0)
  assert.deepEqual(errors, [])
})

test('inspect and delete a vault and a disk after a review', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.locator('dialog')
  const review = page.getByRole('alertdialog')
  const calls = name => page.evaluate(name => window.calls.filter(c => c.startsWith(name)), name)
  await page.evaluate(() => {
    window.reply.inventory.vaults.push(
      { ref: 'vault-2', keep: '', name: 'web', mib: 6144, mode: 'sealed', in_use: false, busy: false, owner_uid: 1000, error: '' },
      { ref: '', keep: 'Desktop cannot identify this vault.', name: '', mib: 0, mode: '', in_use: false, busy: false, owner_uid: -1, error: 'Some records cannot be read' })
    window.reply.inventory.disks = [
      { ref: 'disk-1', keep: '', name: 'box', image: 'imported', bytes: 5 * 1048576, in_use: false, unreadable: false, ephemeral: false, created: 1700000000, owner_uid: 1000 },
      { ref: 'disk-2', keep: 'Scuro cannot read the record of this disk.', name: 'old', image: '', bytes: 0, in_use: false, unreadable: true, ephemeral: false, created: 0, owner_uid: 0 }]
    window.deletion = { error: '', token: 'd-1', kind: 'vault', name: 'web', mib: 6144, bytes: 0, sealed: true, image: '', machine: '<b>Web</b>', use: 'yes' }
    window.answers.PreviewDelete = () => ({ ...window.deletion, error: 'web is running now.' })
    window.answers.DeleteStorage = () => ({ status: 'changed', message: 'Review it again.', deletion: { ...window.deletion, token: 'd-2', machine: '', use: '' } })
  })
  await button('Refresh').click()
  await page.keyboard.press('4')
  await button('Vaults').click()
  await page.getByText('Some records cannot be read').waitFor()
  assert.equal(await page.locator('tbody .name').count(), 2)

  // Attached storage has no action. Its machine is one step away.
  await button('dev').click()
  await dialog.getByText(/Stop the machine first/).waitFor()
  assert.equal(await button('Delete Vault').count(), 0)
  await dialog.getByRole('button', { name: 'Development' }).click()
  await dialog.getByText('Hostname').waitFor()
  await button('Back to Vault of dev').click()
  await dialog.getByText(/Stop the machine first/).waitFor()
  await page.keyboard.press('Escape')

  await button('web').click()
  await button('Delete Vault').click()
  await dialog.getByText('web is running now.').waitFor()
  assert.equal(await review.count(), 0)
  await page.evaluate(() => { window.answers.PreviewDelete = () => window.deletion })
  await button('Delete Vault').click()
  await review.getByText('<b>Web</b> uses this vault.').waitFor()
  await review.getByText(/and its key/).waitFor()
  await review.getByRole('button', { name: 'Cancel' }).click()
  assert.equal(await review.count(), 0)
  assert.deepEqual(await calls('DeleteStorage'), [])

  await button('Delete Vault').click()
  await review.getByRole('button', { name: 'Delete Vault' }).click()
  await dialog.getByText('Review it again.').waitFor()
  await review.getByText('This account has no machine with the hostname web.').waitFor()
  await page.evaluate(() => {
    window.answers.DeleteStorage = () => new Promise(done => { window.finish = done })
  })
  await review.getByRole('button', { name: 'Delete Vault' }).dblclick()
  await dialog.getByText('Deleting the vault of web…').waitFor()
  assert.ok(await button('Delete Vault').isDisabled())
  await page.evaluate(() => {
    window.reply.inventory.vaults.splice(1, 1)
    window.finish({ status: 'done', message: 'The vault of web was deleted.' })
  })
  await page.getByRole('region', { name: 'Notifications' }).getByText('The vault of web was deleted.').waitFor()
  assert.deepEqual(await calls('DeleteStorage'), ['DeleteStorage d-1', 'DeleteStorage d-2'])
  assert.equal(await page.getByRole('dialog').count(), 0)
  assert.equal(await page.getByText('no longer listed').count(), 0)

  await button('Disks').click()
  await button('old').click()
  await dialog.getByText(/cannot read the record/).waitFor()
  assert.equal(await button('Delete Disk').count(), 0)
  await page.keyboard.press('Escape')
  await page.evaluate(() => {
    window.answers.PreviewDelete = () => ({ ...window.deletion, token: 'd-3', kind: 'disk', name: 'box', mib: 0, bytes: 5 * 1048576, machine: '', use: '' })
    window.answers.DeleteStorage = () => ({ status: 'rejected', message: 'Nothing was deleted. Busy.' })
  })
  await button('box').click()
  await button('Delete Disk').click()
  await review.getByText(/5 MiB/).waitFor()
  await review.getByRole('button', { name: 'Delete Disk' }).click()
  await dialog.getByText('Nothing was deleted. Busy.').waitFor()
  assert.equal(await review.count(), 0)
  await page.keyboard.press('Escape')

  // Another disk took its place in the CLI.
  await button('box').click()
  await page.evaluate(() => {
    window.answers.PreviewDelete = () => ({ error: 'Another disk replaced the disk of box.' })
    window.reply.inventory.disks[0].ref = 'disk-3'
  })
  await button('Delete Disk').click()
  await dialog.getByText('Another disk replaced the disk of box.').waitFor()
  assert.deepEqual(errors, [])
})

test('inspect and delete an image after a review', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.locator('dialog')
  const review = page.getByRole('alertdialog')
  await page.evaluate(() => {
    for (const m of window.reply.machines) m.image = 'debian'
    window.reply.inventory.images.push(
      { ref: 'image-2', keep: '', name: 'old_1.0', tier: 'native', release: 7, error: 'The kernel signature is not valid', owner: 'dev', stored_bytes: 5 * 1048576 },
      { ref: '', keep: 'Desktop cannot identify this image.', name: '', tier: '', release: 0, error: 'Unreadable', owner: '', stored_bytes: 0 })
    window.deletion = { error: '', token: 'd-1', kind: 'image', name: 'old_1.0', bytes: 5 * 1048576, vaults: ['<b>lab</b>', 'web'], disks: [], imported: false }
    window.answers.PreviewDelete = () => window.deletion
    window.answers.DeleteStorage = () => ({ status: 'changed', message: 'Review it again.', deletion: { ...window.deletion, token: 'd-2', vaults: [], disks: ['box'], imported: true } })
  })
  await button('Refresh').click()
  await page.keyboard.press('4')
  await page.getByRole('cell', { name: '300 MiB' }).waitFor()
  assert.equal(await page.locator('tbody .name').count(), 2)

  // Its machines are one step away. While they use it, there is no action.
  await button('debian').click()
  await dialog.getByText(/Remove them first/).waitFor()
  assert.equal(await button('Delete Image').count(), 0)
  assert.equal(await dialog.locator('dd .text-button').count(), 3)
  await dialog.getByRole('button', { name: 'Research' }).click()
  await dialog.getByText('Hostname').waitFor()
  await button('Back to Image debian').click()
  await dialog.getByText(/Remove them first/).waitFor()
  await page.keyboard.press('Escape')

  await button('old_1.0').click()
  await dialog.getByText('The kernel signature is not valid').waitFor()
  await dialog.getByText('None use this image').waitFor()
  await button('Delete Image').click()
  await review.getByText('Delete the image old_1.0?').waitFor()
  await review.getByText('These vaults last started with the image: <b>lab</b>, web.').waitFor()
  await review.getByText(/5 MiB.*build or install it/).waitFor()
  assert.equal(await review.getByText(/hostname|disks/).count(), 0)
  await review.getByRole('button', { name: 'Delete Image' }).click()
  await dialog.getByText('Review it again.').waitFor()
  await review.getByText('This disk is a copy of the image: box.').waitFor()
  await review.getByText(/import the original disk/).waitFor()
  await page.evaluate(() => {
    window.answers.DeleteStorage = () => new Promise(done => { window.finish = done })
  })
  await review.getByRole('button', { name: 'Delete Image' }).dblclick()
  await dialog.getByText('Deleting the image old_1.0…').waitFor()
  await page.evaluate(() => {
    window.reply.inventory.images.splice(1, 1)
    window.finish({ status: 'done', message: 'The image old_1.0 was deleted.' })
  })
  await page.getByRole('region', { name: 'Notifications' }).getByText('The image old_1.0 was deleted.').waitFor()
  assert.deepEqual(await page.evaluate(() => window.calls.filter(c => c.startsWith('DeleteStorage'))), ['DeleteStorage d-1', 'DeleteStorage d-2'])
  assert.equal(await page.getByRole('dialog').count(), 0)
  assert.equal(await page.getByText('no longer listed').count(), 0)
  assert.deepEqual(errors, [])
})

test('projects keep the reason for each result', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  const panel = page.locator('.projects')
  await panel.getByText('No projects for this account').waitFor()
  await page.evaluate(() => {
    const vm = (name, problem = '') => ({ name, kind: 'vm', file: '', problem })
    const route = (from, to, listed, found, result, note = '') => ({ check: 'route', from, to, port: 5432, listed, found, result, note })
    const project = (name, status, more) => ({ ref: name, name, status, reason: '', problem: '', members: [vm('dev')], routes: 1, checks: [], ...more })
    window.reply.projects = {
      issues: [],
      list: [
        project('calm', 'Pass', { checks: [route('dev', 'web', true, 'Agreed', 'Pass')] }),
        project('partial', 'Incomplete', { reason: 'policy_unreadable', members: [vm('dev'), vm('db', '<b>Not available</b>')], checks: [route('dev', 'db', true, 'Unknown', 'Incomplete')] }),
        project('blank', 'Incomplete', { reason: 'no_members', members: [], routes: 0 }),
        project('broken', 'Invalid', { problem: 'version: must be 1', members: [], routes: 0 }),
        project('moving', 'Incomplete', { reason: 'policies_changing' }),
        project('stack', 'Fail', { members: [vm('dev'), vm('gone'), { name: 'web', kind: 'file', file: 'policies/web.json', problem: '' }], checks: [
          route('dev', 'web', true, 'Blocked', 'Fail', 'web does not serve port 5432'), route('web', 'dev', false, 'Agreed', 'Fail'),
          { check: 'host_exec', from: 'host', to: 'dev', port: 0, listed: true, found: 'Off', result: 'Fail', note: '' }] }),
      ],
    }
  })
  await button('Refresh').click()
  const rows = panel.locator('tbody tr')
  await rows.first().waitFor()
  assert.match(await rows.first().innerText(), /stack[^]*Fail[^]*3 of 3 rules failed/i)
  assert.equal(await panel.getByText('calm').count(), 0)
  await button('Show All 6 Projects').click()
  assert.match(await rows.last().innerText(), /calm[^]*Pass[^]*1 rule passed/i)
  for (const text of ['A policy cannot be read', 'No members', 'version: must be 1', 'The policies changed during the check']) await panel.getByText(text).waitFor()

  // Only a VM that is listed leads to its details.
  await button('stack').click()
  for (const text of ['web does not serve port 5432', 'The project does not list this route.', 'policies/web.json', 'Not listed']) await dialog.getByText(text, { exact: true }).waitFor()
  await dialog.getByText('but the policy does not allow them').waitFor()
  assert.equal(await dialog.locator('.name').count(), 1)
  await button('Development').last().click()
  await dialog.getByText('Hostname').waitFor()
  await button('Close Details').click()

  await button('partial').click()
  await dialog.getByText('did not check all rules').waitFor()
  await dialog.getByText('<b>Not available</b>').waitFor()
  assert.equal(await dialog.locator('.state.ok').count(), 0)
  await page.keyboard.press('Escape')
  await button('broken').click()
  await dialog.getByText('Scuro cannot read this project').waitFor()
  await page.keyboard.press('Escape')
  await button('moving').click()
  await dialog.getByText('so there are no results').waitFor()
  await page.keyboard.press('Escape')

  // A list with issues is not complete. A failed read does not hide the machines.
  await page.evaluate(() => { window.reply.projects = { list: [], issues: ['Only the first 200 projects were read'] } })
  await button('Refresh').click()
  await panel.getByText('Only the first 200 projects were read').waitFor()
  assert.equal(await panel.getByText('No projects').count(), 0)
  await page.evaluate(() => { window.reply.projects = null; window.reply.projectError = 'Unknown command' })
  await button('Refresh').click()
  await panel.getByText('Unknown command').waitFor()
  await button('Development').waitFor()
  await page.setViewportSize({ width: 740, height: 520 })
  assert.ok(await page.evaluate(() => document.querySelector('article').scrollWidth <= document.querySelector('article').clientWidth))
  assert.deepEqual(errors, [])
})

test('a blocked route has one explanation and leads to the right policy', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  const note = 'web does not allow dev', fix = 'Add "dev" to the "from" list of port 80 in <b>network.listen</b>'
  await page.evaluate(({ note, fix }) => {
    const route = (from, to, port, status, note = '', more = {}) => ({ from, to, port, status, note, fix: '', fix_vm: '', unavailable: '', ...more })
    window.reply.inventory.routes = [
      route('dev', 'web', 80, 'Blocked', note, { fix, fix_vm: 'web' }),
      route('dev', 'research', 22, 'Blocked', 'End-to-end encryption differs', { fix: 'Remove network.end_to_end', fix_vm: 'research' }),
      route('dev', 'gone', 5432, 'Unavailable', 'Destination unavailable', { unavailable: 'to' }),
      route('dev', 'api.lab', 443, 'Remote', 'Remote policy and availability are not verified'),
      route('host', 'dev', 22, 'Allowed'),
    ]
    window.reply.projects.list = [{ ref: 'p', name: 'stack', status: 'Fail', reason: '', problem: '', routes: 1,
      members: ['dev', 'web'].map(name => ({ name, kind: 'vm', file: '', problem: '' })),
      checks: [{ check: 'route', from: 'dev', to: 'web', port: 80, listed: true, found: 'Blocked', result: 'Fail', note: 'web allows api, not dev' }] }]
    window.answers.EditPolicy = () => ({ error: '', token: 'd-1', label: 'Web Server', name: 'web', read_only: '', live: false, saved_differs: false,
      vcpus: 2, memory_mib: 1024, host_exec: false, egress: [], routes: [], listen: ['Port 80 from api'], unlisted: [] })
  }, { note, fix })
  await button('Refresh').click()

  // The project uses the words of the report and leads to the route.
  await button('stack').click()
  await dialog.getByText(note).waitFor()
  assert.equal(await dialog.getByText('web allows api').count(), 0)
  await button('dev to web on port 80').click()
  await dialog.getByRole('heading', { name: 'dev to web' }).waitFor()
  await dialog.getByText(note).waitFor()
  await dialog.getByText(fix, { exact: true }).waitFor()
  await button('Close').click()

  await page.getByRole('navigation').getByRole('button', { name: 'Network' }).click()
  const table = page.locator('.table-scroll')
  await table.getByText(note).waitFor()
  await button('Show Diagram').click()
  const diagram = page.getByRole('group', { name: 'Diagram of the routes' })
  await diagram.getByText(note).waitFor()
  assert.equal(await diagram.locator('path').count(), 5)
  await diagram.getByText('This Host', { exact: true }).waitFor()
  await page.getByRole('searchbox').fill('gone')
  assert.equal(await diagram.locator('path').count(), 1)
  await page.getByRole('searchbox').fill('')

  // Unavailable and remote ends have no reason and no change to make.
  await diagram.getByRole('button', { name: /Port 5432/ }).click()
  await dialog.getByText('does not say why gone is unavailable').waitFor()
  assert.equal(await dialog.getByText('Suggested Change').count(), 0)
  assert.equal(await button('gone').count(), 0)
  await page.keyboard.press('Escape')
  await button('dev to api.lab on port 443').click()
  await dialog.getByText('checked only the policy on this host').waitFor()
  await page.keyboard.press('Escape')
  await button('This Host to dev on port 22').click()
  await dialog.getByText('has not tested the connection').waitFor()
  await page.keyboard.press('Escape')
  // Desktop cannot edit this policy now, so there is no button for it.
  await button('dev to research on port 22').click()
  await dialog.getByText('Desktop cannot edit this policy').waitFor()
  assert.equal(await dialog.getByRole('button', { name: /Edit Policy/ }).count(), 0)
  await page.keyboard.press('Escape')

  await button('dev to web on port 80').click()
  await button('Edit Policy of Web Server').click()
  await dialog.getByText('Port 80 from api').waitFor()
  await dialog.getByText(fix, { exact: true }).waitFor()
  assert.ok(await button('Review Changes').isDisabled())
  assert.ok((await page.evaluate(() => window.calls)).includes('EditPolicy web-0'))
  await button('Cancel').click()
  await dialog.getByText('Hostname').waitFor()
  await button('Close Details').click()
  // The next visit to the machine is an ordinary one.
  await page.getByRole('navigation').getByRole('button', { name: 'Home' }).click()
  await button('Web Server').click()
  await dialog.getByText('Hostname').waitFor()
  await page.keyboard.press('Escape')

  await page.getByRole('navigation').getByRole('button', { name: 'Network' }).click()
  await page.setViewportSize({ width: 740, height: 520 })
  assert.ok(await page.evaluate(() => document.querySelector('article').scrollWidth <= document.querySelector('article').clientWidth))
  assert.deepEqual(errors, [])
})

test('edit the policy of a machine, review it and apply it', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  const field = (group, name) => dialog.getByRole('group', { name: group, exact: true }).getByLabel(name, { exact: true })
  const count = name => page.evaluate(name => window.calls.filter(c => c.startsWith(name)).length, name)
  await page.evaluate(() => {
    window.draft = {
      error: '', token: 'd-1', label: 'Development', name: 'dev', read_only: '', live: true, saved_differs: true, vcpus: 4, memory_mib: 8192, host_exec: false,
      egress: ['<b>a.example.com</b> port 443', 'b.example.com port 443'], routes: ['db port 5432'], listen: ['Port 22 from this host'], unlisted: ['network.future'],
    }
    window.answers.EditPolicy = () => ({ ...window.draft, error: 'Only the owner can edit the policy of a saved machine.' })
    window.answers.ReviewEdit = (token, edits) => { window.sent = { token, edits }; return window.review }
    window.review = { error: 'Scuro cannot use these settings.', problems: ['network.egress[1].host: is too broad'] }
  })
  await button('Development').click()
  await button('Edit Policy').click()
  await dialog.getByText(/Only the owner/).waitFor()
  await page.evaluate(() => { window.answers.EditPolicy = () => ({ ...window.draft, read_only: 'This policy has a format that Desktop does not know.' }) })
  await button('Try Again').click()
  await dialog.getByText(/has a format/).waitFor()
  assert.equal(await button('Review Changes').count(), 0)
  await button('Back').click()
  await page.evaluate(() => { window.answers.EditPolicy = () => window.draft })
  await button('Edit Policy').click()
  await dialog.getByText('<b>a.example.com</b> port 443').waitFor()
  await dialog.getByText(/network\.future/).waitFor()
  await dialog.getByText(/replaces the saved policy/).waitFor()
  assert.equal(await dialog.getByLabel('CPUs').count(), 0)
  assert.ok(await button('Review Changes').isDisabled())

  // An older Scuro refuses full access to any site.
  assert.ok(await button('Allow Any Website, Full Access').isDisabled())
  await dialog.getByText(/requires Scuro v0.1.0-alpha.2/).waitFor()
  await button('Back').or(button('Cancel')).first().click()
  await page.evaluate(() => { window.draft.can_full_internet = true })
  await button('Edit Policy').click()
  await button('Allow Any Website, Full Access').click()
  await dialog.getByText(/send data to any site/).waitFor()
  assert.ok(await button('Allow Any Website, Full Access').isDisabled())
  await button('Remove Any public site port 22, 80, 443').click()
  assert.equal(await dialog.getByText(/send data to any site/).count(), 0)

  await button('Remove b.example.com port 443').click()
  await button('Remove db port 5432').click()
  await button('Keep db port 5432').click()
  await field('Internet', 'Site or Address Range').fill('10.0.0.0/8')
  assert.ok(await dialog.getByRole('combobox').isDisabled())
  await button('Add Site').click()
  await field('Accepts', 'Port').fill('8080')
  await field('Accepts', 'From').fill('host, web')
  await button('Add Accepted Port').click()
  await dialog.getByText('Port 8080 from host, web').waitFor()
  // A row that is typed but not added is part of the review. Half a row stops it.
  await field('Routes', 'Hostname').fill('api')
  await button('Review Changes').click()
  assert.equal(await count('ReviewEdit'), 0)
  await field('Routes', 'Hostname').fill('')
  await field('Internet', 'Site or Address Range').fill('c.example.com')
  await button('Review Changes').click()
  await dialog.getByText('network.egress[1].host: is too broad').waitFor()
  assert.deepEqual(await page.evaluate(() => window.sent), { token: 'd-1', edits: {
    vcpus: 4, memory_mib: 8192, host_exec: false, remove_internet: [1], remove_routes: [], remove_listen: [],
    add_internet: [{ host: '10.0.0.0/8', ports: '443', read_only: false }, { host: 'c.example.com', ports: '443', read_only: true }],
    add_routes: [], add_listen: [{ port: 8080, from: 'host, web' }],
  } })
  await button('Remove 10.0.0.0/8 port 443').click()
  await page.evaluate(() => { window.review = { error: '', token: 'e-1', live: true, unclear: false, now: [{ kind: 'added', text: 'egress to c.example.com:443' }], next: [{ kind: 'added', text: 'egress to c.example.com:443' }] } })
  await button('Review Changes').click()
  await dialog.getByText('egress to c.example.com:443').waitFor()
  assert.equal(await page.evaluate(() => window.sent.edits.add_internet.length), 1)
  await button('Back to Edit').click()
  await dialog.getByText('c.example.com port 443 (read-only)').waitFor()
  await page.setViewportSize({ width: 740, height: 520 })
  assert.ok(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth))
  await button('Cancel').click()
  await dialog.getByText('Policy Protections').waitFor()
  assert.equal(await count('ApplyPolicy'), 0)

  await page.keyboard.press('Escape')
  await page.evaluate(() => {
    Object.assign(window.draft, { live: false, saved_differs: false, label: 'Web Server', name: 'web' })
    window.review = { error: '', token: 'e-2', live: false, unclear: false, now: [], next: [{ kind: 'changed', text: 'resources.vcpus 6, was 4' }] }
    window.answers.ApplyPolicy = () => ({ status: 'done', message: 'The policy of Web Server is saved.', name: 'web', comparison: null })
  })
  await button('Web Server').click()
  await button('Edit Policy').click()
  await dialog.getByLabel('CPUs').fill('6')
  await button('Review Changes').click()
  await button('Save for Next Start').dblclick()
  await dialog.getByText('The policy of Web Server is saved.').waitFor()
  await dialog.getByText('Policy Protections').waitFor()
  assert.equal(await page.evaluate(() => window.sent.edits.vcpus), 6)
  assert.equal(await count('ApplyPolicy e-2'), 1)
  assert.deepEqual(errors, [])
})

test('the overview shows the limits of the host for all machines', async t => {
  const { page, errors } = await desktop(t)
  const row = page.locator('.allocation')
  await row.getByText('6 vCPUs').waitFor()
  const show = async limits => {
    await page.evaluate(limits => { window.reply.inventory.limits = limits }, limits)
    await page.keyboard.press('F5')
  }
  await show({ vcpu_limit: 12, memory_mib_limit: 0, vcpus_allocated: 9, memory_mib_allocated: 20480 })
  await row.getByText('9 / 12 vCPUs').waitFor()
  await row.getByText('12 GiB RAM', { exact: true }).waitFor()
  await row.getByText('Host limits cover all users.').waitFor()
  assert.deepEqual(await row.getByRole('meter').evaluateAll(all => all.map(m => [m.ariaLabel, m.value, m.max])), [['vCPUs of the host limit', 9, 12]])
  await show({ vcpu_limit: 0, memory_mib_limit: 16384, vcpus_allocated: 0, memory_mib_allocated: 0 })
  await row.getByText('0 MiB / 16 GiB RAM').waitFor()
  await row.getByText('6 vCPUs', { exact: true }).waitFor()
  // More than the limit stays in the text, and only the bar ends.
  await show({ vcpu_limit: 12, memory_mib_limit: 16384, vcpus_allocated: 14, memory_mib_allocated: 13312 })
  await row.getByText('14 / 12 vCPUs').waitFor()
  await row.getByText('13 / 16 GiB RAM').waitFor()
  assert.equal(await row.getByText('At limit').count(), 1)
  assert.equal(await row.getByRole('meter').first().evaluate(m => m.value), 12)
  // The same on Machines, and a filter changes nothing.
  await page.getByRole('button', { name: 'Machines', exact: true }).first().click()
  await page.getByLabel('Filter by State').selectOption('stopped')
  await row.getByText('14 / 12 vCPUs').waitFor()
  assert.equal(await row.count(), 1)
  await page.evaluate(() => { window.reply.machines[1].spec.vcpus = 0 })
  await show({ vcpu_limit: 0, memory_mib_limit: 0, vcpus_allocated: 6, memory_mib_allocated: 12288 })
  await row.getByText('Host limits').waitFor({ state: 'detached' })
  await row.getByText('12 GiB RAM', { exact: true }).waitFor()
  await row.getByText('— vCPUs').waitFor() // a part of the sum is not shown
  assert.equal(await row.getByRole('meter').count(), 0)
  assert.deepEqual(errors, [])
})
