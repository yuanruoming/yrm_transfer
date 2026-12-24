<script setup>
import { computed, ref } from 'vue'
import { isFile } from '../lib/list'
import { canCopyImage, copyItem, fileUrl } from '../lib/media'
import { ago, bytes, expiry } from '../lib/time'
import Icon from './Icon.vue'

const props = defineProps({ item: Object, now: Number, arrived: Boolean })
const emit = defineEmits(['menu', 'view'])
const open = ref(false)
const noThumb = ref(false)
const soon = computed(() => expiry(props.item.expiresAt, props.now))
const viewable = computed(() => props.item.ready && ['image', 'video'].includes(props.item.kind))
const downloads = computed(() => isFile(props.item) && !(props.item.kind === 'image' && canCopyImage))
// Being uploaded by another device.
const percent = computed(() => Math.floor(props.item.received / props.item.size * 100))
const stopped = computed(() => !props.item.active || props.now - props.item.seenAt > 45e3)

const selecting = () => !!window.getSelection()?.toString()

function onText() {
  if (!viewable.value && !selecting()) open.value = !open.value
}

// Photos and videos open from anywhere on the row.
function onRow(e) {
  if (viewable.value && !selecting() && !e.target.closest('a, button')) emit('view')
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
  <article class="item" :class="{ arrived, viewable }" @click="onRow" @contextmenu="onContext">
    <button v-if="viewable" class="kind" :aria-label="`Open ${item.text}`" @click="emit('view')">
      <template v-if="!noThumb">
        <img :src="`/api/items/${item.id}/thumb`" alt="" loading="lazy" draggable="false" @error="noThumb = true" />
        <Icon v-if="item.kind === 'video'" name="play" />
      </template>
      <Icon v-else :name="item.kind" />
    </button>
    <span v-else class="kind"><Icon :name="item.kind" /></span>
    <div class="body">
      <a v-if="item.kind === 'link'" class="text link" :href="item.text" target="_blank" rel="noopener noreferrer">{{ item.text }}</a>
      <div v-else class="text" :class="{ open }" @click="onText">{{ item.text }}</div>
      <template v-if="!item.ready">
        <div class="bar"><div :style="{ width: `${percent}%` }"></div></div>
        <div class="meta"><span>{{ percent }}% of {{ bytes(item.size) }}</span><span v-if="stopped" class="warn-t">Upload stopped</span></div>
      </template>
      <div v-else class="meta"><span v-if="isFile(item)">{{ bytes(item.size) }}</span><span>{{ ago(item.createdAt, now) }}</span><span v-if="soon" class="soon">{{ soon }}</span></div>
    </div>
    <template v-if="item.ready">
      <a v-if="downloads" class="ico pri" :href="fileUrl(item, true)" download aria-label="Download"><Icon name="download" /></a>
      <button v-else class="ico pri" aria-label="Copy" @click="copyItem(item)"><Icon name="copy" /></button>
    </template>
    <button class="ico" :class="{ only: !item.ready }" aria-label="More" aria-haspopup="menu" @click="onMore"><Icon name="more" /></button>
  </article>
</template>
