import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, ubuntu } from './fixture.mjs'

async function open(t, platform = 'windows') {
  const app = await desktop(t, platform, ubuntu)
  const { page } = app
  await page.evaluate(() => {
    const vm = name => ({ name, kind: 'vm', file: '', problem: '' })
    const project = (name, members, status = 'Pass') => ({ ref: 'p-' + name, name, status, reason: '', problem: '', routes: 0, checks: [], members })
    window.reply.projects.list = [project('stack', [vm('dev'), vm('web')], 'Fail'), project('lab', [vm('dev')])]
    window.reads = 0
    window.answers.Overview = () => { window.reads++; return structuredClone(window.reply) }
  })
  const button = name => page.getByRole('button', { name, exact: true })
  await button('Refresh').click()
  await button('stack').waitFor()
  const menu = page.getByRole('menu')
  return {
    ...app, button, menu,
    items: () => menu.getByRole('menuitem').allInnerTexts(),
    item: name => menu.getByRole('menuitem', { name, exact: true }),
    bar: page.getByRole('region', { name: 'Notifications' }),
    writes: () => page.evaluate(() => window.calls.filter(c => /^(Start|Stop|Restart|Pause|Resume|Remove)Machine/.test(c))),
    focused: locator => locator.and(page.locator(':focus')).waitFor(),
    gone: () => page.locator('dialog').waitFor({ state: 'detached' }),
  }
}
const done = message => ({ status: 'done', message, name: 'web', plan: null })

test('a row has a menu at the pointer, at its button and from the keyboard', async t => {
  const { page, errors, button, menu, items, focused } = await open(t)
  await page.getByText('Web Server').click({ button: 'right' })
  assert.deepEqual(await items(), ['Open Details', 'Start', 'Edit Policy', 'Save Policy', 'Edit Label', 'Remove Machine'])
  // A right-click on another row moves the menu, and a click outside only closes it.
  const row = await button('Development').boundingBox()
  await page.mouse.click(row.x + 20, row.y + 5, { button: 'right' })
  await page.getByRole('menu', { name: 'Actions for Development' }).waitFor()
  assert.equal(await menu.count(), 1)
  await page.mouse.click(row.x + 250, row.y + 60)
  await menu.waitFor({ state: 'detached' })
  assert.equal(await page.locator('dialog').count(), 0)

  await button('Actions for Development').click()
  const at = await menu.boundingBox(), control = await button('Actions for Development').boundingBox()
  assert.ok(Math.abs(at.x + at.width - control.x - control.width) <= 1 && at.y >= control.y + control.height)
  await focused(menu.getByRole('menuitem', { name: 'Open Details' }))
  await page.keyboard.press('ArrowUp')
  await focused(menu.getByRole('menuitem', { name: 'Edit Label' }))
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('r')
  await focused(menu.getByRole('menuitem', { name: 'Restart' }))
  await page.keyboard.press('2') // the shortcuts of the screens wait
  await page.keyboard.press('Escape')
  await menu.waitFor({ state: 'detached' })
  await focused(button('Actions for Development'))
  await page.getByRole('heading', { name: 'Home', exact: true }).waitFor()

  await button('Research').focus()
  await page.keyboard.press('Shift+F10')
  await page.getByRole('menu', { name: 'Actions for Research' }).waitFor()
  assert.deepEqual(await items(), ['Open Details', 'Resume', 'Stop'])
  await page.keyboard.press('Tab')
  await focused(button('Research'))

  // The menu stays inside the smallest window.
  await page.setViewportSize({ width: 740, height: 520 })
  await page.keyboard.press('2')
  await button('Actions for Web Server').click()
  const box = await menu.boundingBox()
  assert.ok(box.x >= 0 && box.y >= 0 && box.x + box.width <= 740 && box.y + box.height <= 520)
  assert.ok(await page.locator('.table-scroll').evaluate(el => el.scrollWidth <= el.clientWidth))
  await page.setViewportSize({ width: 800, height: 520 })
  await menu.waitFor({ state: 'detached' })
  assert.deepEqual(errors, [])
})

test('the menu starts and stops a machine from the list', async t => {
  const { page, errors, button, item, bar, writes, focused, gone } = await open(t)
  await page.evaluate(result => { window.answers.StartMachine = () => new Promise(r => { window.finish = () => r(result) }) }, done('Web Server is running.'))
  await button('Actions for Web Server').click()
  await item('Start').click()
  await bar.getByText('Starting Web Server…').waitFor()
  assert.equal(await page.locator('dialog').count(), 0)

  // Another change waits. A terminal does not.
  await button('Actions for Development').click()
  for (const name of ['Stop', 'Restart', 'Pause', 'Edit Policy', 'Edit Label']) assert.equal(await item(name).getAttribute('aria-disabled'), 'true')
  await item('Stop').click({ force: true })
  await page.evaluate(() => { window.answers.OpenTerminal = () => ({ error: 'The terminal did not open. Run this command in Ubuntu as dev.', command: 'scuro ssh @dev' }) })
  await item('Open Terminal').click()
  await bar.getByText('Run this command in Ubuntu as dev. scuro ssh @dev').waitFor()
  await page.evaluate(() => window.finish())
  await bar.getByText('Web Server is running.').waitFor()
  assert.deepEqual(await writes(), ['StartMachine web-0'])

  // A stop asks first, with Cancel selected.
  await button('Actions for Development').click()
  await item('Stop').click()
  const question = page.getByRole('alertdialog', { name: 'Stop Development?' })
  await question.getByText('The vault stays.').waitFor()
  await focused(question.getByRole('button', { name: 'Cancel' }))
  await page.keyboard.press('Enter')
  await gone()
  await focused(button('Actions for Development'))
  assert.equal((await writes()).length, 1)
  await page.evaluate(() => { window.answers.RestartMachine = () => ({ status: 'done', message: 'Development restarted.', name: 'dev', plan: null }) })
  await button('Actions for Development').click()
  await item('Restart').click()
  await page.getByRole('alertdialog').getByText('The saved policy changes take effect.').waitFor()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Restart' }).click()
  await bar.getByText('Development restarted.').waitFor()
  assert.deepEqual(await writes(), ['StartMachine web-0', 'RestartMachine dev-1'])
  await gone()
  assert.deepEqual(errors, [])
})

test('the menu opens the forms of the details', async t => {
  const { page, errors, button, item, focused, gone } = await open(t)
  await page.evaluate(() => {
    window.answers.PreviewRemove = () => ({ error: 'Reviewed.' })
    window.answers.EditPolicy = () => ({ error: 'Opened.' })
  })
  const forms = [['Development', 'Copy Files', page.locator('form.copy')], ['Development', 'Edit Label', page.getByRole('heading', { name: 'Edit Label' })],
    ['Development', 'Edit Policy', page.getByText('Opened.')], ['Web Server', 'Remove Machine', page.getByText('Reviewed.')], ['Research', 'Open Details', button('Resume')]]
  for (const [machine, action, shown] of forms) {
    await button('Actions for ' + machine).click()
    await item(action).click()
    await shown.waitFor()
    await button('Close Details').click()
    await gone()
    await focused(button(machine))
  }
  // The next details start without a form.
  await button('Development').click()
  await button('Edit Label').waitFor()
  assert.equal(await page.locator('[data-form]').count(), 0)
  assert.deepEqual(errors, [])
})

test('the focus stays on its machine when the order changes', async t => {
  const { page, errors, button, focused } = await open(t)
  const names = () => page.locator('.machines tbody .name').allInnerTexts()
  const again = async change => {
    const before = await page.evaluate(() => window.reads)
    await page.evaluate(change)
    await page.keyboard.press('Control+r')
    await page.waitForFunction(n => window.reads > n, before)
  }
  await page.keyboard.press('2')
  assert.deepEqual(await names(), ['Development', 'Research', 'Web Server'])
  for (const name of ['Development', 'Web Server', 'Research']) {
    const before = await names()
    await button(name).focus()
    await again(() => { window.reply.machines.reverse() })
    await page.waitForFunction(b => document.querySelector('.machines tbody .name').innerText !== b[0], before)
    assert.deepEqual(await names(), before.reverse())
    await focused(button(name))
  }
  await button('Actions for Web Server').focus()
  await again(() => { window.reply.machines.reverse() })
  await focused(button('Actions for Web Server'))

  // The same hostname twice is a fault of the host. The list still shows both.
  await again(() => { window.reply.machines.push({ ...window.reply.machines[0], actions: [] }) })
  await page.waitForFunction(() => document.querySelectorAll('.machines tbody .name').length === 4)
  assert.deepEqual(errors, [])
})

test('Find opens what has a name and runs an action', async t => {
  const { page, errors, button, bar, writes, focused, gone } = await open(t)
  const field = page.getByRole('combobox', { name: 'Find' }), options = page.getByRole('option')
  const reads = () => page.evaluate(() => window.reads)
  const before = await reads()
  const find = async text => {
    await page.keyboard.press('Control+k')
    await focused(field)
    await page.keyboard.type(text)
  }
  await button('Research').focus()
  await find('')
  assert.match(await options.first().innerText(), /Development\s+dev\s+running\s+Machine/i)
  await page.keyboard.press('Escape')
  await gone()
  await focused(button('Research'))

  await find('web')
  await options.first().and(page.locator('[aria-selected=true]')).waitFor()
  assert.equal(await field.getAttribute('aria-activedescendant'), await options.first().getAttribute('id'))
  await page.keyboard.press('Enter')
  await page.getByRole('dialog', { name: 'Web Server' }).waitFor()
  await page.keyboard.press('Escape')
  await gone()
  await focused(button('Research'))

  await find('web to dev')
  await page.keyboard.press('Enter')
  await page.getByRole('dialog', { name: /web/ }).getByText('No matching listen rule').first().waitFor()
  await page.keyboard.press('Escape')
  await gone()
  await find('stack')
  await options.first().click()
  await page.getByRole('dialog', { name: 'Project stack' }).waitFor()
  await page.keyboard.press('Escape')
  await gone()
  await find('policies')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: 'Policies', pressed: true }).waitFor()
  await gone()
  assert.equal(await reads(), before) // it uses the last read

  // The first result does not run by itself, and a stop still asks.
  await find('stop dev')
  await page.keyboard.press('Enter')
  await page.getByRole('alertdialog', { name: 'Stop Development?' }).waitFor()
  assert.deepEqual(await writes(), [])
  await page.keyboard.press('Escape')
  await gone()
  await page.evaluate(result => { window.answers.PauseMachine = () => new Promise(r => { window.finish = () => r(result) }) }, done('Development is paused.'))
  await find('pause')
  await page.keyboard.press('Enter')
  await bar.getByText('Pausing Development…').waitFor()
  await gone()
  await find('start web')
  await options.getByText('Wait for the change that is running').waitFor()
  await page.keyboard.press('Enter')
  assert.equal(await field.count(), 1)
  assert.deepEqual(await writes(), ['PauseMachine dev-1'])
  await page.evaluate(() => window.finish())
  await options.getByText('Wait for the change that is running').waitFor({ state: 'detached' })

  await field.fill('nothing like this')
  await page.getByText('Nothing matches this search.').waitFor()
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  await page.keyboard.press('Control+k')
  await gone()
  await button('Find').click()
  await focused(field)
  assert.deepEqual(errors, [])
})

test('machines can be grouped by project, and Desktop keeps the choice', async t => {
  const { page, errors, button, focused, gone } = await open(t)
  await page.keyboard.press('2')
  const rows = async () => (await page.locator('.machines tbody tr').evaluateAll(all => all.map(tr => (tr.matches('.group') ? '# ' : '') + tr.querySelector('th, .name').innerText.trim())))
  assert.deepEqual(await rows(), ['Development', 'Research', 'Web Server'])
  await page.getByLabel('Group Machines').selectOption('Group by Project')
  const grouped = ['# lab', 'Development', '# stack', 'Development', 'Web Server', '# No Project', 'Research']
  assert.deepEqual(await rows(), grouped)
  await button('Name').click()
  await button('Name').click()
  assert.deepEqual(await rows(), ['# lab', 'Development', '# stack', 'Web Server', 'Development', '# No Project', 'Research'])

  // Each row of the same machine is a place of its own.
  const second = button('Development').nth(1)
  await second.click()
  await button('Close Details').click()
  await gone()
  await focused(second)
  await page.locator('.group', { hasText: 'stack' }).click()
  await page.getByRole('dialog', { name: 'Project stack' }).waitFor()
  await page.keyboard.press('Escape')
  await gone()
  await focused(button('stack'))

  await page.getByLabel('Search Machines').fill('research')
  assert.deepEqual(await rows(), ['# No Project', 'Research'])
  await page.getByLabel('Search Machines').fill('none')
  await page.getByText('No machines match the filters.').waitFor()

  // Without the list of projects, there are no groups to show.
  await page.getByLabel('Search Machines').fill('')
  await page.evaluate(() => { window.reply.projects = null })
  await button('Refresh').click()
  await page.locator('.group').first().waitFor({ state: 'detached' })
  assert.ok(await page.getByLabel('Group Machines').isDisabled())
  assert.equal(JSON.parse(await page.evaluate(() => localStorage.getItem('scuro.display.v1'))).byProject, true)
  assert.deepEqual(errors, [])
})
