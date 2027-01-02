import { test } from 'node:test'
import assert from 'node:assert/strict'
import { resources } from '../src/desktop.ts'
import { classify } from '../src/readStatus.ts'

function view(change = () => {}) {
  const data = {
    stale: false, target: { kind: 'linux', distribution: '', user: 'dev', uid: 1000, name: '', address: '', port: 0, fingerprint: '' }, targetError: null, version: 'v1',
    machines: [], doctor: { os: 'Linux', kernel: '6', ok: true, findings: [] }, projects: { list: [], issues: [] }, upgrades: { outdated: 0, items: [] },
    inventory: { summary: resources.map(r => ({ resource: r.name, complete: true, scope: 'Own', problem: '' })), ...Object.fromEntries(resources.map(r => [r.key, []])) },
    inventoryError: '', machineError: '', hostError: '', projectError: '', upgradeError: '',
  }
  change(data)
  return classify(data, '')
}
const row = (d, name) => d.inventory.summary.find(s => s.resource === name)
const labels = read => read.gaps.map(g => [g.reason, ...g.sections.map(s => s.label)])

test('findings do not make a complete read partial', () => {
  assert.equal(view().state, 'complete')
  assert.equal(view(d => {
    d.doctor.ok = false
    d.doctor.findings = [{ level: 'error', message: 'KVM is missing' }]
    d.inventory.routes = [{ status: 'Blocked' }]
    d.inventory.policies = [{ valid: false }]
    d.projects.list = [{ status: 'Fail' }]
    d.upgrades = { outdated: 1, items: [{ component: 'kernel', name: 'cpu', state: 'outdated' }] }
    for (const s of d.inventory.summary) s.scope = 'Mixed'
  }).state, 'complete')
})

test('a list without a confirmed total is never complete', () => {
  for (const change of [
    d => { row(d, 'Vaults').complete = false },
    d => { d.inventory.vaults = null },
    d => { delete d.inventory.vaults },
    d => { d.inventory.summary = d.inventory.summary.filter(s => s.resource !== 'Vaults') },
    d => { d.inventory.summary.push({ resource: 'Vaults', complete: false, scope: 'Own', problem: '' }) },
  ]) {
    const read = view(change)
    assert.equal(read.state, 'partial')
    assert.deepEqual(read.gaps.flatMap(g => g.sections).map(s => [s.label, s.page, s.tab]), [['Vaults', 'Assets', 'Vaults']])
    assert.ok(read.gaps[0].reason)
  }
  assert.equal(view(d => { d.inventory.summary = null }).gaps[0].sections.length, resources.length)
})

test('sections with one cause share its reason', () => {
  const read = view(d => {
    for (const name of ['Routes', 'Host Access']) Object.assign(row(d, name), { complete: false, problem: 'Daemon busy' })
    d.projects.issues = ['one.json: unreadable', 'two.json: unreadable']
    d.doctor = null
    d.hostError = 'x'.repeat(500)
  })
  assert.deepEqual(labels(read).slice(0, 2), [['Daemon busy', 'Routes', 'Host Access'], ['one.json: unreadable (1 more on Home)', 'Projects']])
  assert.equal([...read.gaps[2].reason].length, 300)
  // The fallback supplies the machines. Nothing is said about each list.
  assert.deepEqual(labels(view(d => { d.inventory = null; d.inventoryError = 'Old report' })), [['Old report', 'Inventory']])
})

test('a read without usable data has one cause', () => {
  const failed = (read, cause) => assert.deepEqual(read, { state: 'failed', cause, gaps: [] })
  failed(classify(undefined, 'No desktop'), 'No desktop')
  failed(view(d => { d.targetError = { kind: 'retry', message: 'No account' } }), 'No account')
  failed(view(d => { d.version = ''; d.machineError = 'Scuro is missing' }), 'Scuro is missing')
  failed(view(d => { d.machines = d.inventory = d.doctor = d.projects = null; d.machineError = 'Timeout' }), 'Timeout')
  assert.equal(view(d => { d.machines = d.inventory = d.projects = null }).state, 'partial')
})
