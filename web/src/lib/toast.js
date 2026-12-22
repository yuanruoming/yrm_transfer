import { reactive } from 'vue'

export const toast = reactive({ text: '', error: false, undo: null })
let timer = 0

export function hideToast() {
  clearTimeout(timer)
  toast.text = ''
  toast.undo = null
}

export function showToast(text, { error = false, undo = null } = {}) {
  clearTimeout(timer)
  Object.assign(toast, { text, error, undo })
  timer = setTimeout(hideToast, undo || error ? 5000 : 1800)
}

export const showError = (err) => showToast(err.message, { error: true })
