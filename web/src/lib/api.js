let csrfToken = ''
export const getToken = () => csrfToken
let onSignedOut = () => {}

export function setSession(token) {
  csrfToken = token || ''
}

// Called when the session has ended: App shows the login page.
export function setSignedOutHandler(fn) {
  onSignedOut = fn
}

async function send(method, path, body) {
  const headers = {}
  if (body) headers['Content-Type'] = 'application/json'
  if (method !== 'GET') headers['X-CSRF-Token'] = csrfToken
  try {
    return await fetch(path, { method, headers, body: body && JSON.stringify(body), signal: AbortSignal.timeout(15000) })
  } catch {
    throw Object.assign(new Error('No connection to the server'), { offline: true })
  }
}

export async function api(method, path, body) {
  let res = await send(method, path, body)
  let data = await res.json().catch(() => ({}))
  if (res.status === 403 && data.error === 'invalid csrf token') {
    // Signed in again in another tab: the cookie is new, the token of this tab is not.
    const boot = await (await send('GET', '/api/bootstrap')).json().catch(() => ({}))
    if (boot.authenticated) {
      setSession(boot.csrfToken)
      res = await send(method, path, body)
      data = await res.json().catch(() => ({}))
    }
  }
  if (res.ok) return data
  if (res.status === 401 && !path.startsWith('/api/auth/')) onSignedOut()
  const msg = data.error || `Request failed (${res.status})`
  throw Object.assign(new Error(msg[0].toUpperCase() + msg.slice(1)), { status: res.status })
}
