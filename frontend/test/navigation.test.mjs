import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, ubuntu } from './fixture.mjs'

// A host with enough projects, rules and routes to need the search and a scroll.
async function open(t, extra = {}) {
  const { page, errors } = await desktop(t, 'windows', extra)
  const button = name => page.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    const route = (from, to, port, status, more = {}) => ({ from, to, port, status, note: '', fix: '', fix_vm: '', unavailable: '', ...more })
    const rule = (to, port, result, more = {}) => ({ check: 'route', from: 'dev', to, port, listed: true, found: result === 'Fail' ? 'Blocked' : 'Agreed', result, note: '', ...more })
    const member = name => ({ name, kind: 'vm', file: '', problem: '' })
    window.reply.inventory.routes = [
      ...Array.from({ length: 30 }, (_, i) => route('dev', 'web', 9000 + i, 'Allowed')),
      ...Array.from({ length: 12 }, (_, i) => route('dev', 'web', 80 + i, 'Blocked', { note: 'web does not allow dev', fix: 'Add "dev" to port ' + (80 + i), fix_vm: 'web' })),
    ]
    window.reply.projects = { issues: [], list: Array.from({ length: 9 }, (_, i) => ({
      ref: 'p' + i, name: 'stack' + i, status: 'Fail', reason: '', problem: '', routes: 30, members: ['dev', 'web'].map(member),
      checks: [...Array.from({ length: 30 }, (_, n) => rule('web', 9000 + n, 'Pass')), rule('web', 80, 'Fail'), rule('web', 81, 'Fail')],
    })) }
  })
  await button('Refresh').click()
  await button('Show All 9 Projects').waitFor()
  const dialog = page.getByRole('dialog')
  await page.setViewportSize({ width: 900, height: 520 })
  return {
    page, errors, button, dialog,
    press: name => dialog.getByRole('button', { name, exact: true }).click(),
    heading: name => dialog.getByRole('heading', { name, exact: true, level: 2 }).waitFor(),
    back: name => button('Back to ' + name).click(),
    focused: key => page.locator(`[data-focus="${key}"]:focus`).waitFor(),
    closed: () => page.locator('dialog').waitFor({ state: 'detached' }),
    scroll: selector => page.locator(selector).evaluate(el => Math.round(el.scrollTop)),
    modals: () => page.locator('dialog').count(),
    calls: () => page.evaluate(() => window.calls.length),
    // Reads again behind the dialog, as a change or a missing machine does.
    reread: async change => {
      await page.evaluate(change)
      await page.evaluate(() => document.querySelector('[aria-label=Refresh]').click())
      await page.locator('article[aria-busy=false]').waitFor()
    },
  }
}
const rule = 'rules route dev web 80 true'

test('Back returns from a machine to the route, the rule and the list', async t => {
  const app = await open(t)
  const { page, button, press, dialog, heading, back, focused, scroll } = app
  await page.getByRole('searchbox').fill('dev')
  await button('Show All 9 Projects').click()
  await button('stack7').scrollIntoViewIfNeeded()
  const list = await scroll('article')
  assert.ok(list > 0)

  await button('stack7').click()
  await heading('Project stack7')
  assert.equal(await page.getByRole('button', { name: /^Back to/ }).count(), 0)
  await button('dev to web on port 80').scrollIntoViewIfNeeded()
  const inside = await scroll('dialog')
  assert.ok(inside > 0)
  await button('dev to web on port 80').click()
  await heading('dev to web')
  await press('Web Server')
  await heading('Web Server')
  assert.equal(await app.modals(), 1)

  await back('dev to web')
  await focused('ends to')
  await back('Project stack7')
  await focused(rule)
  assert.equal(await scroll('dialog'), inside)
  assert.equal(await app.modals(), 1)
  await press('Close')
  await app.closed()
  await focused('projects p7')
  assert.equal(await scroll('article'), list)
  assert.equal(await page.getByRole('searchbox').inputValue(), 'dev')
  await button('Show Fewer Projects').waitFor()

  // The keyboard does the same. Each Escape is one step.
  await page.keyboard.press('Enter')
  await heading('Project stack7')
  await button('dev to web on port 80').focus()
  await page.keyboard.press('Enter')
  await heading('dev to web')
  await dialog.getByRole('button', { name: 'Web Server', exact: true }).focus()
  await page.keyboard.press('Enter')
  await heading('Web Server')
  await page.keyboard.press('Escape')
  await focused('ends to')
  await page.keyboard.press('Escape')
  await focused(rule)
  await page.keyboard.press('Escape')
  await app.closed()
  await focused('projects p7')
  assert.equal(await scroll('article'), list)

  // Close ends the trail from any depth.
  await page.keyboard.press('Enter')
  await button('dev to web on port 80').click()
  await press('Web Server')
  await button('Close Details').click()
  await app.closed()
  await focused('projects p7')
  assert.deepEqual(app.errors, [])
})

test('Back keeps the filters and the diagram of Network, and the order of Machines', async t => {
  const app = await open(t)
  const { page, button, press, heading, back, focused, scroll } = app
  await page.keyboard.press('3')
  await page.getByRole('searchbox').fill('web')
  await page.getByLabel('Filter by Status').selectOption('Blocked')
  await button('Show Diagram').click()
  const link = page.getByRole('group', { name: 'Diagram of the routes' }).getByRole('button', { name: /Port 91 / })
  await link.scrollIntoViewIfNeeded()
  const drawn = await scroll('.connections')
  assert.ok(drawn > 0)
  await link.click()
  await heading('dev to web')
  await press('Web Server')
  await heading('Web Server')
  await back('dev to web')
  await page.keyboard.press('Escape')
  await app.closed()
  await focused('diagram dev web 91')
  assert.equal(await scroll('.connections'), drawn)
  assert.equal(await page.getByRole('searchbox').inputValue(), 'web')
  assert.equal(await page.getByLabel('Filter by Status').inputValue(), 'Blocked')
  // The table has the same route. The focus tells them apart.
  await button('dev to web on port 82').click()
  await page.keyboard.press('Escape')
  await app.closed()
  await focused('rows dev web 82')

  await page.keyboard.press('2')
  await page.getByLabel('Filter by State').selectOption('stopped')
  await page.getByLabel('Filter by State').selectOption('all')
  await button('Name').click()
  await button('Name').click()
  const names = () => page.locator('.machines .name').allInnerTexts()
  assert.deepEqual(await names(), ['Web Server', 'Research', 'Development'])
  await button('Research').click()
  await button('Close Details').click()
  await app.closed()
  await focused('machines research')
  assert.deepEqual(await names(), ['Web Server', 'Research', 'Development'])
  assert.deepEqual(app.errors, [])
})

test('a return never opens an earlier edit, review or suggestion', async t => {
  const app = await open(t)
  const { page, button, press, heading, back, dialog } = app
  await page.evaluate(() => {
    window.answers.EditPolicy = () => ({ error: '', token: 'd-1', label: 'Web Server', name: 'web', read_only: '', live: false, saved_differs: false,
      vcpus: 2, memory_mib: 1024, host_exec: false, egress: [], routes: [], listen: ['Port 80 from api'], unlisted: [] })
    window.answers.PreviewRemove = () => ({ error: '', token: 'r-1', label: 'Web Server', name: 'web', projects: [], rules: [], issues: [], unknown: [], vault_mib: 0, disk_bytes: 0 })
  })
  await button('stack0').click()
  await button('dev to web on port 80').click()
  await button('Edit Policy of Web Server').click()
  await dialog.getByText('Port 80 from api').waitFor()
  // The form has its own Cancel. Escape closes a form, as before.
  assert.equal(await button('Back to dev to web').isVisible(), false)
  await button('Cancel').click()
  await back('dev to web')
  await press('Web Server')
  await dialog.getByText('Hostname').waitFor()
  assert.equal(await dialog.locator('form').count(), 0)

  await button('Remove Machine').click()
  await dialog.getByRole('alertdialog').waitFor()
  await back('dev to web')
  await press('Web Server')
  await heading('Web Server')
  await dialog.getByText('Hostname').waitFor()
  assert.equal(await dialog.getByRole('alertdialog').count(), 0)
  await button('Remove Machine').click()
  await dialog.getByRole('alertdialog').waitFor()
  await page.keyboard.press('Escape')
  await app.closed()

  const calls = await page.evaluate(() => window.calls)
  assert.equal(calls.filter(c => c.startsWith('EditPolicy')).length, 1)
  assert.equal(calls.filter(c => /^(Remove|Apply|ReviewEdit|CheckSSH)/.test(c)).length, 0)
  assert.deepEqual(app.errors, [])
})

test('a rule that changes, moves or goes away has a safe place to return to', async t => {
  const app = await open(t)
  const { page, button, press, heading, back, focused, dialog, reread } = app
  const follow = async () => {
    await button('stack3').click()
    await button('dev to web on port 80').click()
    await heading('dev to web')
  }
  // The route is allowed now. The old advice is gone and the rule shows it.
  await follow()
  await dialog.getByText('Suggested Change').waitFor()
  const calls = await app.calls()
  await reread(() => {
    Object.assign(window.reply.inventory.routes.find(r => r.port === 80), { status: 'Allowed', note: '', fix: '', fix_vm: '' })
    for (const p of window.reply.projects.list) Object.assign(p.checks.find(c => c.port === 80), { found: 'Agreed', result: 'Pass' })
  })
  await dialog.getByText('Allowed', { exact: true }).waitFor()
  assert.equal(await dialog.getByText('Suggested Change').count(), 0)
  await back('Project stack3')
  await focused(rule)
  assert.equal(await button('dev to web on port 80').count(), 0)

  // Another rule with the same parts, then none.
  await button('dev to web on port 81').click()
  await reread(() => { for (const p of window.reply.projects.list) p.checks.push({ ...p.checks.find(c => c.port === 81) }) })
  await back('Project stack3')
  await page.locator('[data-section=rules]:focus').waitFor()
  assert.equal(await app.calls(), calls, 'a return asks the host nothing')
  await reread(() => { for (const p of window.reply.projects.list) p.checks.pop() })
  await button('dev to web on port 81').click()
  await reread(() => { for (const p of window.reply.projects.list) p.checks = p.checks.filter(c => c.port !== 81) })
  await back('Project stack3')
  await page.locator('[data-section=rules]:focus').waitFor()
  assert.deepEqual(app.errors, [])
})

test('items that are gone, hidden or not read lead to the nearest one that is left', async t => {
  const app = await open(t)
  const { page, button, press, heading, back, dialog, reread, closed } = app
  const note = dialog.locator('.dialog-title + .notice')
  const footer = page.getByRole('region', { name: 'Notifications' })
  const follow = async () => {
    await button('stack2').click()
    await button('dev to web on port 80').click()
    await press('Web Server')
    await heading('Web Server')
  }
  // The account no longer sees the machine, but still sees the route.
  await follow()
  await reread(() => {
    window.web = window.reply.machines.pop()
    Object.assign(window.reply.inventory.routes.find(r => r.port === 80), { status: 'Unavailable', unavailable: 'to', fix: '', fix_vm: '' })
  })
  await heading('dev to web')
  await note.getByText('Web Server is no longer listed on this host.').waitFor()
  await dialog.getByText('does not say why web is unavailable').waitFor()
  assert.equal(await dialog.getByRole('button', { name: 'Web Server', exact: true }).count(), 0)
  await back('Project stack2')
  assert.equal(await note.count(), 0)
  await press('Close')
  await closed()

  // An outside replacement warns on screen, and later needs a new selection.
  await reread(() => {
    window.reply.machines.push(window.web)
    Object.assign(window.reply.inventory.routes.find(r => r.port === 80), { status: 'Blocked', unavailable: '' })
  })
  await follow()
  await reread(() => { window.reply.machines[2].ref = 'web-9' })
  await dialog.getByText('restarted or was replaced outside Desktop').waitFor()

  // The route and then the project are gone. A partial read proves nothing.
  await reread(() => {
    window.routes = window.reply.inventory.routes
    window.reply.inventory.routes = window.routes.filter(r => r.port !== 80)
    window.reply.inventory.summary.find(s => s.resource === 'Routes').complete = false
  })
  await back('dev to web')
  await heading('Project stack2')
  await note.getByText('dev to web is not in the last list, which is incomplete.').waitFor()
  await reread(() => { window.reply.projects = null; window.reply.projectError = 'Unknown command' })
  await closed()
  await footer.getByText('Project stack2 cannot be shown, because the last read did not return its list.').waitFor()
  await page.locator('[data-section=projects]:focus').waitFor()
  assert.deepEqual(app.errors, [])
})

test('another host ends the trail, and a late close does not end a new one', async t => {
  const app = await open(t, ubuntu)
  const { page, button, press, heading, dialog, closed, reread } = app
  await button('stack1').click()
  await button('dev to web on port 80').click()
  await heading('dev to web')
  // The first dialog is closed late. Only its own trail can end.
  await button('Back to Project stack1').click()
  await heading('Project stack1')
  await page.evaluate(() => {
    const old = document.querySelector('dialog')
    ;[...old.querySelectorAll('button.name')].find(b => b.textContent.includes('port 80')).click()
    old.close()
  })
  await heading('dev to web')
  assert.equal(await dialog.count(), 1)
  await press('Close')
  await closed()

  // Quick clicks open and leave one dialog at a time.
  await button('stack1').dblclick()
  await heading('Project stack1')
  assert.equal(await app.modals(), 1)
  await button('dev to web on port 80').click()
  await heading('dev to web')
  await reread(() => { window.reply.target = { kind: 'wsl', distribution: 'Test Distribution', user: 'dev', uid: 1000, name: '', address: '', port: 0, fingerprint: '' } })
  await closed()
  assert.equal(await page.getByRole('region', { name: 'Notifications' }).getByText(/dev to web|stack1/).count(), 0)
  await button('stack1').click()
  await heading('Project stack1')
  assert.equal(await page.getByRole('button', { name: /^Back to/ }).count(), 0)
  assert.deepEqual(app.errors, [])
})

test('a Mac has its own keys', async t => {
  const { page, errors } = await desktop(t, 'mac')
  await page.getByRole('button', { name: 'Find', exact: true }).and(page.getByTitle('Find (⌘K)')).waitFor()
  await page.keyboard.press('Control+k') // for a text field
  assert.equal(await page.getByRole('dialog').count(), 0)
  await page.keyboard.press('Meta+k')
  await page.getByRole('dialog').waitFor()
  await page.keyboard.press('Meta+k')
  await page.getByRole('dialog').waitFor({ state: 'detached' })
  await page.evaluate(() => new Promise(requestAnimationFrame))
  await page.keyboard.press('Meta+,')
  await page.getByRole('heading', { name: 'Settings' }).waitFor()
  await page.getByRole('button', { name: 'Shortcuts' }).or(page.getByRole('tab', { name: 'Shortcuts' })).first().click()
  await page.getByText('⌘R, F5').waitFor()
  await page.evaluate(() => { window.answers.Overview = () => { window.reads = true; return structuredClone(window.reply) } })
  await page.keyboard.press('Control+r')
  assert.equal(await page.evaluate(() => window.reads), undefined)
  await page.keyboard.press('Meta+r')
  await page.waitForFunction(() => window.reads)
  assert.deepEqual(errors, [])
})
