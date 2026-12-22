<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { dayName } from '../lib/time'
import { loadMore, timeline } from '../lib/timeline'
import Composer from './Composer.vue'
import Icon from './Icon.vue'
import ItemMenu from './ItemMenu.vue'
import ItemRow from './ItemRow.vue'

const emit = defineEmits(['settings'])
const FILTERS = { all: 'All', text: 'Text', link: 'Links', pin: 'Pinned' }
const PINS = 2 // on top of the full list, the others are one tap away

const scroller = ref(null)
const menu = ref(null) // { item, at }
const now = ref(Date.now())
const timer = setInterval(() => { now.value = Date.now() }, 30e3)
onBeforeUnmount(() => clearInterval(timer))

const pins = computed(() => timeline.filter === 'all' && !timeline.search ? timeline.list.pins.slice(0, PINS) : timeline.list.pins)
const days = computed(() => {
  const out = []
  for (const item of timeline.list.items) {
    const name = dayName(item.createdAt, now.value)
    if (out.at(-1)?.name !== name) out.push({ name, items: [] })
    out.at(-1).items.push(item)
  }
  return out
})
const empty = computed(() => timeline.loaded && !timeline.list.pins.length && !timeline.list.items.length && !timeline.list.hasMore)

function fill() {
  const el = scroller.value
  if (el && el.scrollTop + el.clientHeight > el.scrollHeight - 400) loadMore()
}
// After deletions the loaded part may no longer fill the window.
watch(() => timeline.list, () => nextTick(fill))

const toTop = () => nextTick(() => { if (scroller.value) scroller.value.scrollTop = 0 })
watch(() => [timeline.filter, timeline.search], toTop)

function onSent() {
  timeline.filter = 'all' // otherwise what was just sent could stay hidden
  timeline.search = ''
  toTop()
}
const reload = () => location.reload()
</script>
<template>
  <main class="page">
    <header class="top">
      <img src="/favicon.svg" alt="" width="30" height="30" />
      <h1>Transfer</h1>
      <button class="ico" aria-label="Settings" @click="emit('settings')"><Icon name="settings" /></button>
    </header>
    <input v-model="timeline.search" class="field search" type="search" placeholder="Search" aria-label="Search" />
    <nav class="chips">
      <button v-for="(label, key) in FILTERS" :key="key" :class="{ on: timeline.filter === key }" :aria-pressed="timeline.filter === key" @click="timeline.filter = key">{{ label }}</button>
    </nav>
    <div v-if="timeline.offline" class="note warn" role="status">No connection, trying again…</div>
    <div v-else-if="timeline.updated" class="note"><span>A new version is ready</span><button class="btn pri" @click="reload">Reload</button></div>

    <div ref="scroller" class="scroll list" @scroll.passive="fill">
      <template v-if="pins.length">
        <h2>Pinned<button v-if="pins.length < timeline.list.pins.length" @click="timeline.filter = 'pin'">Show all {{ timeline.list.pins.length }}</button></h2>
        <ItemRow v-for="it in pins" :key="it.id" :item="it" :now="now" :arrived="timeline.arrived.has(it.id)" @menu="menu = { item: it, at: $event }" />
      </template>
      <template v-for="day in days" :key="day.name">
        <h2>{{ day.name }}</h2>
        <ItemRow v-for="it in day.items" :key="it.id" :item="it" :now="now" :arrived="timeline.arrived.has(it.id)" @menu="menu = { item: it, at: $event }" />
      </template>
      <p v-if="empty" class="empty">{{ timeline.search ? 'Nothing found' : 'Nothing here yet' }}</p>
    </div>

    <Composer @sent="onSent" />
    <ItemMenu v-if="menu" :item="menu.item" :at="menu.at" @close="menu = null" />
  </main>
</template>
