import { getToken } from './api'

const SIDE = 480 // the server makes it smaller
const PATIENCE = 5000

// The server has no video decoder, so the sending browser takes a picture from the video.
// Resolves to null when it cannot play the file.
async function capture(file) {
  const video = Object.assign(document.createElement('video'), { muted: true, playsInline: true, preload: 'auto' })
  const url = URL.createObjectURL(file)
  let timer = 0
  const event = (name) => new Promise((resolve, reject) => {
    video.addEventListener(name, resolve, { once: true })
    video.addEventListener('error', reject, { once: true })
    timer = setTimeout(reject, PATIENCE)
  }).finally(() => clearTimeout(timer))
  try {
    const loaded = event('loadeddata')
    video.src = url
    await loaded
    if (!video.videoWidth) return null
    const sought = event('seeked')
    video.currentTime = Number.isFinite(video.duration) ? Math.min(1, video.duration / 2) : 0 // the first frame is often black
    await sought
    const scale = Math.min(1, SIDE / Math.max(video.videoWidth, video.videoHeight))
    const canvas = Object.assign(document.createElement('canvas'), {
      width: Math.max(1, Math.round(video.videoWidth * scale)), height: Math.max(1, Math.round(video.videoHeight * scale)),
    })
    canvas.getContext('2d').drawImage(video, 0, 0, canvas.width, canvas.height)
    return await new Promise((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.8))
  } catch {
    return null
  } finally {
    video.removeAttribute('src')
    video.load()
    URL.revokeObjectURL(url)
  }
}

// Never throws: a video without a picture is shown with an icon.
export async function sendVideoThumb(id, file) {
  const body = await capture(file)
  if (!body) return
  await fetch(`/api/items/${id}/thumb`, {
    method: 'PUT', body, headers: { 'X-CSRF-Token': getToken(), 'Content-Type': 'image/jpeg' }, signal: AbortSignal.timeout(10000),
  }).catch(() => {})
}
