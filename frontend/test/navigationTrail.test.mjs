import { test } from 'node:test'
import assert from 'node:assert/strict'
import { depth, enter, lost, nearest, machineFrame, peerFrame, projectFrame, routeFrame, storageFrame, relabel, renamed } from '../src/navigation.ts'

const vm = (name, ref = name + '-1') => ({ name, ref, label: '' })
const web = { from: 'dev', to: 'web', port: 80, status: 'Blocked' }
const read = more => ({
  machines: [vm('dev'), vm('web')], projects: { list: [{ ref: 'p1', name: 'stack' }], issues: [] },
  inventory: {
    routes: [web], vaults: [{ ref: 'v1', name: 'dev' }], disks: [], peers: [{ ref: 'h1', name: 'lab' }],
    summary: ['Routes', 'Vaults', 'Disks', 'Peers'].map(resource => ({ resource, complete: true })),
  }, ...more,
})
const partial = (key, rows) => {
  const data = read()
  data.inventory[key] = rows
  for (const row of data.inventory.summary) row.complete = false
  return data
}
const build = (...items) => items.reduce((trail, item, i) => enter(trail, item, i + 1, { focus: 'link ' + i, scroll: i }), [])

test('a trail remembers where each step was left, and returns to an item it has', () => {
  const project = projectFrame({ ref: 'p1', name: 'stack' })
  const trail = build(project, routeFrame(web), machineFrame(vm('web')))
  assert.deepEqual(trail.map(f => [f.kind, f.left, f.focus]), [['project', true, 'link 1'], ['route', true, 'link 2'], ['machine', false, '']])
  const again = enter(trail, project, 9, { focus: 'other' })
  assert.deepEqual(again.map(f => [f.id, f.focus]), [[1, 'link 1']])
  // A vault and a disk can have the same reference.
  assert.equal(build(storageFrame('vault', { ref: 'x', name: 'dev' }), storageFrame('disk', { ref: 'x', name: 'dev' })).length, 2)
  assert.equal(storageFrame('vault', { ref: 'x', name: 'dev' }).label, 'Vault of dev')
  assert.equal(storageFrame('image', { ref: 'x', name: 'dev' }).label, 'Image dev')
})

test('a long trail keeps its latest steps', () => {
  const trail = build(...Array.from({ length: depth + 4 }, (_, i) => machineFrame(vm('vm' + i))))
  assert.equal(trail.length, depth)
  assert.equal(trail[0].key, 'vm4')
  assert.equal(trail.at(-1).key, 'vm' + (depth + 3))
})

test('a return needs the same boot of a machine and one match', () => {
  const frame = machineFrame(vm('web'))
  assert.equal(lost(frame, read(), true), '')
  const replaced = read({ machines: [vm('web', 'web-2')] })
  assert.match(lost(frame, replaced, true), /restarted or was replaced/)
  assert.equal(lost(frame, replaced, false), '', 'the inspector gives its own warning')
  assert.match(lost(frame, read({ machines: [vm('web'), vm('web')] }), true), /more than one/)
  assert.match(lost(machineFrame(vm('web', '')), read({ machines: [vm('web', '')] }), true), /cannot confirm/)
  assert.match(lost(frame, read({ machines: [] }), true), /no longer listed/)
  assert.match(lost(routeFrame(web), partial('routes', [web, web]), true), /more than one/)
})

test('a new label also names the steps of the same machine', () => {
  const trail = [
    { id: 1, kind: 'machine', key: 'dev', ref: 'dev-1', label: 'Development' }, { id: 2, kind: 'project', key: 'dev', ref: '', label: 'Project dev' },
    { id: 3, kind: 'machine', key: 'web', ref: 'web-0', label: 'Web Server' },
  ]
  const now = [{ name: 'dev', ref: 'dev-1', label: 'Lab' }, { name: 'web', ref: 'web-1', label: 'Another' }]
  assert.deepEqual(relabel(trail, now).map(f => f.label), ['Lab', 'Project dev', 'Web Server'])
  assert.deepEqual(relabel(trail, null), trail)
})

test('a new name of a project moves its step to the new reference', () => {
  const trail = build(projectFrame({ ref: 'p1', name: 'stack' }), machineFrame(vm('dev')))
  const now = renamed(trail, 'p1', { ref: 'p2', name: 'store' })
  assert.deepEqual(now.map(f => [f.id, f.key, f.label, f.focus]), [[1, 'p2', 'Project store', 'link 1'], [2, 'dev', 'dev', '']])
  assert.deepEqual(renamed(trail, 'p9', { ref: 'p2', name: 'store' }), trail)
})

test('a list that is missing or incomplete does not prove that an item is gone', () => {
  const project = projectFrame({ ref: 'p1', name: 'stack' }), vault = storageFrame('vault', { ref: 'v1', name: 'dev' })
  for (const [frame, data] of [
    [project, read({ projects: null })], [machineFrame(vm('web')), read({ machines: null })],
    [routeFrame(web), read({ inventory: null })], [vault, partial('vaults', null)], [vault, undefined],
  ]) assert.match(lost(frame, data, true), /did not return its list/)
  for (const [frame, data] of [
    [project, read({ projects: { list: [], issues: ['Unreadable'] } })], [routeFrame(web), partial('routes', [])], [vault, partial('vaults', [])],
  ]) assert.match(lost(frame, data, true), /incomplete/)
  assert.match(lost(project, read({ projects: { list: [], issues: [] } }), true), /no longer listed/)
  assert.match(lost(vault, read({ inventory: { ...read().inventory, vaults: [] } }), true), /another one replaced it/)
  const peer = peerFrame({ ref: 'h1', name: 'lab' })
  assert.equal(lost(peer, read(), true), '')
  assert.match(lost(peer, read({ inventory: { ...read().inventory, peers: [{ ref: 'h2', name: 'lab' }] } }), true), /Paired host lab is no longer listed, or another one replaced it/)
})

test('a return passes over items that cannot be shown, and gives the first reason', () => {
  const trail = build(projectFrame({ ref: 'p1', name: 'stack' }), routeFrame(web), machineFrame(vm('web')))
  const data = read({ machines: [], inventory: { ...read().inventory, routes: [] } })
  const found = nearest(trail, data, true)
  assert.deepEqual(found.trail.map(f => f.kind), ['project'])
  assert.match(found.note, /^web is no longer listed/)
  assert.deepEqual(nearest(trail, undefined).trail, [])
  // The machine on screen can start again. A return to it cannot.
  const restarted = read({ machines: [vm('web', 'web-2')] })
  assert.equal(nearest(trail, restarted, true).trail.length, 3)
  assert.equal(nearest(trail, restarted).trail.length, 2)
})
