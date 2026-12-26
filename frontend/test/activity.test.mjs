import { test } from 'node:test'
import assert from 'node:assert/strict'
import { destination, guidance, limit, record, results, subjectOf, titles } from '../src/activity.ts'

const attempt = (id, extra = {}) => ({ id, epoch: 0, action: 'stop', subject: 'lab', startedAt: 1000, ...extra })

test('keeps the newest results in the order of submission', () => {
  let entries = []
  for (let id = 1; id <= limit + 1; id++) entries = record(entries, attempt(id), 'done', 1000)
  assert.equal(entries.length, 20)
  assert.deepEqual([entries[0].id, entries.at(-1).id], [21, 2])
  // A result that arrives late keeps the place of its request.
  entries = record(record([], attempt(2), 'done', 5), attempt(1), 'unknown', 9)
  assert.deepEqual(entries.map(e => e.id), [2, 1])
})

test('records one result for each attempt, also for equal requests', () => {
  const first = record([], attempt(1), 'unknown', 2000)
  assert.equal(record(first, attempt(1), 'done', 3000), first)
  assert.equal(record(first, attempt(2), 'unknown', 2000).length, 2)
})

test('holds no text or token from a request or its result', () => {
  const [entry] = record([], attempt(1, { token: 'secret', plan: {}, message: '/home/dev' }), 'done', 2000)
  assert.deepEqual(Object.keys(entry).sort(), ['action', 'epoch', 'id', 'receivedAt', 'startedAt', 'status', 'subject'])
  for (const name of ['lab', 'my-box', 'node.1']) assert.equal(subjectOf(name), name)
  for (const name of ['', '/home/dev', '<b>x</b>', 'two words', 'a\u202eb', 'x'.repeat(64), '-rf']) assert.equal(subjectOf(name), '')
})

test('every action and status has fixed words and a destination', () => {
  for (const action of Object.keys(titles)) {
    assert.match(destination(action).label, /^View /)
    for (const status of Object.keys(results)) assert.ok(guidance({ action, status }))
  }
  assert.equal(destination('delete-disk').section, 'Disks')
  assert.equal(destination('delete-image').section, 'Images')
  assert.equal(destination('delete-project').page, 'Home')
  assert.deepEqual(Object.values(results).map(r => r.label), ['Confirmed', 'Partly Completed', 'Unconfirmed', 'Rejected', 'Review Changed', 'Not Completed', 'Cancelled'])
})
