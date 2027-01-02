import { test } from 'node:test'
import assert from 'node:assert/strict'
import { byProject, entries, menuOf, search, slots } from '../src/finder.ts'

const vm = (name, label = '', more = {}) => ({ name, label, ref: name + '-1', state: 'running', actions: ['terminal', 'copy', 'stop', 'restart', 'pause', 'edit', 'label'], ...more })
const project = (name, members, status = 'Pass') => ({ ref: 'p-' + name, name, status, members: members.map(m => typeof m === 'string' ? { name: m, kind: 'vm' } : m) })
const read = (machines, projects = [], routes = [], issues = []) => ({ machines, projects: projects && { list: projects, issues }, inventory: { routes } })
const lines = list => list.map(e => (e.label + ' ' + e.detail).trim())

test('a menu has only what Go lists for the machine, in one order', () => {
  assert.deepEqual(menuOf(vm('dev')), [['open', 'terminal', 'copy'], ['stop', 'restart', 'pause'], ['edit', 'label']])
  assert.deepEqual(menuOf(vm('web', '', { actions: ['remove', 'label', 'start'] })), [['open'], ['start'], ['label'], ['remove']])
  assert.deepEqual(menuOf(vm('odd', '', { actions: [] })), [['open']])
})

test('the details keep a place for each action in every state', () => {
  const flat = m => slots(m).flat()
  const running = flat(vm('dev')), stopped = flat(vm('dev', '', { actions: ['start', 'edit', 'remove'] })), paused = flat(vm('dev', '', { actions: ['resume', 'stop'] }))
  assert.deepEqual(running, ['terminal', 'copy', 'logs', 'stop', 'restart', 'pause', 'block-network', 'edit', 'save', 'label', 'remove'])
  assert.deepEqual(stopped, running.with(3, 'start'))
  assert.deepEqual(paused, running.with(5, 'resume'))
  assert.deepEqual(flat(vm('cut', '', { actions: ['stop', 'restore-network'] })), running.with(6, 'restore-network'))
  assert.deepEqual(menuOf(vm('dev', '', { actions: ['watch', 'logs', 'pause', 'block-network'] })), [['open', 'watch', 'logs'], ['pause', 'block-network']])
  assert.deepEqual(flat(vm('old', '', { actions: ['logs', 'console', 'stop'] })).slice(0, 4), ['terminal', 'console', 'copy', 'logs'])
  assert.deepEqual(slots(vm('odd', '', { actions: [] })), [])
})

test('Find matches every word and puts the closest name first', () => {
  const data = read([vm('dev', 'Development'), vm('web', 'Web Server', { actions: ['start'] }), vm('old-dev')], [project('devices', ['dev'])],
    [{ from: 'web', to: 'dev', port: 8080, status: 'Blocked' }, { from: 'host', to: 'dev', port: 22, status: 'Allowed' }])
  const all = entries(data, [{ name: 'refresh', label: 'Refresh', key: 'Ctrl+R' }], false)
  assert.equal(new Set(all.map(e => e.id)).size, all.length)

  assert.deepEqual(lines(search(all, '  ')).slice(0, 6), ['Development dev', 'Web Server web', 'old-dev', 'devices Pass', 'Refresh Ctrl+R', 'Home 1'])
  assert.ok(search(all, '').every(e => e.kind !== 'Route'))
  assert.equal(lines(search(all, 'dev'))[0], 'Development dev')
  assert.equal(lines(search(all, 'old-dev'))[0], 'old-dev')
  assert.equal(lines(search(all, 'STOP   dev'))[0], 'Stop Development')
  assert.deepEqual(lines(search(all, 'start web')), ['Start Web Server'])
  assert.deepEqual(lines(search(all, '8080')), ['web to dev:8080 Blocked'])
  assert.deepEqual(lines(search(all, 'this host 22')), ['This Host to dev:22 Allowed'])
  assert.deepEqual(search(all, 'vaults').map(e => e.goal), [{ to: 'screen', page: 'Assets', section: 'Vaults' }])
  assert.deepEqual(search(all, 'dev nothing'), [])
})

test('a change waits for the one that runs, and the rest does not', () => {
  const all = entries(read([vm('dev')]), [], true)
  assert.deepEqual(all.filter(e => e.waits).map(e => e.goal.command), ['stop', 'restart', 'pause', 'edit', 'label'])
  assert.ok(entries(undefined, [], false).every(e => e.kind === 'Screen'))
})

test('a machine is in each of its projects, and a missing project is not denied', () => {
  const machines = [vm('dev'), vm('web'), vm('solo')]
  const groups = (projects, issues) => byProject(machines, read(machines, projects, [], issues)).map(g => g.label + ': ' + g.rows.map(m => m.name))
  const list = [project('stack 10', ['web', 'dev', 'gone']), project('stack 2', ['dev', { name: 'web', kind: 'file' }]), project('empty', [])]
  assert.deepEqual(groups(list, []), ['stack 2: dev', 'stack 10: dev,web', 'No Project: solo'])
  assert.deepEqual(groups(list, ['one file cannot be read']).at(-1), 'No Known Project: solo')
  assert.deepEqual(groups([project('bad', [], 'Invalid')], []), ['No Known Project: dev,web,solo'])
})

test('rows that Scuro lists twice have an ID each', () => {
  const twice = { from: 'web', to: 'dev', port: 8080, status: 'Blocked' }
  const all = entries(read([vm('dev'), vm('dev')], [], [twice, twice, twice]), [], false)
  assert.equal(new Set(all.map(e => e.id)).size, all.length)
})

test('a list of projects that is missing does not say that a machine has none', () => {
  const machines = [vm('dev')]
  assert.deepEqual(byProject(machines, read(machines, null)).map(g => g.label), ['No Known Project'])
})
