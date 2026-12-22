// crypto.randomUUID needs HTTPS, getRandomValues does not.
export function randomId() {
  return [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join('')
}

// iPads call themselves Macintosh but have a touch screen.
export const isPhone = /Android|iPhone|iPad|Mobi/i.test(navigator.userAgent)
  || (/Macintosh/.test(navigator.userAgent) && navigator.maxTouchPoints > 1)
