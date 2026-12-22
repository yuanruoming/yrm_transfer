// crypto.randomUUID needs HTTPS, getRandomValues does not.
export function randomId() {
  return [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join('')
}

// iPads call themselves Macintosh but have a touch screen.
export const isPhone = /Android|iPhone|iPad|Mobi/i.test(navigator.userAgent)
  || (/Macintosh/.test(navigator.userAgent) && navigator.maxTouchPoints > 1)

function loadId() {
  try {
    let id = localStorage.getItem('device_id')
    if (!id) localStorage.setItem('device_id', (id = randomId()))
    return id
  } catch {
    return randomId() // storage is blocked: only known until the page closes
  }
}

export const device = { deviceId: loadId(), deviceKind: isPhone ? 'phone' : 'computer' }
