<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { isPhone, randomId } from '../lib/device'
import { sendText } from '../lib/timeline'
import { showError, showToast } from '../lib/toast'
import Icon from './Icon.vue'

const emit = defineEmits(['sent'])
const box = ref(null)
const text = ref('')
const busy = ref(false)
// Browsers only let a page read the clipboard over HTTPS.
const canRead = window.isSecureContext && !!navigator.clipboard?.readText
let attempt = null // { text, id }: sending the same text again after an error is a retry

watch(text, async () => {
  await nextTick()
  box.value.style.height = ''
  box.value.style.height = `${Math.min(130, box.value.scrollHeight)}px`
})

async function send() {
  if (busy.value || !text.value.trim()) return
  if (attempt?.text !== text.value) attempt = { text: text.value, id: randomId() }
  busy.value = true
  try {
    await sendText(attempt.id, attempt.text)
    attempt = null
    text.value = ''
    emit('sent')
  } catch (err) {
    showError(err) // the text stays in the box
  } finally {
    busy.value = false
  }
}

function insert(more) {
  const { selectionStart: a, selectionEnd: b } = box.value
  text.value = text.value.slice(0, a) + more + text.value.slice(b)
  box.value.focus()
}

async function paste() {
  try {
    const t = await navigator.clipboard.readText()
    if (t) insert(t)
    else showToast('The clipboard has no text')
  } catch {
    showToast('The browser did not allow reading the clipboard', { error: true })
  }
}

// On a computer Enter sends; Shift+Enter, and Enter on a phone, start a new line.
function onEnter(e) {
  if (isPhone || e.shiftKey || e.isComposing) return
  e.preventDefault()
  send()
}

// Ctrl+V anywhere on the page.
function onPaste(e) {
  if (e.target.closest?.('input, textarea') || document.querySelector('.veil')) return
  const t = e.clipboardData?.getData('text/plain')
  if (!t) return
  e.preventDefault()
  insert(t)
}
onMounted(() => {
  document.addEventListener('paste', onPaste)
  if (!isPhone) box.value.focus()
})
onBeforeUnmount(() => document.removeEventListener('paste', onPaste))
</script>
<template>
  <form class="composer" @submit.prevent="send">
    <textarea ref="box" v-model="text" rows="1" :readonly="busy" placeholder="Type or paste" aria-label="Message" @keydown.enter="onEnter"></textarea>
    <button v-if="canRead" type="button" class="ico" aria-label="Paste from clipboard" @click="paste"><Icon name="paste" /></button>
    <button class="btn pri" :disabled="busy || !text.trim()">Send</button>
  </form>
</template>
