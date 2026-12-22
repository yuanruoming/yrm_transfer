import { copyText } from './clipboard'
import { showToast } from './toast'

// Browsers only let a page put pictures on the clipboard over HTTPS.
export const canCopyImage = window.isSecureContext && !!navigator.clipboard?.write && 'ClipboardItem' in window

export const fileUrl = (it, download) => `/api/items/${it.id}/file${download ? '?download' : ''}`

// The clipboard only takes PNG.
async function toPng(it) {
  const res = await fetch(fileUrl(it))
  if (!res.ok) throw new Error('not loaded')
  const blob = await res.blob()
  if (blob.type === 'image/png') return blob
  const bitmap = await createImageBitmap(blob)
  const canvas = Object.assign(document.createElement('canvas'), { width: bitmap.width, height: bitmap.height })
  canvas.getContext('2d').drawImage(bitmap, 0, 0)
  bitmap.close()
  return new Promise((ok, fail) => canvas.toBlob((b) => (b ? ok(b) : fail(new Error('not converted'))), 'image/png'))
}

export async function copyItem(it) {
  let ok
  if (it.kind === 'image') {
    // The promise goes in directly: after waiting for it, Safari no longer allows copying.
    ok = await navigator.clipboard.write([new ClipboardItem({ 'image/png': toPng(it) })]).then(() => true, () => false)
  } else {
    ok = await copyText(it.text)
  }
  showToast(ok ? 'Copied' : 'Could not copy', { error: !ok })
}
