import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop } from './fixture.mjs'

async function open(t) {
  const { page, errors } = await desktop(t)
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  await page.evaluate(() => {
    const route = (from, to, port, status, more = {}) => ({ from, to, port, status, note: '', fix: '', fix_vm: '', unavailable: '', ...more })
    const member = (name, kind = 'vm') => ({ name, kind, file: '', problem: '' })
    const project = (name, status, members, more = {}) => ({ ref: 'p-' + name, name, status, reason: '', problem: '', routes: 1, checks: [], members, ...more })
    window.reply.machines[1].label = 'Development' // the same label as dev
    window.reply.inventory.routes = [
      route('host', 'dev', 22, 'Allowed'), route('dev', 'dev', 9000, 'Allowed'), route('dev', 'api.lab', 443, 'Remote'),
      route('dev', 'web', 80, 'Blocked', { note: 'web does not allow dev', fix: 'Add "dev"', fix_vm: 'web' }),
      route('research', 'dev', 5432, 'Unavailable', { note: 'Caller unavailable', unavailable: 'from' }),
    ]
    window.reply.projects = { issues: [], list: [
      project('calm', 'Pass', [member('dev')]), project('paper', 'Pass', [member('dev', 'file')]),
      project('half', 'Incomplete', [member('dev')], { reason: 'policy_unreadable' }), project('tidy', 'Pass', [member('dev'), member('web')]),
      project('stack', 'Fail', [member('dev'), member('web')], { checks: [
        { check: 'route', from: 'dev', to: 'web', port: 80, listed: true, found: 'Blocked', result: 'Fail', note: '' }] }),
    ] }
  })
  await button('Refresh').click()
  await button('Show All 5 Projects').waitFor({ state: 'detached' })
  await page.locator('[data-focus="projects p-stack"]').waitFor()
  const section = key => dialog.locator('.related', { has: page.locator(`[data-section=${key}]`) })
  return {
    page, errors, button, dialog, section,
    row: key => page.locator('.machines').locator(`[data-focus="machines ${key}"]`),
    press: name => dialog.getByRole('button', { name, exact: true }).click(),
    heading: name => dialog.getByRole('heading', { name, exact: true, level: 2 }).waitFor(),
    names: key => section(key).locator('tbody .name').evaluateAll(els => els.map(el => el.textContent)),
    calls: () => page.evaluate(() => window.calls.slice()),
    reread: async change => {
      await page.evaluate(change)
      await page.evaluate(() => document.querySelector('[aria-label=Refresh]').click())
      await page.locator('article[aria-busy=false]').waitFor()
    },
  }
}

test('a machine shows its projects and connections without another request', async t => {
  const app = await open(t)
  const { page, dialog, section, names, press, heading } = app
  await app.row('dev').click()
  await dialog.getByText('Policy Protections').waitFor()
  const before = await app.calls()
  // Those that need attention come first. A policy file is not the machine.
  assert.deepEqual(await names('projects'), ['stack', 'half', 'calm'])
  assert.match(await section('projects').innerText(), /1 of 1 rule failed[^]*A policy cannot be read/)
  assert.deepEqual(await names('routes'), ['To web on port 80', 'From research on port 5432', 'From This Host on port 22'])
  await press('Show All 4 Projects')
  await press('Show All 5 Connections')
  assert.deepEqual(await names('projects'), ['stack', 'half', 'calm', 'tidy'])
  assert.deepEqual((await names('routes')).slice(3), ['To itself on port 9000', 'To api.lab on port 443'])
  await section('projects').locator('summary').click()
  await section('projects').locator('summary').click()
  await press('Show Fewer Projects')
  assert.deepEqual(await app.calls(), before)
  // Nothing is cut off in a small window.
  await page.setViewportSize({ width: 740, height: 520 })
  assert.ok(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth))

  // A caller that is not available has no link, although a machine has its name.
  await press('From research on port 5432')
  await heading('research to dev')
  assert.equal(await dialog.locator('[data-focus="ends from"]').count(), 0)
  await dialog.locator('[data-focus="ends to"]').waitFor()
  await page.keyboard.press('Escape')
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' })
  await app.row('research').click()
  await dialog.getByText('No route of this host uses this machine.').waitFor()
  await dialog.getByText('No project of this account has this machine.').waitFor()
  assert.deepEqual(app.errors, [])
})

test('Back returns to the row of a longer list, and a cycle does not grow', async t => {
  const app = await open(t)
  const { page, dialog, press, heading, section, names } = app
  const focused = key => page.locator(`[data-focus="${key}"]:focus`).waitFor()
  await app.row('dev').click()
  await press('Show All 5 Connections')
  await section('projects').locator('summary').click()
  await press('To api.lab on port 443')
  await heading('dev to api.lab')
  await page.keyboard.press('Escape')
  await focused('routes dev api.lab 443')
  assert.equal((await names('routes')).length, 5)
  assert.equal(await section('projects').evaluate(el => el.open), false)

  // Machine, route, other machine, project and the first machine again.
  await press('To web on port 80')
  await press('Web Server')
  await heading('Web Server')
  await press('stack')
  await heading('Project stack')
  await dialog.locator('[data-focus="members dev"]').click()
  await heading('Development')
  assert.equal(await page.getByRole('button', { name: /^Back to/ }).count(), 0)
  await focused('routes dev web 80')
  assert.equal(await page.locator('dialog').count(), 1)
  await page.keyboard.press('Escape')
  await page.locator('dialog').waitFor({ state: 'detached' })
  await focused('machines dev')
  assert.deepEqual(app.errors, [])
})

test('a list that Scuro did not return or complete is not shown as empty', async t => {
  const app = await open(t)
  const { dialog, section, names, reread } = app
  await app.row('dev').click()
  await reread(() => {
    window.reply.inventory.routes = window.reply.inventory.routes.slice(0, 1)
    Object.assign(window.reply.inventory.summary.find(s => s.resource === 'Routes'), { complete: false, problem: 'Some policies cannot be read' })
    window.reply.projects = { issues: ['Only the first 200 projects were read'], list: [{ ...window.reply.projects.list[0], ref: 'x', status: 'Invalid', members: [] }] }
  })
  await section('routes').getByText('Incomplete list').waitFor()
  await section('routes').getByText('Some policies cannot be read').waitFor()
  assert.deepEqual(await names('routes'), ['From This Host on port 22'])
  await section('projects').getByText(/first 200 projects.*cannot read one project/).waitFor()
  assert.equal(await dialog.getByText('No project of this account').count(), 0)
  await reread(() => { window.reply.inventory.routes = null; window.reply.projects = null; window.reply.projectError = 'Unknown command' })
  for (const key of ['projects', 'routes']) await section(key).getByText('Unavailable', { exact: true }).waitFor()
  await section('projects').getByText('Unknown command').waitFor()
  assert.equal(await dialog.getByText(/^No (project|route) of/).count(), 0)
  assert.deepEqual(app.errors, [])
})

test('a machine that was started here is still the same step', async t => {
  const app = await open(t)
  const { page, dialog, press, heading } = app
  await page.evaluate(() => {
    window.answers.StartMachine = () => new Promise(done => { window.finish = done })
  })
  await app.row('web').click()
  await press('Start')
  await press('From dev on port 80')
  await heading('dev to web')
  await page.evaluate(() => {
    Object.assign(window.reply.machines[2], { ref: 'web-1', state: 'running', actions: ['terminal', 'stop'] })
    window.finish({ status: 'done', message: 'Web Server started.', name: 'web' })
  })
  await dialog.getByText('web · running').waitFor()
  await press('Back to Web Server')
  await heading('Web Server')
  await dialog.getByText('SSH not checked').waitFor()
  assert.equal(await dialog.getByText(/replaced/).count(), 0)
  // A replacement from outside needs a new selection.
  await press('From dev on port 80')
  await app.reread(() => { window.reply.machines[2].ref = 'web-2' })
  await press('Back to Web Server')
  await page.locator('dialog').waitFor({ state: 'detached' })
  await page.getByText('Web Server restarted or was replaced. Select it again').waitFor()
  const calls = await app.calls()
  assert.equal(calls.filter(c => c.startsWith('StartMachine')).length, 1)
  assert.equal(calls.filter(c => c.startsWith('CheckSSH')).length, 0)
  assert.deepEqual(app.errors, [])
})
