import assert from 'node:assert/strict'
import test from 'node:test'
import { appendPage, fromPage, put, without, withUploads } from './list.js'
import { ago, bytes, clock, dayName, expiry } from './time.js'

const item = (id, more = {}) => ({ id, kind: 'text', text: `Note ${id}`, pinnedAt: null, ...more })
const ids = (l) => l.items.map((i) => i.id)

test('a new item goes on top, a changed one stays in its place', () => {
  let l = fromPage({ pins: [], items: [item(3), item(1)], hasMore: false })
  l = put(l, item(4), 'all', '')
  l = put(l, item(1, { text: 'changed' }), 'all', '')
  assert.deepEqual(ids(l), [4, 3, 1])
  assert.equal(l.items[2].text, 'changed')
})

test('filter and search also apply to items that arrive', () => {
  const l = fromPage({ pins: [], items: [], hasMore: false })
  assert.deepEqual(ids(put(l, item(1), 'link', '')), [])
  assert.deepEqual(ids(put(l, item(1), 'file', '')), [])
  assert.deepEqual(ids(put(l, item(1, { kind: 'video' }), 'file', '')), [1])
  assert.deepEqual(ids(put(l, item(1), 'all', 'nOTE')), [1])
  assert.deepEqual(ids(put(l, item(1), 'all', 'other')), [])
})

test('pin and unpin move an item between the two parts', () => {
  let l = fromPage({ pins: [], items: [item(2), item(1)], hasMore: false })
  l = put(l, item(1, { pinnedAt: 10 }), 'all', '')
  l = put(l, item(2, { pinnedAt: 20 }), 'all', '')
  assert.deepEqual(l.pins.map((i) => i.id), [2, 1])
  l = put(l, item(1), 'all', '')
  assert.deepEqual([l.pins.length, ids(l)], [1, [1]])
  assert.equal(put(l, item(2), 'pin', '').pins.length, 0)
})

test('no gap and no duplicate when an old item is unpinned before its page is loaded', () => {
  let l = fromPage({ pins: [], items: [item(9), item(8)], hasMore: true })
  l = put(l, item(2), 'all', '')
  assert.deepEqual(ids(l), [9, 8])
  l = appendPage(l, { items: [item(8), item(7), item(2)], hasMore: false })
  assert.deepEqual(ids(l), [9, 8, 7, 2])
})

test('removing the oldest loaded item keeps the place to continue from', () => {
  const l = without(fromPage({ pins: [], items: [item(9), item(8)], hasMore: true }), 8)
  assert.equal(l.cursor, 8)
})

test('an upload stays in its place when it completes', () => {
  const up = (key, id) => ({ key, id, clientId: `u${key}`, createdAt: 0 })
  const keys = (items, ups) => withUploads(items, ups).map((r) => r.key)
  const old = { ...item(5), clientId: 'old' }
  const done = { ...item(6), clientId: 'u1' }
  const before = ['u3', 'u2', 'u1', 'old']
  assert.deepEqual(keys([old], [up(1, 0), up(2, 0), up(3, 0)]), before)
  assert.deepEqual(keys([done, old], [up(1, 6), up(2, 0), up(3, 0)]), before) // reported early: not twice
  assert.deepEqual(keys([done, old], [up(2, 7), up(3, 0)]), before)
})

test('times', () => {
  const now = new Date(2026, 11, 22, 1).getTime()
  assert.equal(ago(now - 59e3, now), 'Just now')
  assert.equal(ago(now - 25 * 3600e3, now), '1 day ago')
  assert.equal(dayName(now - 2 * 3600e3, now), 'Yesterday')
  assert.equal(dayName(now + 1000, now), 'Today')
  assert.equal(expiry(null, now), '')
  assert.deepEqual([0, 1023, 1024, 1536 * 1024, 20 * 1024 ** 3].map(bytes), ['0 B', '1023 B', '1 KB', '1.5 MB', '20 GB'])
  assert.equal(expiry(now + 3 * 3600e3, now), 'Deleted in 3 h')
})

test('video position', () => {
  assert.deepEqual([0, 65.9, 3723].map(clock), ['0:00', '1:05', '1:02:03'])
})
