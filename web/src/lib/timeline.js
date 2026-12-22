import { reactive, watch } from 'vue'
import { api } from './api'
import { isPhone } from './device'
import { appendPage, fromPage, put, without } from './list'

export const timeline = reactive({
  filter: 'all',
  search: '',
  list: { pins: [], items: [], hasMore: false, cursor: 0 },
  loaded: false,
  loadingMore: false,
  offline: false,
  updated: false, // the server runs a newer version than this page
  arrived: new Set(), // just came in from another device, highlighted for a moment
})

// Ids made by this page, to tell what comes from another device.
export const own = new Set()

let events = null
let running = false
let version = ''
let request = 0 // answers to older requests are dropped
let changes = 0 // counts live changes, to notice one that came in during a request
let retryTimer = 0
let offlineTimer = 0

const query = (more) => new URLSearchParams({ filter: timeline.filter, q: timeline.search, ...more })

async function load(limit = 50) {
  const mine = ++request
  for (;;) {
    const before = changes
    const page = await api('GET', `/api/items?${query({ limit })}`)
    if (mine !== request) return
    if (before !== changes) continue // the answer may be older than the change
    for (const it of page.items) it.seenAt = Date.now()
    timeline.list = fromPage(page)
    timeline.loaded = true
    return
  }
}

export async function loadMore() {
  if (timeline.loadingMore || !timeline.list.hasMore) return
  timeline.loadingMore = true
  const mine = request
  try {
    const page = await api('GET', `/api/items?${query({ before: timeline.list.cursor })}`)
    if (mine === request) timeline.list = appendPage(timeline.list, page)
  } catch {
    // Scrolling asks again.
  } finally {
    timeline.loadingMore = false
  }
}

export function apply(it) {
  changes++
  it.seenAt = Date.now()
  timeline.list = put(timeline.list, it, timeline.filter, timeline.search)
}

function onItem(it) {
  const isNew = !own.has(it.clientId) && Date.now() - it.createdAt < 60e3
    && !timeline.list.items.some((i) => i.id === it.id) && !timeline.list.pins.some((i) => i.id === it.id)
  apply(it)
  if (!isNew) return
  timeline.arrived.add(it.id)
  setTimeout(() => timeline.arrived.delete(it.id), 1600)
}

function drop(id) {
  changes++
  timeline.list = without(timeline.list, id)
}

function onProgress({ id, received }) {
  const it = timeline.list.items.find((i) => i.id === id)
  if (it) Object.assign(it, { received, active: true, seenAt: Date.now() })
}

function connect() {
  clearTimeout(retryTimer)
  events?.close()
  events = new EventSource('/api/events')
  events.onopen = () => {
    clearTimeout(offlineTimer)
    offlineTimer = 0
    timeline.offline = false
    // Anything may have changed while there was no connection.
    load(Math.min(500, Math.max(50, timeline.list.items.length))).catch(() => {})
  }
  events.onerror = () => {
    offlineTimer ||= setTimeout(() => { timeline.offline = true }, 3000)
    if (events.readyState !== EventSource.CLOSED) return // the browser tries again by itself
    clearTimeout(retryTimer)
    retryTimer = setTimeout(() => {
      // Also finds out whether the session has ended.
      api('GET', '/api/items?limit=1').catch(() => {}).then(() => { if (running && !paused()) connect() })
    }, 3000)
  }
  events.addEventListener('hello', (e) => {
    if (JSON.parse(e.data).version !== version) timeline.updated = true
  })
  events.addEventListener('item', (e) => onItem(JSON.parse(e.data)))
  events.addEventListener('progress', (e) => onProgress(JSON.parse(e.data)))
  events.addEventListener('remove', (e) => drop(JSON.parse(e.data).id))
}

function disconnect() {
  clearTimeout(retryTimer)
  clearTimeout(offlineTimer)
  offlineTimer = 0
  events?.close()
  events = null
}

// A phone in the pocket does not need live data, it catches up when it is back.
const paused = () => isPhone && document.hidden

document.addEventListener('visibilitychange', () => {
  if (!running || !isPhone) return
  if (document.hidden) disconnect()
  else connect()
})

export function start(serverVersion) {
  running = true
  version = serverVersion
  Object.assign(timeline, { filter: 'all', search: '', loaded: false, offline: false, updated: false })
  timeline.list = { pins: [], items: [], hasMore: false, cursor: 0 }
  connect()
}

export function stop() {
  running = false
  request++
  disconnect()
}

let searchTimer = 0
watch(() => timeline.filter, () => running && load().catch(() => {}))
watch(() => timeline.search, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => running && load().catch(() => {}), 200)
})

export async function sendText(clientId, text) {
  own.add(clientId)
  apply(await api('POST', '/api/items', { clientId, text }))
}

export async function setPinned(it, pinned) {
  apply(await api('POST', `/api/items/${it.id}/pin`, { pinned }))
}

export async function removeItem(it) {
  await api('DELETE', `/api/items/${it.id}`)
  drop(it.id)
}

export async function restoreItem(it) {
  apply(await api('POST', `/api/items/${it.id}/restore`))
}
