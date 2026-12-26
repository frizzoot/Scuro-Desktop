import { test } from 'node:test'
import assert from 'node:assert/strict'
import { relate } from '../src/relations.ts'
import { enter, follow, lost, machineFrame } from '../src/navigation.ts'

const vm = (name, more) => ({ name, ref: name + '-1', label: '', ...more })
const route = (from, to, port, status = 'Allowed', more) => ({ from, to, port, status, note: '', fix: '', fix_vm: '', unavailable: '', ...more })
const member = (name, kind = 'vm') => ({ name, kind, file: '', problem: '' })
const project = (name, members, more) => ({ ref: 'p-' + name, name, status: 'Pass', reason: '', problem: '', routes: 0, checks: [], members, ...more })
const read = ({ machines = [], routes = [], projects = [], issues = [], complete = true, problem = '' }) => ({
  machines, projects: projects && { list: projects, issues }, projectError: '', inventoryError: '',
  inventory: { routes, summary: [{ resource: 'Routes', complete, scope: '', problem }] },
})
const names = list => list.rows.map(p => p.name)
const lines = list => list.rows.map(r => r.from + '>' + r.to)

test('hostnames join the lists, and labels and policy files do not', () => {
  const machines = [vm('dev', { label: 'Same' }), vm('web', { label: 'Same' }), vm('host')]
  const r = relate(read({ machines, routes: [route('host', 'dev', 22), route('dev', 'web', 80)], projects: [
    project('both', [member('dev'), member('web'), member('dev')]), project('file', [member('dev', 'file')]), project('label', [member('Same')]),
  ] }))
  assert.deepEqual(names(r.projects(machines[0])), ['both'])
  assert.deepEqual(names(r.projects(machines[1])), ['both'])
  assert.equal(r.machine('Same'), undefined)
  assert.equal(r.machine('host'), undefined, 'a route uses this name for the host')
  assert.equal(r.end(route('host', 'dev', 22), 'from'), undefined)
})

test('each route counts once for a machine, in its own direction', () => {
  const dev = vm('dev'), web = vm('web')
  const r = relate(read({ machines: [dev, web], routes: [
    route('dev', 'dev', 1), route('dev', 'web', 2), route('web', 'dev', 3), route('dev', 'web.lab', 4, 'Remote'), route('lab/web', 'dev', 5, 'Remote'),
  ] }))
  assert.deepEqual(lines(r.routes(dev)), ['dev>dev', 'dev>web', 'web>dev', 'dev>web.lab', 'lab/web>dev'])
  assert.deepEqual(lines(r.routes(web)), ['dev>web', 'web>dev'])
  assert.equal(r.end(route('dev', 'web.lab', 4, 'Remote'), 'to'), undefined)
})

test('an unavailable end is never joined to a machine with that name', () => {
  const dev = vm('dev'), web = vm('web')
  const hidden = route('dev', 'web', 80, 'Unavailable', { unavailable: 'to' })
  const r = relate(read({ machines: [dev, web], routes: [hidden] }))
  assert.equal(r.end(hidden, 'to'), undefined)
  assert.equal(r.end(hidden, 'from'), dev)
  assert.equal(r.routes(dev).rows.length, 1)
  assert.deepEqual(r.routes(web), { rows: [], problem: '' })
})

test('a machine that is not safe to identify has no relations', () => {
  const twice = [vm('dev'), vm('dev', { ref: 'dev-2' })], unsafe = vm('web', { ref: '' })
  const r = relate(read({ machines: [...twice, unsafe], routes: [route('dev', 'web', 80)], projects: [project('a', [member('dev'), member('web')])] }))
  for (const m of [...twice, unsafe]) for (const list of [r.projects(m), r.routes(m)]) {
    assert.equal(list.rows, undefined)
    assert.match(list.problem, /cannot identify/)
  }
})

test('missing and incomplete lists are not empty lists', () => {
  const dev = vm('dev')
  const none = relate(read({ machines: [dev], routes: null, projects: null, complete: false, problem: 'No access' }))
  assert.deepEqual(none.routes(dev), { rows: undefined, problem: 'No access' })
  assert.match(none.projects(dev).problem, /did not return/)
  assert.equal(none.projects(dev).rows, undefined)
  const part = relate(read({ machines: [dev], complete: false, issues: ['Only 200 projects were read'], projects: [project('bad', [], { status: 'Invalid' })] }))
  assert.deepEqual(part.routes(dev), { rows: [], problem: 'Scuro could not confirm the total.' })
  assert.deepEqual(part.projects(dev).rows, [])
  assert.match(part.projects(dev).problem, /Only 200.*cannot read one project/)
  assert.deepEqual(relate(read({ machines: [dev] })).projects(dev), { rows: [], problem: '' })
})

test('a rule leads to a route only if both reads agree', () => {
  const web = route('dev', 'web', 80, 'Blocked'), p = project('a', [member('dev'), member('web')])
  const rule = more => ({ check: 'route', from: 'dev', to: 'web', port: 80, listed: true, found: 'Blocked', result: 'Fail', note: '', ...more })
  const r = relate(read({ routes: [web] }))
  assert.equal(r.blocked(rule(), p), web)
  for (const more of [{ from: 'web', to: 'dev' }, { port: 81 }, { found: 'None' }, { check: 'host_exec' }]) assert.equal(r.blocked(rule(more), p), undefined)
  assert.equal(r.blocked(rule(), project('a', [member('dev'), member('web', 'file')])), undefined)
  assert.equal(relate(read({ routes: [{ ...web, status: 'Allowed' }] })).blocked(rule(), p), undefined)
  assert.equal(relate(read({ routes: [web, { ...web }] })).blocked(rule(), p), undefined)
})

test('a large report is joined once, without a search for each row', () => {
  let reads = 0
  const machines = Array.from({ length: 1000 }, (_, i) => vm('m' + i))
  const routes = Array.from({ length: 5000 }, (_, i) => Object.defineProperty(route('', 'm' + i % 1000, i), 'from', { get: () => (reads++, 'm' + i % 7) }))
  const r = relate(read({ machines, routes }))
  const built = reads
  assert.ok(built <= routes.length * 5)
  assert.equal(machines.reduce((n, m) => n + r.routes(m).rows.length, 0), 10000 - routes.filter((_, i) => i % 7 === i % 1000).length)
  assert.equal(reads, built)
})

test('a change from Desktop keeps the earlier step of that machine', () => {
  const dev = vm('dev'), now = vm('dev', { ref: 'dev-2' })
  const trail = enter(enter([], machineFrame(dev), 1), { kind: 'project', key: 'p', ref: '', label: 'P' }, 2, { ref: 'dev-1' })
  assert.match(lost(trail[0], read({ machines: [now] }), true), /was replaced/)
  assert.equal(lost(follow(trail, dev, [now])[0], read({ machines: [now] }), true), '')
  // Only the machine that was changed, and only if it is clear which one it is.
  assert.equal(follow(trail, vm('dev', { ref: 'other' }), [now])[0].ref, 'dev-1')
  assert.equal(follow(trail, dev, [now, now])[0].ref, 'dev-1')
  assert.equal(follow(trail, dev, null)[0].ref, 'dev-1')
})
