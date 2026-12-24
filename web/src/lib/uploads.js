import { reactive } from 'vue'
import { api, getToken } from './api'
import { randomId } from './device'
import { apply, own } from './timeline'
import { sendVideoThumb } from './videoThumb'

// Files go one at a time and in chunks. After a broken connection the server says how much
// it has and the upload continues from there. Choosing the same file again after the page
// was closed does the same, because its id is remembered.
const CHUNK = 16 * 1024 * 1024
const STALL = 60 * 1000 // no progress for this long: the connection is dead
const MAX_REFUSED = 5

// state: queued | uploading | waiting (connection lost) | error; finished ones leave the list
export const uploads = reactive([])
let seq = 0
let running = false

const memoryKey = (f) => `upload:${f.name}:${f.size}:${f.lastModified}`
function remember(file, id) {
  try {
    if (id) localStorage.setItem(memoryKey(file), id)
    else localStorage.removeItem(memoryKey(file))
  } catch { /* storage is blocked: no continuing after a reload */ }
}
function recall(file) {
  try {
    return localStorage.getItem(memoryKey(file))
  } catch {
    return null
  }
}

export function addUploads(files) {
  for (const file of files) {
    let clientId = recall(file)
    if (!clientId || uploads.some((u) => u.clientId === clientId)) clientId = randomId()
    uploads.push({ key: ++seq, file, name: file.name, size: file.size, clientId, id: 0, createdAt: Date.now(), started: false, pictured: false, sent: 0, speed: 0, speedAt: 0, state: 'queued', error: '', canceled: false, xhr: null })
  }
  pump()
}

async function pump() {
  if (running) return
  running = true
  for (let u; (u = uploads.find((x) => x.state === 'queued'));) await run(u)
  running = false
}

// Waits, but not longer than it takes the network or the page to come back.
const pause = (ms) => new Promise((resolve) => {
  const done = () => {
    clearTimeout(timer)
    window.removeEventListener('online', done)
    document.removeEventListener('visibilitychange', done)
    resolve()
  }
  const timer = setTimeout(done, ms)
  window.addEventListener('online', done)
  document.addEventListener('visibilitychange', done)
})

const isOffline = (e) => e.offline || [408, 502, 503, 504].includes(e.status)

async function run(u) {
  let failures = 0
  let refused = 0
  while (!u.canceled) {
    u.state = 'uploading'
    try {
      own.add(u.clientId)
      remember(u.file, u.clientId)
      let it = await api('POST', '/api/uploads', { clientId: u.clientId, name: u.name, mime: u.file.type, size: u.size, resume: u.started })
      u.id = it.id
      u.createdAt = it.createdAt
      u.started = true
      if (it.kind === 'video' && !it.ready && !u.pictured) {
        u.pictured = true
        await sendVideoThumb(u.id, u.file) // first, so that it is there when the video is complete
      }
      while (!it.ready && !u.canceled) {
        u.sent = it.received
        it = await sendChunk(u, it.received)
        failures = refused = 0
      }
      if (u.canceled) break
      remember(u.file, null)
      leave(u)
      apply(it)
      return
    } catch (e) {
      if (u.canceled) break
      u.speed = 0
      if (e.status === 404) {
        // Cancelled on another device, or the remembered id is used up.
        const wasStarted = u.started
        Object.assign(u, { clientId: randomId(), id: 0, started: false, pictured: false, sent: 0 })
        remember(u.file, null)
        if (!wasStarted && ++refused <= MAX_REFUSED) continue
        return fail(u, 'Canceled on another device')
      }
      // 409: out of step. 403: the session is new, asking to start again gets its token.
      if ([403, 409].includes(e.status) && ++refused <= MAX_REFUSED) continue
      if (e.status === 401) api('GET', '/api/storage').catch(() => {}) // shows the login page
      if (!isOffline(e)) return fail(u, e.message)
      u.state = 'waiting'
      await pause(Math.min(2 ** failures++, 30) * 1000)
    }
  }
  // Again: it may have been created after the cancel.
  if (u.id) api('DELETE', `/api/items/${u.id}`).catch(() => {})
}

function fail(u, message) {
  u.state = 'error'
  u.error = message
}

function leave(u) {
  const i = uploads.findIndex((x) => x.key === u.key)
  if (i >= 0) uploads.splice(i, 1)
}

function sendChunk(u, offset) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    u.xhr = xhr
    const started = performance.now()
    let stall = 0
    const alive = () => {
      clearTimeout(stall)
      stall = setTimeout(() => xhr.abort(), STALL)
    }
    xhr.open('PUT', `/api/uploads/${u.id}?offset=${offset}`)
    xhr.setRequestHeader('X-CSRF-Token', getToken())
    xhr.setRequestHeader('Content-Type', 'application/octet-stream')
    xhr.upload.onprogress = (e) => {
      alive()
      u.sent = offset + e.loaded
      const now = performance.now()
      if (now - started < 300 || now - u.speedAt < 1000) return // once a second is readable
      u.speedAt = now
      u.speed = e.loaded / (now - started) * 1000
    }
    xhr.onloadend = () => clearTimeout(stall)
    xhr.onload = () => {
      let data = {}
      try { data = JSON.parse(xhr.responseText) } catch { /* a proxy's error page */ }
      if (xhr.status === 200 && data.id) return resolve(data)
      const msg = data.error || `Upload failed (${xhr.status})`
      reject(Object.assign(new Error(msg[0].toUpperCase() + msg.slice(1)), { status: xhr.status }))
    }
    xhr.onerror = xhr.onabort = () => reject(Object.assign(new Error('Connection lost'), { offline: true }))
    alive()
    xhr.send(u.file.slice(offset, offset + CHUNK))
  })
}

export function cancelUpload(u) {
  u.canceled = true
  remember(u.file, null)
  leave(u)
  u.xhr?.abort()
  if (u.id) api('DELETE', `/api/items/${u.id}`).catch(() => {})
}

export function retryUpload(u) {
  u.state = 'queued'
  u.error = ''
  pump()
}

window.addEventListener('beforeunload', (e) => {
  if (uploads.some((u) => u.state !== 'error')) e.preventDefault()
})
