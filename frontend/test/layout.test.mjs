import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

test('the sidebar collapses from its own control and stays that way', async t => {
  const { page, errors } = await desktop(t)
  const toggle = name => page.locator('nav').getByRole('button', { name, exact: true })
  const width = () => page.locator('nav').evaluate(el => el.offsetWidth)
  const open = await width()
  await toggle('Collapse Sidebar').click()
  await toggle('Expand Sidebar').and(page.locator(':focus')).waitFor()
  assert.equal(await width(), 48)
  // The icons keep their names.
  await page.locator('nav').getByRole('button', { name: 'Machines' }).click()
  await page.getByRole('heading', { name: 'Machines' }).waitFor()
  await page.reload()
  await toggle('Expand Sidebar').waitFor()
  assert.equal(await width(), 48)

  const search = page.getByRole('searchbox')
  await search.fill('dev')
  await search.press('Control+b')
  await toggle('Collapse Sidebar').waitFor()
  assert.equal(await width(), open)
  assert.equal(await search.inputValue(), 'dev')
  assert.ok(await search.evaluate(el => el === document.activeElement))
  assert.deepEqual(await page.evaluate(() => window.calls), [])
  assert.deepEqual(errors, [])
})

test('the host panel stays on every screen, leads to its lists and collapses', async t => {
  const { page, errors } = await desktop(t)
  await page.setViewportSize({ width: 1120, height: 760 })
  const panel = page.getByRole('complementary', { name: 'Inventory and host checks' })
  const button = name => panel.getByRole('button', { name, exact: true })
  const width = () => panel.evaluate(el => el.offsetWidth)
  const heading = name => page.locator('article').getByRole('heading', { name, level: 1, exact: true }).waitFor()
  const pressed = name => page.getByRole('button', { name, pressed: true, exact: true }).waitFor()
  const place = await panel.boundingBox()
  for (let key = 1; key <= 7; key++) {
    await page.keyboard.press(String(key))
    assert.deepEqual(await panel.boundingBox(), place)
    assert.ok(await page.locator('article').evaluate(el => el.scrollWidth <= el.clientWidth))
  }
  // Both sides mirror each other, open and closed, at each size.
  const mirror = async () => {
    const boxes = await page.evaluate(() => {
      const box = el => { const r = el.getBoundingClientRect(); return { left: r.left, right: innerWidth - r.right, top: r.top, width: r.width, height: r.height } }
      const [left, right] = [document.querySelector('nav'), document.querySelector('.host-panel')]
      const [bell, refresh] = document.querySelectorAll('footer .bell')
      return { left: box(left), right: box(right), bell: box(bell), refresh: box(refresh),
        rows: [left, right].map(side => [...side.querySelectorAll('button')].map(box)) }
    })
    assert.equal(boxes.left.width, boxes.right.width)
    assert.equal(boxes.left.left, boxes.right.right)
    assert.equal(boxes.bell.left, boxes.refresh.right)
    for (const key of ['top', 'width', 'height']) assert.equal(boxes.bell[key], boxes.refresh[key])
    const [left, right] = boxes.rows
    for (let i = 0; i < 6; i++) assert.deepEqual([left[i].top, left[i].height], [right[i].top, right[i].height])
    assert.deepEqual([left.at(-1).top, left.at(-1).height], [right.at(-1).top, right.at(-1).height])
    // No name is cut, also with two digits.
    assert.ok(await panel.locator('button').evaluateAll(buttons => buttons.every(el => el.scrollWidth <= el.clientWidth)))
  }
  await page.evaluate(() => { window.reply.inventory.host_access = Array(12).fill(window.reply.inventory.host_access[0]) })
  await page.keyboard.press('F5')
  await button('Host Access 12').waitFor()
  for (const [width, height] of [[1720, 1000], [1120, 760], [961, 640]]) {
    await page.setViewportSize({ width, height })
    await page.locator('.shell:not(.panelOnly)').waitFor()
    await mirror()
  }
  await page.setViewportSize({ width: 1120, height: 760 })
  await page.keyboard.press('Control+b')
  await page.keyboard.press('Control+i')
  await page.locator('.railOnly.panelOnly').waitFor()
  await mirror()
  await page.keyboard.press('Control+b')
  await page.keyboard.press('Control+i')

  // The same link works again after the user picked another tab.
  for (let i = 0; i < 2; i++) {
    await button('Routes 2 1 blocked').click()
    await pressed('Routes')
    await page.locator('article').getByRole('button', { name: 'Forwards' }).click()
    await pressed('Forwards')
  }
  for (let i = 0; i < 2; i++) {
    await button('Errors 1').click()
    await heading('Host')
    assert.ok(await page.getByRole('checkbox').isChecked())
    await page.getByRole('checkbox').uncheck()
  }
  await button('GPUs 0').click()
  await pressed('GPUs')

  await button('Collapse Host Panel').click()
  await button('Expand Host Panel').and(page.locator(':focus')).waitFor()
  assert.equal(await width(), 48)
  // The icons keep their names, their counts and the marks for a problem.
  await button('Policies 2 1 invalid').click()
  await pressed('Policies')
  await button('Errors 1').click()
  assert.ok(await page.getByRole('checkbox').isChecked())
  // Without a problem, the count leads to all checks.
  await button('Warnings 0').click()
  await page.getByRole('checkbox', { checked: false }).waitFor()
  assert.equal(await panel.locator('.alert-dot').count(), 2)
  await page.reload()
  await button('Expand Host Panel').waitFor()
  assert.equal(await width(), 48)
  const search = page.getByRole('searchbox')
  await search.fill('dev')
  await search.press('Control+i')
  await button('Collapse Host Panel').waitFor()
  assert.equal(await width(), place.width)
  assert.equal(await search.inputValue(), 'dev')

  // A narrow window has room for the icons only. The choice comes back.
  await page.setViewportSize({ width: 960, height: 640 })
  await button('Expand Host Panel').and(page.locator('[aria-disabled=true]')).waitFor()
  assert.equal(await width(), 48)
  await page.keyboard.press('Control+i')
  await page.setViewportSize({ width: 1120, height: 760 })
  await button('Collapse Host Panel').waitFor()
  assert.deepEqual(await page.evaluate(() => window.calls), [])
  assert.deepEqual(errors, [])
})

test('the host panel says so when it has no data', async t => {
  const { page, errors } = await desktop(t)
  const panel = page.getByRole('complementary', { name: 'Inventory and host checks' })
  const refresh = async change => {
    await page.evaluate(change)
    await page.keyboard.press('F5')
    await page.locator('.shell:not(.busy)').waitFor()
  }
  const counts = () => panel.locator('.count').allTextContents()
  assert.deepEqual(await counts(), ['2', '1', '1', '0', '1', '1', '1', '0', '2', '0', '1', '0', '0'])
  await refresh(() => { window.reply.inventory.summary.find(s => s.resource === 'Forwards').complete = false })
  assert.equal((await counts())[2], '—Unknown')
  await refresh(() => { Object.assign(window.reply, { doctor: null, hostError: 'Doctor failed', inventory: null, inventoryError: 'Report unavailable', upgrades: null, upgradeError: 'Plan unavailable' }) })
  assert.deepEqual(new Set(await counts()), new Set(['—Unknown']))
  // A dash is not a zero. The list and the read status have the reason.
  await panel.getByRole('button', { name: 'Errors Unknown', exact: true }).click()
  await page.locator('article').getByText('Doctor failed').waitFor()
  await panel.getByRole('button', { name: 'Routes Unknown', exact: true }).click()
  await page.locator('article').getByText('Report unavailable').waitFor()
  await refresh(() => { window.answers.Overview = () => { throw new Error() } })
  assert.deepEqual(new Set(await counts()), new Set(['—Unknown']))
  assert.deepEqual(errors, [])
})

test('shortcuts read the host again and open New Machine, but not behind a dialog', async t => {
  const { page, errors } = await desktop(t)
  await page.evaluate(() => {
    window.reads = 0
    window.answers.Overview = async () => { window.reads++; return structuredClone(window.reply) }
  })
  const idle = () => page.locator('.shell:not(.busy)').waitFor()
  const reads = () => page.evaluate(() => window.reads)
  await page.keyboard.press('F5')
  await idle()
  await page.keyboard.press('Control+r')
  await idle()
  assert.equal(await reads(), 2)
  await page.keyboard.press('3')
  await page.keyboard.press('Control+n')
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('heading', { name: 'New Machine' }).waitFor()
  for (const key of ['Control+b', 'Control+i', 'Control+r', 'F5', 'Control+n']) await page.keyboard.press(key)
  assert.equal(await dialog.count(), 1)
  assert.equal(await page.locator('.railOnly, .panelOnly').count(), 0)
  assert.equal(await reads(), 2)
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' }) // a closed one has no role

  // A host that cannot be used has nothing to create.
  await page.evaluate(() => { window.reply.targetError = { kind: 'choose', message: 'Select a host.' } })
  await page.keyboard.press('F5')
  await page.getByText('Host unavailable').waitFor()
  await page.keyboard.press('Control+n')
  assert.equal(await dialog.count(), 0)
  assert.deepEqual(errors, [])
})

test('Machine Rules names each machine and opens its details', async t => {
  const { page, errors } = await desktop(t)
  await page.keyboard.press('5')
  const search = page.getByPlaceholder('Search machine rules')
  const rows = page.locator('tbody tr')
  await search.fill('web')
  assert.equal(await rows.count(), 1)
  assert.match(await rows.innerText(), /Web Server\s+web/)
  await search.fill('development')
  const link = page.getByRole('button', { name: 'Development', exact: true })
  await link.click()
  await page.getByRole('dialog').getByRole('heading', { name: 'Development' }).waitFor()
  await page.keyboard.press('Escape')
  await link.and(page.locator(':focus')).waitFor()
  assert.equal(await search.inputValue(), 'development')
  await page.keyboard.press('Tab')
  await page.locator('nav').getByRole('button', { name: 'Host' }).click()
  await page.getByPlaceholder('Search checks').fill('KVM')
  assert.equal(await page.locator('.finding').count(), 1)
  await page.getByRole('button', { name: 'GPUs', exact: true }).click()
  await page.getByPlaceholder('Search GPUs').waitFor()
  assert.deepEqual(errors, [])
})

test('tables line up with their headings and keep short values on one line', async t => {
  const { page, errors } = await desktop(t)
  await page.evaluate(() => {
    window.reply.projects.list = [{ ref: 'p', name: 'stack', status: 'Incomplete', reason: 'no_members', members: [], routes: 0, checks: [] }]
    window.reply.machines[0].label = 'Customer Portal'
    window.reply.machines[0].name = 'customer-portal'
    window.reply.machines[0].image = 'workbench'
  })
  await page.getByRole('button', { name: 'Refresh' }).click()
  await page.getByRole('button', { name: 'stack' }).waitFor()
  for (const [width, height] of [[1720, 1000], [1120, 760], [740, 520]]) {
    await page.setViewportSize({ width, height })
    await page.keyboard.press('1')
    await page.locator(width <= 960 ? '.shell.panelOnly' : '.shell:not(.panelOnly)').waitFor()
    const edges = await page.locator('.panel:has(table):has(.panel-heading)').evaluateAll(panels => panels.map(panel => {
      const left = el => {
        const range = document.createRange()
        range.selectNodeContents(el)
        return Math.round(range.getBoundingClientRect().left)
      }
      return [left(panel.querySelector('h2')), left(panel.querySelector('th')), left(panel.querySelector('td .name'))]
    }))
    assert.equal(edges.length, 2)
    assert.ok(await page.locator('.table-scroll').evaluate(el => el.scrollWidth <= el.clientWidth))
    // An image name stays whole, and the row still fits.
    assert.ok(await page.getByRole('cell', { name: 'workbench', exact: true }).evaluate(el => el.scrollWidth <= el.clientWidth && el.getClientRects().length === 1))
    for (const [heading, ...rest] of edges) for (const edge of rest) assert.equal(edge, heading)

    // Two routes and one image without a problem. A short value is not in the first column.
    for (const [key, text, count] of [['3', 'No matching listen rule', 6], ['4', '300 MiB', 4]]) {
      await page.keyboard.press(key)
      await page.getByText(text).waitFor()
      assert.ok(await page.locator('td.fixed:not(:has(.state)), td.fixed .state').evaluateAll((cells, count) => cells.length === count && cells.every(cell => {
        const range = document.createRange()
        range.selectNodeContents(cell)
        return range.getClientRects().length === 1
      }), count))
      assert.ok(await page.locator('.table-scroll').evaluate(el => el.scrollWidth <= el.clientWidth))
    }
  }
  assert.deepEqual(errors, [])
})

test('machine, policy and New Machine windows use two columns and never scroll sideways', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.locator('dialog')
  const button = name => page.getByRole('button', { name, exact: true })
  await page.evaluate(() => { window.answers.EditPolicy = () => ({ ...window.recipe, token: 't', label: 'Web Server', name: 'web', read_only: '', live: false, saved_differs: false }) })
  const measure = () => dialog.evaluate(el => {
    const [a, b] = [...el.querySelectorAll('.columns > div')].map(x => x.getBoundingClientRect())
    return { beside: b.left >= a.right - 1 && a.top === b.top, sideways: el.scrollWidth > el.clientWidth, screens: el.scrollHeight / el.clientHeight }
  })
  const windows = {
    machine: async () => { await button('Development').click(); await dialog.getByText('Policy Protections').waitFor() },
    edit: async () => { await button('Web Server').click(); await button('Edit Policy').click(); await button('Review Changes').waitFor() },
    create: async () => { await button('New Machine').click(); await dialog.getByText('Storage').waitFor() },
  }
  for (const [width, height, most] of [[1120, 760, 1], [740, 520, 1.65]]) {
    await page.setViewportSize({ width, height })
    for (const [name, show] of Object.entries(windows)) {
      await show()
      const m = await measure()
      assert.ok(m.beside && !m.sideways && m.screens <= most, name + ' at ' + width + ': ' + JSON.stringify(m))
      await page.locator('dialog .dialog-title button').last().click()
      await dialog.waitFor({ state: 'detached' })
    }
  }
  // A short question stays small.
  await button('Web Server').click()
  await button('Edit Label').click()
  assert.ok(await dialog.evaluate(el => el.offsetWidth) <= 500)
  assert.deepEqual(errors, [])
})

test('the buttons of a form or a window are at the bottom and always in view', async t => {
  const { page, errors } = await desktop(t)
  await page.setViewportSize({ width: 740, height: 520 })
  const dialog = page.locator('dialog')
  const button = name => page.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    window.answers.EditPolicy = () => ({ ...window.recipe, token: 't', label: 'Web Server', name: 'web', read_only: '', live: false, saved_differs: false })
    window.reply.inventory.vaults[0].keep = ''
  })
  await button('Refresh').click()
  const windows = {
    'Review Changes': async () => { await button('Web Server').click(); await button('Edit Policy').click() },
    'Save Label': async () => { await button('Web Server').click(); await button('Edit Label').click() },
    'Copy Files': async () => { await button('Development').click(); await button('Copy Files').click(); await dialog.getByText('To the Machine').waitFor() },
    Review: async () => { await button('New Machine').click() },
    'Stop Forward': async () => { await page.keyboard.press('3'); await button('Forwards').first().click(); await page.locator('article td .name').first().click() },
    'Delete Vault': async () => { await page.keyboard.press('4'); await button('Vaults').first().click(); await page.locator('article td .name').first().click() },
  }
  for (const [name, show] of Object.entries(windows)) {
    await page.keyboard.press('1')
    await show()
    const at = await dialog.getByRole('button', { name, exact: true }).evaluate(el => {
      const box = el.getBoundingClientRect(), bar = el.parentElement.getBoundingClientRect(), all = el.closest('dialog').getBoundingClientRect()
      return { below: all.bottom - box.bottom, right: bar.right - el.parentElement.lastElementChild.getBoundingClientRect().right }
    })
    assert.ok(at.below > 0 && at.below < 24 && at.right < 24, name + ': ' + JSON.stringify(at))
    await page.locator('dialog .dialog-title button').last().click()
    await dialog.waitFor({ state: 'detached' })
  }
  assert.deepEqual(errors, [])
})

test('a row opens from any place in it, and only that row', async t => {
  const { page, errors } = await desktop(t)
  const dialog = page.getByRole('dialog')
  const title = name => dialog.getByRole('heading', { name, level: 2 }).waitFor()
  const row = name => page.locator('.machines tbody tr', { has: page.getByRole('button', { name, exact: true }) })
  for (const name of ['Development', 'Web Server']) {
    await row(name).hover()
    const { width, height } = await row(name).boundingBox()
    for (const [x, y] of [[3, 3], [width / 2, height / 2], [width - 3, height - 3]]) {
      await row(name).click({ position: { x, y } })
      await title(name)
      await page.keyboard.press('Escape')
      await dialog.waitFor({ state: 'detached' })
      // The focus returns to the link of the row, for the next key.
      await row(name).getByRole('button').and(page.locator(':focus')).waitFor()
    }
  }
  // A heading and the space around a table open nothing.
  const table = await page.locator('.machines').boundingBox()
  await page.mouse.click(table.x + 3, table.y + table.height + 12)
  await page.locator('.machines thead').click({ position: { x: 2, y: 2 } })
  assert.equal(await dialog.count(), 0)
  assert.deepEqual(errors, [])
})

test('Settings names the build, and the bottom bar shows a long system name', async t => {
  const { page, errors } = await desktop(t)
  await page.setViewportSize({ width: 1120, height: 760 })
  await page.evaluate(() => {
    window.answers.About = () => ({ version: 'v1.2.0', revision: '' })
    window.reply.doctor.os = 'Fedora Linux 45 (Forty Five)'
    window.reply.version = 'v0.1.0-alpha.1'
  })
  await page.getByRole('button', { name: 'Refresh' }).click()
  await page.getByText('Fedora Linux 45 (Forty Five)').waitFor()
  await page.keyboard.press('7')
  await page.locator('article').getByRole('button', { name: 'About', exact: true }).click()
  const about = page.locator('.panel', { has: page.getByRole('heading', { name: 'About' }) })
  await about.getByText('v1.2.0').waitFor()
  await about.getByText('Unavailable').waitFor()
  const cut = () => page.evaluate(() => [...document.querySelectorAll('footer :is(.host, .version)')].filter(e => e.scrollWidth > e.clientWidth).map(e => e.className))
  assert.deepEqual(await cut(), [])
  await page.setViewportSize({ width: 740, height: 520 })
  assert.deepEqual(await cut(), ['host'])
  assert.equal(await page.locator('footer .host').getAttribute('title'), 'Fedora Linux 45 (Forty Five)')
  assert.deepEqual(errors, [])
})
