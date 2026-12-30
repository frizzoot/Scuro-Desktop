import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'
import { applyPreset, defaultPreferences, detectPreset, moveHomeSection, normalizeHomeOrder, normalizePreferences, samePreferences, withFlag } from '../src/preferences.ts'

test('preferences normalize collapse, hide, order, and derived presets safely', () => {
  const clean = normalizePreferences({
    collapsed: { machines: true, resources: true, bogus: true, constructor: true, projects: false, access: 'yes' },
    hidden: { projects: true, machines: true, activity: true, unknown: true, routes: false },
    homeOrder: ['activity', 'bogus', 'projects', 'activity'],
  })
  assert.deepEqual(clean.collapsed, { machines: true, resources: true })
  assert.deepEqual(clean.hidden, { projects: true, activity: true })
  assert.deepEqual(clean.homeOrder, ['activity', 'projects', 'machines', 'routes'])
  assert.deepEqual(normalizeHomeOrder(null), ['machines', 'projects', 'routes', 'activity'])
  assert.deepEqual(moveHomeSection(['machines', 'projects', 'routes', 'activity'], 'projects', -1), ['projects', 'machines', 'routes', 'activity'])
  assert.deepEqual(moveHomeSection(['machines', 'projects', 'routes', 'activity'], 'machines', -1), ['machines', 'projects', 'routes', 'activity'])

  const base = defaultPreferences()
  assert.equal(detectPreset(base), 'overview')
  const focus = applyPreset(base, 'focus')
  assert.equal(detectPreset(focus), 'focus')
  assert.deepEqual(focus.hidden, { projects: true, routes: true, activity: true })
  const compact = applyPreset(base, 'compact')
  assert.equal(detectPreset(compact), 'compact')
  assert.equal(compact.compact, true)
  assert.deepEqual(compact.collapsed, { projects: true, routes: true, activity: true })
  // Collapsing a Machine detail section does not make the Home preset custom.
  assert.equal(detectPreset({ ...compact, collapsed: { ...compact.collapsed, resources: true } }), 'compact')
  // Reordering Home panels makes the derived preset custom.
  assert.equal(detectPreset({ ...base, homeOrder: ['projects', 'machines', 'routes', 'activity'] }), 'custom')

  assert.equal(samePreferences(base, { ...defaultPreferences(), collapsed: { machines: false }, hidden: { projects: false } }), true)
  assert.equal(samePreferences(base, { ...defaultPreferences(), collapsed: withFlag({}, 'machines', true) }), false)
  assert.equal(samePreferences(base, { ...defaultPreferences(), hidden: withFlag({}, 'routes', true) }), false)
  assert.equal(samePreferences(base, { ...defaultPreferences(), homeOrder: ['projects', 'machines', 'routes', 'activity'] }), false)
  assert.deepEqual(withFlag(withFlag({}, 'projects', true), 'projects', false), {})
})

test('Home panels and Machine detail sections collapse and persist', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })

  // Collapse Machines on Home: rows and search hide, allocation strip stays visible.
  await button('Collapse Machines').click()
  assert.equal(await button('Expand Machines').getAttribute('aria-expanded'), 'false')
  assert.equal(await page.locator('#home-machines-body').isHidden(), true)
  assert.equal(await page.getByLabel('Search Machines').count(), 0)
  await page.locator('.strip .allocation').waitFor({ state: 'visible' })

  // Collapse Projects and Connections too.
  await button('Collapse Projects').click()
  await button('Collapse Connections').click()
  assert.equal(await page.locator('#home-projects-body').isHidden(), true)
  assert.equal(await page.locator('#home-routes-body').isHidden(), true)

  // State persists across reload.
  await page.reload()
  await page.getByRole('heading', { name: 'Home', exact: true }).waitFor()
  assert.equal(await button('Expand Machines').getAttribute('aria-expanded'), 'false')
  assert.equal(await page.locator('#home-machines-body').isHidden(), true)
  assert.equal(await page.locator('#home-projects-body').isHidden(), true)
  assert.equal(await page.locator('#home-routes-body').isHidden(), true)

  // Expand Machines via keyboard.
  await button('Expand Machines').focus()
  await page.keyboard.press('Enter')
  assert.equal(await button('Collapse Machines').getAttribute('aria-expanded'), 'true')
  await page.getByLabel('Search Machines').waitFor({ state: 'visible' })

  // Open a machine detail dialog and collapse Resources; Related items remain visible.
  await button('Development').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('heading', { name: 'Resources', exact: true }).waitFor()
  await dialog.getByRole('button', { name: 'Collapse Resources', exact: true }).click()
  assert.equal(await dialog.locator('#machine-section-resources').isHidden(), true)
  await dialog.locator('.related [data-section=routes]').waitFor({ state: 'visible' })

  // Collapse persists after reload and reopen.
  await page.reload()
  await button('Development').click()
  await page.getByRole('dialog').getByRole('button', { name: 'Expand Resources', exact: true }).waitFor()
  assert.equal(await page.getByRole('dialog').locator('#machine-section-resources').isHidden(), true)
  assert.deepEqual(errors, [])
})

test('Home panels can be hidden in Settings, skip Home activity read, and reset cleanly', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const tab = name => page.locator('article').getByRole('button', { name, exact: true })

  await page.keyboard.press('7')
  const reset = button('Reset Display Settings')
  assert.ok(await reset.isDisabled())

  await tab('Home Panels').click()
  await page.getByLabel('Show Projects').uncheck()
  await page.getByLabel('Show Network Activity').uncheck()
  await tab('Display').click()
  assert.equal(await reset.isDisabled(), false)

  // Go to Home: hidden panels are omitted and Customize Home link appears.
  await page.locator('nav').getByRole('button', { name: 'Home' }).click()
  await page.getByRole('heading', { name: 'Home', exact: true }).waitFor()
  assert.equal(await page.locator('[data-section=projects]').count(), 0)
  assert.equal(await page.locator('[data-section=activity]').count(), 0)
  await page.locator('[data-section=machines]').waitFor({ state: 'visible' })
  await page.locator('[data-section=routes]').waitFor({ state: 'visible' })
  await button('Customize Home').waitFor({ state: 'visible' })

  // Refresh on Home does not fetch AllNetworkActivity while Network Activity is hidden.
  await page.evaluate(() => {
    window.reads = 0
    window.activityCalls = 0
    const origOverview = window.answers.Overview
    window.answers.Overview = () => { window.reads++; return origOverview() }
    const origActivity = window.answers.AllNetworkActivity
    window.answers.AllNetworkActivity = () => { window.activityCalls++; return origActivity() }
  })
  await button('Refresh').click()
  await page.waitForFunction(() => window.reads > 0)
  assert.equal(await page.evaluate(() => window.activityCalls), 0)

  // Opening Network still reads AllNetworkActivity.
  await page.keyboard.press('3')
  await page.waitForFunction(() => window.activityCalls > 0)

  // Return to Home, use Customize Home to jump straight to Home Panels in Settings, then reset.
  await page.keyboard.press('1')
  await button('Customize Home').click()
  await page.getByRole('heading', { name: 'Settings', exact: true }).waitFor()
  await page.locator('article').getByRole('button', { name: 'Home Panels', pressed: true }).waitFor()
  assert.equal(await page.getByLabel('Show Projects').isChecked(), false)
  await tab('Display').click()
  await reset.click()
  await button('Reset').click()
  assert.ok(await reset.isDisabled())
  await tab('Home Panels').click()
  assert.equal(await page.getByLabel('Show Projects').isChecked(), true)
  assert.equal(await page.getByLabel('Show Network Activity').isChecked(), true)

  await page.locator('nav').getByRole('button', { name: 'Home' }).click()
  await page.locator('[data-section=projects]').waitFor({ state: 'visible' })
  assert.equal(await button('Customize Home').count(), 0)
  assert.deepEqual(errors, [])
})

test('Home panels reorder cleanly and derived presets reflect manual tweaks', async t => {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const nav = name => page.locator('nav').getByRole('button', { name })
  const tab = name => page.locator('article').getByRole('button', { name, exact: true })

  // Populate AllNetworkActivity on initial load and reloads so Network Activity renders on Home.
  await page.addInitScript(() => {
    window.all = { missing: '', machines: [{ ref: 'dev-1', problem: '', rows: [] }] }
  })
  await page.evaluate(() => {
    window.all = { missing: '', machines: [{ ref: 'dev-1', problem: '', rows: [] }] }
  })
  await button('Refresh').click()
  await page.locator('[data-section=activity]').waitFor({ state: 'visible' })

  await nav('Settings').click()
  await tab('Home Panels').click()
  const preset = page.getByLabel('Layout Preset')
  assert.equal(await preset.inputValue(), 'overview')
  assert.equal(await button('Move Machines up').isDisabled(), true)
  assert.equal(await button('Move Network Activity down').isDisabled(), true)

  // Move Projects above Machines and Connections above Machines (splitting Connections from Network Activity).
  await button('Move Projects up').click()
  assert.equal(await preset.inputValue(), 'custom')
  await button('Move Connections up').click()
  await button('Move Connections up').click()

  await nav('Home').click()
  await page.getByRole('heading', { name: 'Home', exact: true }).waitFor()
  const sections = () => page.locator('.stack.overview [data-section]').evaluateAll(els => els.map(el => el.dataset.section))
  assert.deepEqual(await sections(), ['routes', 'projects', 'machines', 'activity'])
  // Connections and Network Activity are no longer adjacent, so neither is inside .pair.
  assert.equal(await page.locator('.stack.overview .pair').count(), 0)

  // Order persists across reload.
  await page.reload()
  await page.getByRole('heading', { name: 'Home', exact: true }).waitFor()
  await page.locator('[data-section=activity]').waitFor({ state: 'visible' })
  assert.deepEqual(await sections(), ['routes', 'projects', 'machines', 'activity'])

  // Focus preset hides secondary panels and restores default order.
  await nav('Settings').click()
  await tab('Home Panels').click()
  await preset.selectOption('focus')
  assert.equal(await preset.inputValue(), 'focus')
  await nav('Home').click()
  assert.deepEqual(await sections(), ['machines'])

  // Compact preset enables compact mode, shows all panels, and collapses secondary panels.
  await nav('Settings').click()
  await tab('Home Panels').click()
  await preset.selectOption('compact')
  assert.equal(await preset.inputValue(), 'compact')
  await page.locator('.shell.compact').waitFor()
  await nav('Home').click()
  assert.deepEqual(await sections(), ['machines', 'projects', 'routes', 'activity'])
  assert.equal(await page.locator('.stack.overview .pair').count(), 1)
  assert.equal(await page.locator('#home-projects-body').isHidden(), true)
  assert.equal(await page.locator('#home-routes-body').isHidden(), true)

  // Expanding Projects flips derived preset to Custom.
  await button('Expand Projects').click()
  await nav('Settings').click()
  await tab('Home Panels').click()
  assert.equal(await preset.inputValue(), 'custom')

  // Selecting Overview restores defaults cleanly.
  await preset.selectOption('overview')
  assert.equal(await preset.inputValue(), 'overview')
  await tab('Display').click()
  assert.ok(await button('Reset Display Settings').isDisabled())
  assert.deepEqual(errors, [])
})
