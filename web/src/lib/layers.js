import { onBeforeUnmount, onMounted } from 'vue'

// Open menus and dialogs, the top one last. Esc closes the top one, and so does the Back
// button of a phone where the browser supports CloseWatcher (Chrome).
const stack = []
let watcher = null

function arm() {
  if (watcher || !stack.length || !('CloseWatcher' in window)) return
  watcher = new CloseWatcher()
  watcher.onclose = () => {
    watcher = null // one press uses it up
    stack.at(-1)?.()
    setTimeout(arm)
  }
}

export function useLayer(close) {
  onMounted(() => {
    stack.push(close)
    arm()
  })
  onBeforeUnmount(() => {
    stack.splice(stack.lastIndexOf(close), 1)
    if (!stack.length) {
      watcher?.destroy()
      watcher = null
    }
  })
}

export function installLayers() {
  if ('CloseWatcher' in window) return // it handles Esc as well
  window.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') stack.at(-1)?.()
  })
}
