const HOUR = 3600e3
const DAY = 24 * HOUR

export function ago(ts, now) {
  const m = Math.floor((now - ts) / 60e3)
  if (m < 1) return 'Just now'
  if (m < 60) return `${m} min ago`
  if (m < 1440) return `${Math.floor(m / 60)} h ago`
  const d = Math.floor(m / 1440)
  return d === 1 ? '1 day ago' : `${d} days ago`
}

export function dayName(ts, now) {
  const n = Math.round((new Date(now).setHours(0, 0, 0, 0) - new Date(ts).setHours(0, 0, 0, 0)) / DAY)
  if (n <= 0) return 'Today'
  if (n === 1) return 'Yesterday'
  return new Date(ts).toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' })
}

// Only worth a mention on the last day.
export function expiry(expiresAt, now) {
  if (!expiresAt || expiresAt - now >= DAY) return ''
  return `Deleted in ${Math.max(1, Math.round((expiresAt - now) / HOUR))} h`
}

export function bytes(n) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < 4) {
    n /= 1024
    i++
  }
  return `${n < 10 ? Number(n.toFixed(1)) : Math.round(n)} ${units[i]}`
}

// Position in a video: 1:05, 1:02:03
export function clock(seconds) {
  const s = Math.floor(seconds)
  const two = (n) => String(n).padStart(2, '0')
  const h = Math.floor(s / 3600)
  const m = Math.floor(s / 60) % 60
  return `${h ? `${h}:${two(m)}` : m}:${two(s % 60)}`
}
