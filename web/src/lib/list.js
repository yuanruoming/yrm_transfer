// The loaded part of the timeline: { pins, items, hasMore, cursor }. cursor is the oldest
// loaded id; it is kept apart because items below it can come and go by pin and unpin.

export const isFile = (it) => ['image', 'video', 'file'].includes(it.kind)

export function matches(it, filter, search) {
  if (filter === 'pin' && !it.pinnedAt) return false
  if (filter === 'file' && !isFile(it)) return false
  if ((filter === 'text' || filter === 'link') && it.kind !== filter) return false
  return !search || it.text.toLowerCase().includes(search.toLowerCase())
}

export function fromPage(page) {
  return { ...page, cursor: page.items.at(-1)?.id ?? 0 }
}

export function appendPage(list, page) {
  const known = new Set(list.items.map((i) => i.id))
  const items = [...list.items, ...page.items.filter((i) => !known.has(i.id))].sort((a, b) => b.id - a.id)
  return { pins: list.pins, items, hasMore: page.hasMore, cursor: page.items.at(-1)?.id ?? list.cursor }
}

export function without(list, id) {
  return { ...list, pins: list.pins.filter((i) => i.id !== id), items: list.items.filter((i) => i.id !== id) }
}

// withUploads puts this page's uploads where their finished items will be, so that nothing
// moves when one completes. Returns [{ key, id, createdAt, item | upload }], newest first.
export function withUploads(items, uploads) {
  const mine = new Set(uploads.map((u) => u.clientId)) // the server reports them as items as well
  const rows = items.filter((i) => !mine.has(i.clientId))
    .map((item) => ({ key: item.clientId, id: item.id, createdAt: item.createdAt, item }))
  // The ones still waiting get the next ids, in the order they were added.
  for (const u of uploads) rows.push({ key: u.clientId, id: u.id || Infinity, seq: u.key, createdAt: u.createdAt, upload: u })
  return rows.sort((a, b) => (a.id === b.id ? b.seq - a.seq : b.id - a.id))
}

// put adds a new item or replaces a changed one, wherever it belongs now.
export function put(list, it, filter, search) {
  const out = without(list, it.id)
  if (!matches(it, filter, search)) return out
  if (it.pinnedAt) out.pins = [...out.pins, it].sort((a, b) => b.pinnedAt - a.pinnedAt || b.id - a.id)
  // Older than what is loaded: it comes with its page.
  else if (!out.hasMore || it.id > out.cursor) out.items = [...out.items, it].sort((a, b) => b.id - a.id)
  return out
}
