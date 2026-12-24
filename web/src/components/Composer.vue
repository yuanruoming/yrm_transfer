<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { isPhone, randomId } from '../lib/device'
import { sendText } from '../lib/timeline'
import { addUploads } from '../lib/uploads'
import { showError, showToast } from '../lib/toast'
import Icon from './Icon.vue'

const props = defineProps({ large: Boolean })
const emit = defineEmits(['sent'])
const box = ref(null)
const picker = ref(null)
const text = ref('')
const busy = ref(false)
// Computers have Ctrl+V. Browsers only let a page read the clipboard over HTTPS.
const canRead = isPhone && window.isSecureContext && !!navigator.clipboard?.readText
let attempt = null // { text, id }: sending the same text again after an error is a retry

watch([text, () => props.large], async () => {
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

function sendFiles(files) {
  if (!files.length) return
  addUploads(files)
  emit('sent')
}

function onPick() {
  sendFiles([...picker.value.files])
  picker.value.value = '' // so that the same file can be chosen again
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

// Ctrl+V anywhere on the page. Office programs add a picture of the text: the text wins.
function onPaste(e) {
  if (document.querySelector('.veil')) return
  const t = e.clipboardData?.getData('text/plain')
  const files = [...(e.clipboardData?.files ?? [])]
  if (!t && files.length) {
    e.preventDefault()
    sendFiles(files)
    return
  }
  if (!t || e.target.closest?.('input, textarea')) return
  e.preventDefault()
  insert(t)
}

const dropping = ref(false)
const hasFiles = (e) => e.dataTransfer?.types.includes('Files')
function onDragOver(e) {
  if (!hasFiles(e)) return
  e.preventDefault()
  dropping.value = true
}
function onDragLeave(e) {
  if (!e.relatedTarget) dropping.value = false // left the window
}
function onDrop(e) {
  dropping.value = false
  if (!hasFiles(e)) return
  e.preventDefault()
  const items = [...e.dataTransfer.items].filter((i) => i.kind === 'file')
  const files = items.filter((i) => !i.webkitGetAsEntry?.()?.isDirectory).map((i) => i.getAsFile()).filter(Boolean)
  if (files.length < items.length) showToast('Folders cannot be sent', { error: true })
  sendFiles(files)
}
const listeners = { dragover: onDragOver, dragleave: onDragLeave, drop: onDrop }

onMounted(() => {
  for (const [name, fn] of Object.entries(listeners)) window.addEventListener(name, fn)
  document.addEventListener('paste', onPaste)
  if (!isPhone) box.value.focus()
})
onBeforeUnmount(() => {
  document.removeEventListener('paste', onPaste)
  for (const [name, fn] of Object.entries(listeners)) window.removeEventListener(name, fn)
})
</script>
<template>
  <form class="composer" @submit.prevent="send">
    <input ref="picker" type="file" multiple hidden @change="onPick" />
    <button type="button" :class="large ? 'btn add' : 'ico'" aria-label="Add photos or files" @click="picker.click()"><Icon name="plus" /><template v-if="large">Add files</template></button>
    <textarea ref="box" v-model="text" rows="1" :readonly="busy" placeholder="Type or paste" aria-label="Message" @keydown.enter="onEnter"></textarea>
    <button v-if="canRead" type="button" class="ico" aria-label="Paste from clipboard" @click="paste"><Icon name="paste" /></button>
    <button class="btn pri" :disabled="busy || !text.trim()">Send</button>
    <div v-if="dropping" class="drop">Drop to send</div>
  </form>
</template>
