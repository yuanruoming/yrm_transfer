<script setup>
import { computed, ref } from 'vue'
import { copyText } from '../lib/clipboard'
import { device } from '../lib/device'
import { ago, expiry } from '../lib/time'
import { showToast } from '../lib/toast'
import Icon from './Icon.vue'

const props = defineProps({ item: Object, now: Number, arrived: Boolean })
const emit = defineEmits(['menu'])
const open = ref(false)
const from = computed(() => props.item.deviceId === device.deviceId ? 'This device' : props.item.deviceKind === 'phone' ? 'Phone' : 'Computer')
const soon = computed(() => expiry(props.item.expiresAt, props.now))

async function copy() {
  const ok = await copyText(props.item.text)
  showToast(ok ? 'Copied' : 'Could not copy', { error: !ok })
}

const selecting = () => !!window.getSelection()?.toString()

function toggle() {
  if (!selecting()) open.value = !open.value
}

function onContext(e) {
  if (selecting()) return // the browser's own menu, to copy the selected part
  e.preventDefault()
  emit('menu', { x: e.clientX, y: e.clientY })
}

function onMore(e) {
  const r = e.currentTarget.getBoundingClientRect()
  emit('menu', { x: r.right, y: r.bottom + 4 })
}
</script>
<template>
  <article class="item" :class="{ arrived }" @contextmenu="onContext">
    <span class="kind"><Icon :name="item.kind" /></span>
    <div class="body">
      <a v-if="item.kind === 'link'" class="text link" :href="item.text" target="_blank" rel="noopener noreferrer">{{ item.text }}</a>
      <div v-else class="text" :class="{ open }" @click="toggle">{{ item.text }}</div>
      <div class="meta"><span>{{ from }}</span><span>{{ ago(item.createdAt, now) }}</span><span v-if="soon" class="soon">{{ soon }}</span></div>
    </div>
    <button class="ico pri" aria-label="Copy" @click="copy"><Icon name="copy" /></button>
    <button class="ico" aria-label="More" aria-haspopup="menu" @click="onMore"><Icon name="more" /></button>
  </article>
</template>
