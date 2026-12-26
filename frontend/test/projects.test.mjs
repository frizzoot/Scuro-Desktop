import { test } from 'node:test'
import assert from 'node:assert/strict'
import { desktop, inView } from './fixture.mjs'

const outcome = extra => ({ status: 'done', message: '', name: '', plan: null, removal: null, comparison: null, deletion: null, project: null, ...extra })
const review = extra => ({
  error: '', token: 'token-1', action: 'connect', project: 'stack', member: '', from: '', to: '', port: 0,
  listed: [], policies: [], blocked: [], stays: [], unknown: [], also: [], machines: null, files: null, more_files: false, folder: false, ...extra,
})

async function open(t, name = 'stack') {
  const { page, errors } = await desktop(t)
  await page.setViewportSize({ width: 1120, height: 760 })
  const dialog = page.getByRole('dialog')
  const button = name => dialog.getByRole('button', { name, exact: true })
  await page.evaluate(() => {
    const member = (name, kind = 'vm', file = '') => ({ name, kind, file, problem: '' })
    const rule = (from, to, port, listed, found, result) => ({ check: 'route', from, to, port, listed, found, result, note: '' })
    window.reply.machines[1].actions = ['resume', 'stop', 'edit', 'label']
    window.reply.projects.list = [
      { ref: 'p-stack', name: 'stack', status: 'Fail', reason: '', problem: '', routes: 2, members: [member('dev'), member('web'), member('cache', 'file', 'cache.json')], checks: [
        rule('dev', 'web', 443, true, 'Agreed', 'Pass'), rule('web', 'dev', 8080, true, 'Blocked', 'Fail'), rule('dev', 'api.lab', 443, false, 'Remote', 'Fail'),
        { check: 'host_exec', from: 'host', to: 'dev', port: 0, listed: false, found: 'On', result: 'Fail', note: '' }] },
      { ref: 'p-lab', name: 'lab', status: 'Incomplete', reason: 'no_members', problem: '', routes: 0, members: [], checks: [] },
      { ref: 'p-old', name: 'old', status: 'Invalid', reason: '', problem: 'version: must be 1', routes: 0, members: [], checks: [] },
    ]
    window.requests = []
    window.answers.PreviewProject = q => { window.requests.push(q); return window.review }
  })
  await page.keyboard.press('F5')
  if (name) await page.getByRole('button', { name, exact: true }).click()
  return {
    page, errors, dialog, button,
    question: dialog.getByRole('alertdialog'),
    prepare: next => page.evaluate(next => { window.review = next }, next),
    requests: () => page.evaluate(() => window.requests.splice(0)),
    // The host answers more slowly than a double click, and then lists the change.
    answer: async (binding, result, change = () => {}) => {
      await page.evaluate('window.change = ' + change)
      await page.evaluate(({ binding, result }) => {
        window.answers[binding] = async () => {
          await new Promise(next => setTimeout(next, 400))
          window.change(window.reply.projects.list)
          return result
        }
      }, { binding, result })
    },
    calls: () => page.evaluate(() => window.calls.filter(c => /^(ApplyProject|CreateProject|RenameProject)/.test(c))),
    focused: locator => locator.and(page.locator(':focus')).waitFor(),
  }
}
const request = extra => ({ action: '', ref: 'p-stack', machine: '', member: '', from: '', to: '', port: 0, ...extra })

test('connect two machines after a review of both policies', async t => {
  const { page, errors, dialog, button, question, prepare, requests, answer, calls, focused } = await open(t)
  await button('Connect Machines').click()
  await focused(dialog.getByLabel('From'))
  assert.deepEqual(await dialog.getByLabel('To').locator('option').allTextContents(), ['Development (dev)', 'Web Server (web)', 'cache'])
  const next = button('Review Changes')
  for (const port of ['', '0', '65536', '1.5']) {
    await dialog.getByLabel('Port').fill(port)
    assert.ok(await next.isDisabled(), port)
  }
  await dialog.getByLabel('Port').fill('5432')
  await dialog.getByLabel('To').selectOption('dev')
  await dialog.getByText('Select two different machines.').waitFor()
  assert.ok(await next.isDisabled())
  await dialog.getByLabel('From').selectOption('web')

  // A refusal stays with the form.
  await prepare(review({ error: 'Cannot change the policy of web. <b>Not saved</b>', token: '' }))
  await next.click()
  await dialog.getByRole('alert').getByText('<b>Not saved</b>').waitFor()
  assert.equal(await dialog.getByLabel('Port').inputValue(), '5432')

  const route = { from: 'web', to: 'dev', port: 5432 }
  const listen = [{ kind: 'added', text: 'listen on 5432 for web' }]
  await prepare(review({
    ...route, listed: [{ kind: 'added', text: 'web to dev on port 5432' }],
    policies: [{ member: 'dev', file: '', when: 'now', changes: listen, saved: listen }, { member: 'web', file: '', when: 'next_start', changes: [{ kind: 'added', text: '<b>route</b> to dev:5432' }], saved: [] }],
  }))
  await next.click()
  await focused(question)
  assert.deepEqual(await requests(), Array(2).fill(request({ action: 'connect', ...route })))
  const text = await question.innerText()
  assert.match(text, /Connect Web Server to Development on port 5432\?/)
  assert.match(text, /Policy of Development\s+Added listen on 5432 for web\s+Now and at the next start\s+Policy of Web Server\s+Added <b>route<\/b> to dev:5432\s+At the next start\s+Project List/)
  assert.deepEqual(await calls(), [])

  await answer('ApplyProject', outcome({ message: 'The policies allow web to dev on port 5432.' }), list => { list[0].status = 'Pass' })
  await question.getByRole('button', { name: 'Connect', exact: true }).dblclick()
  // Both at once: the answer can come between two separate looks.
  await dialog.filter({ hasText: 'Connecting machines in the project stack…' }).locator('button:disabled', { hasText: 'Delete Project' }).waitFor()
  await dialog.getByText('The policies allow web to dev on port 5432.').waitFor()
  await focused(button('Connect Machines'))
  assert.equal(await question.count(), 0)
  assert.equal(await button('Accept Current Access').count(), 0) // it passes now
  assert.deepEqual(await calls(), ['ApplyProject token-1'])

  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Activity', exact: true }).click()
  await dialog.getByText('Connect Machines in Project stack').waitFor()
  await button('View Projects').click()
  await page.locator('#projects-title:focus').waitFor()
  assert.deepEqual(errors, [])
})

test('the rows of a project start their own reviews', async t => {
  const { page, errors, dialog, button, question, prepare, requests, answer, calls, focused } = await open(t)
  await button('Development').waitFor()
  await dialog.getByText('cache.json').waitFor()
  const cases = [
    ['Disconnect dev to web on port 443', { action: 'disconnect', from: 'dev', to: 'web', port: 443 }, 'Disconnect Development to Web Server on port 443?'],
    ['Disconnect dev to api.lab on port 443', { action: 'disconnect', from: 'dev', to: 'api.lab', port: 443 }, 'Disconnect Development to api.lab on port 443?'],
    ['Connect web to dev on port 8080', { action: 'connect', from: 'web', to: 'dev', port: 8080 }, 'Connect Web Server to Development on port 8080?'],
    ['Accept Current Access', { action: 'accept' }, 'Accept the current access in stack?'],
    ['Remove cache', { action: 'remove', member: 'cache' }, 'Remove cache from stack?'],
  ]
  for (const [control, q, title] of cases) {
    await prepare(review(q))
    await button(control).click()
    await question.getByText(title).waitFor()
    assert.deepEqual(await requests(), [request(q)])
    await question.getByRole('button', { name: 'Cancel' }).click()
    await focused(button(control))
  }
  // Only a route that both members should have can be connected.
  assert.deepEqual(await dialog.locator('.act').getByRole('button', { name: /^Connect/ }).count(), 1)

  await prepare(review({ action: 'remove', member: 'dev', stays: ['dev to web on port 443', 'Host commands in dev'], also: ['lab'], unknown: ['<b>db</b>: a policy cannot be read'] }))
  await button('Remove Development').click()
  assert.match(await question.innerText(), /Access That Stays\s+dev to web on port 443\s+Host commands in dev\s+Also in Projects\s+lab\s+Unknown\s+<b>db<\/b>/)
  // The project changed in the meantime. Nothing was sent, and the new review replaces the old one.
  await answer('ApplyProject', outcome({ status: 'changed', message: 'Review the change again.', project: review({ action: 'remove', member: 'dev', token: 'token-2' }) }))
  await question.getByRole('button', { name: 'Remove from Project' }).click()
  await dialog.getByText('Review the change again.').waitFor()
  assert.doesNotMatch(await question.innerText(), /Host commands/)
  await answer('ApplyProject', outcome({ message: 'dev is no longer in the project stack.' }), list => list[0].members.shift())
  await question.getByRole('button', { name: 'Remove from Project' }).click()
  await dialog.getByText('dev is no longer in the project stack.').waitFor()
  assert.equal(await button('Development').count(), 0)
  assert.deepEqual(await calls(), ['ApplyProject token-1', 'ApplyProject token-2'])

  // Without a token there is nothing to apply.
  await prepare(review({ action: 'accept', token: '' }))
  await button('Accept Current Access').click()
  await question.getByText('Nothing to change').waitFor()
  assert.deepEqual(await question.getByRole('button').allInnerTexts(), ['Close Review'])
  await prepare(review({ error: 'Update Scuro, then try again.', token: '' }))
  await button('Accept Current Access').click()
  await dialog.getByRole('alert').getByText('Update Scuro').waitFor()
  await page.evaluate(() => { window.answers.PreviewProject = () => { throw new Error() } })
  await button('Accept Current Access').click()
  await dialog.getByRole('alert').getByText('Desktop could not read the review.').waitFor()
  assert.deepEqual(errors, [])
})

test('create a project, add a machine, rename it and delete it', async t => {
  const { page, errors, dialog, button, question, prepare, requests, answer, calls, focused } = await open(t, '')
  await page.getByRole('button', { name: 'New Project' }).click()
  const name = dialog.getByLabel('Name', { exact: true })
  const create = button('Create Project')
  for (const text of ['', 'Demo', 'my demo', 'demo-', '1demo', '-json']) {
    await name.fill(text)
    assert.ok(await create.isDisabled(), text)
  }
  await name.fill('stack')
  await dialog.getByText('A project with this name exists.').waitFor()
  assert.ok(await create.isDisabled())
  await name.fill(' demo ')
  await answer('CreateProject', outcome({ status: 'rejected', message: 'A project named demo exists.' }))
  await create.click()
  await dialog.getByText('A project named demo exists.').waitFor()
  await focused(name)
  await answer('CreateProject', outcome({ message: 'The project demo was created.' }), list => list.push({ ...list[1], ref: 'p-demo', name: 'demo', members: [] }))
  await name.press('Enter')
  await dialog.getByRole('heading', { name: 'Project demo' }).waitFor()
  await dialog.getByText('Add the machines that work together.').waitFor()
  assert.equal(await button('Connect Machines').count(), 0)
  assert.deepEqual(await calls(), Array(2).fill('CreateProject demo'))

  await button('Add Machine').click()
  assert.deepEqual(await dialog.getByLabel('Machine').locator('option').allTextContents(), ['Development (dev)', 'Research (research)', 'Web Server (web)'])
  await dialog.getByLabel('Machine').selectOption('web-0')
  await prepare(review({ action: 'add', project: 'demo', member: 'web', listed: [{ kind: 'added', text: 'web to db on port 5432' }], blocked: ['dev to web on port 443: web is not running'] }))
  await button('Review Changes').click()
  await question.getByText('Add Web Server to demo?').waitFor()
  assert.deepEqual(await requests(), [request({ action: 'add', ref: 'p-demo', machine: 'web-0' })])
  await answer('ApplyProject', outcome({ message: 'Web Server is in the project demo.' }), list => list[3].members.push({ name: 'web', kind: 'vm', file: '', problem: '' }))
  await question.getByRole('button', { name: 'Add Machine' }).click()
  await button('Web Server').waitFor()
  await button('Add Machine').click()
  assert.deepEqual(await dialog.getByLabel('Machine').locator('option').allTextContents(), ['Development (dev)', 'Research (research)'])
  await button('Cancel').click()
  await focused(button('Add Machine'))

  // A new name gives the project another reference. Its details stay open.
  await button('Rename').click()
  assert.equal(await name.inputValue(), 'demo')
  assert.ok(await button('Save Name').isDisabled())
  await name.fill('store')
  await answer('RenameProject', outcome({ status: 'rejected', message: 'A project named store exists.' }))
  await button('Save Name').click()
  await dialog.getByText('A project named store exists.').waitFor()
  assert.equal(await name.inputValue(), 'store')
  await answer('RenameProject', outcome({ message: 'The project demo is now store.' }), list => Object.assign(list[3], { name: 'store', ref: 'p-store' }))
  await button('Save Name').click()
  await dialog.getByRole('heading', { name: 'Project store' }).waitFor()
  await dialog.getByText('The project demo is now store.').waitFor()
  await focused(button('Rename'))
  await button('Web Server').click()
  await button('Back to Project store').click()
  await dialog.getByRole('heading', { name: 'Project store' }).waitFor()

  await prepare(review({ action: 'delete', project: 'store', machines: ['web'], files: ['notes/', 'plan.json'], more_files: true, stays: ['web to db on port 5432'] }))
  await button('Delete Project').click()
  assert.match(await question.innerText(), /You cannot undo this\.[^]*Machines That Stay\s+Web Server\s+Files That Stay\s+notes\/\s+plan.json\s+More files\s+Access That Stays\s+web to db on port 5432/)
  await answer('ApplyProject', outcome({ message: 'The project store was deleted.' }), list => list.pop())
  await question.getByRole('button', { name: 'Delete Project' }).click()
  await dialog.waitFor({ state: 'detached' })
  await page.getByRole('region', { name: 'Notifications' }).getByText('The project store was deleted.').waitFor()
  assert.equal(await page.getByRole('button', { name: 'store', exact: true }).count(), 0)
  assert.deepEqual((await calls()).slice(2), ['ApplyProject token-1', 'RenameProject p-demo store', 'RenameProject p-demo store', 'ApplyProject token-1'])
  assert.deepEqual(errors, [])
})

test('a project that Scuro cannot read can only be deleted, and a lost reply is never sent again', async t => {
  const { page, errors, dialog, button, question, prepare, calls } = await open(t, 'old')
  assert.deepEqual(await dialog.locator('.commands button').allInnerTexts(), ['Delete Project'])
  await prepare(review({ action: 'delete', project: 'old', machines: [], files: [], folder: true, unknown: ['Scuro cannot read the project file, so its members are not known.'] }))
  await button('Delete Project').click()
  await question.getByText('its members are not known').waitFor()
  assert.equal(await question.getByText('Files That Stay').count(), 0)
  await page.evaluate(() => { window.answers.ApplyProject = async () => { throw new Error() } })
  await question.getByRole('button', { name: 'Delete Project' }).click()
  await dialog.waitFor({ state: 'detached' })
  await page.getByRole('alert').getByText('The result is not confirmed.').waitFor()
  assert.deepEqual(await calls(), ['ApplyProject token-1'])
  await page.getByRole('button', { name: 'Activity', exact: true }).click()
  await dialog.getByText('Delete Project old').waitFor()
  await dialog.getByText('Unconfirmed').waitFor()
  assert.deepEqual(errors, [])
})

test('a project fits its window, and Escape leaves a review without a change', async t => {
  const { page, errors, dialog, button, question, prepare, calls } = await open(t)
  await prepare(review({ action: 'delete', machines: ['dev', 'web', 'cache'], files: ['x'.repeat(200)], stays: Array(5).fill('dev to web on port 443') }))
  for (const [width, height] of [[1120, 760], [740, 520]]) {
    await page.setViewportSize({ width, height })
    assert.ok(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth))
    // A name and a state stay on one line.
    assert.ok(await dialog.locator('td .name, td .state').evaluateAll(cells => cells.length > 5 && cells.every(cell => cell.offsetHeight < 30)), String(width))
    // The actions are at the side and do not move when the details scroll.
    assert.deepEqual(await dialog.locator('.commands button').allInnerTexts(), ['Add Machine', 'Connect Machines', 'Accept Current Access', 'Rename', 'Delete Project'])
    const top = () => button('Add Machine').evaluate(el => el.getBoundingClientRect().top)
    const before = await top()
    await dialog.evaluate(el => el.scrollTo(0, 60))
    assert.ok(Math.abs(await top() - before) <= 8, String(width))
    await button('Delete Project').click()
    await question.waitFor()
    assert.ok(await inView(question.getByRole('button', { name: 'Cancel' })), 'The question is out of view')
    assert.ok(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth))
    assert.ok(Math.abs(await top() - before) <= 8, String(width))
    await question.getByRole('button', { name: 'Cancel' }).click()
  }
  await button('Delete Project').click()
  await question.waitFor()
  await page.keyboard.press('Escape')
  await dialog.waitFor({ state: 'detached' })
  assert.deepEqual(await calls(), [])
  assert.deepEqual(errors, [])
})
