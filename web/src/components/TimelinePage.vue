<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { FILTERS } from '../lib/filters'
import { withUploads } from '../lib/list'
import { dayName } from '../lib/time'
import { loadMore, timeline } from '../lib/timeline'
import { uploads } from '../lib/uploads'
import { wide } from '../lib/wide'
import Composer from './Composer.vue'
import ItemMenu from './ItemMenu.vue'
import ItemRow from './ItemRow.vue'
import UploadRow from './UploadRow.vue'
import Viewer from './Viewer.vue'

const PINS = 2 // on top of the full list, the others are one tap away

const scroller = ref(null)
const menu = ref(null) // { item, at }
const viewed = ref(null)
const now = ref(Date.now())
const timer = setInterval(() => { now.value = Date.now() }, 30e3)
onBeforeUnmount(() => clearInterval(timer))

const pins = computed(() => timeline.filter === 'all' && !timeline.search ? timeline.list.pins.slice(0, PINS) : timeline.list.pins)
const days = computed(() => {
  const out = []
  const shown = ['all', 'file'].includes(timeline.filter) && !timeline.search ? uploads : []
  for (const row of withUploads(timeline.list.items, shown)) {
    const name = dayName(row.createdAt, now.value)
    if (out.at(-1)?.name !== name) out.push({ name, rows: [] })
    out.at(-1).rows.push(row)
  }
  return out
})
const empty = computed(() => timeline.loaded && !days.value.length && !timeline.list.pins.length && !timeline.list.hasMore)
const emptyText = computed(() => {
  if (timeline.search) return 'Nothing found'
  return wide.value ? FILTERS.find((f) => f.key === timeline.filter).empty : 'Nothing here yet'
})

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
    <input v-model="timeline.search" class="field search" type="search" placeholder="Search" aria-label="Search" />
    <nav v-if="!wide" class="chips">
      <button v-for="f in FILTERS" :key="f.key" :class="{ on: timeline.filter === f.key }" :aria-pressed="timeline.filter === f.key" @click="timeline.filter = f.key">{{ f.label }}</button>
    </nav>
    <div v-if="timeline.offline" class="note warn" role="status">No connection, trying again…</div>
    <div v-else-if="timeline.updated" class="note"><span>A new version is ready</span><button class="btn pri" @click="reload">Reload</button></div>

    <div ref="scroller" class="scroll list" @scroll.passive="fill">
      <template v-if="pins.length">
        <h2>Pinned<button v-if="pins.length < timeline.list.pins.length" @click="timeline.filter = 'pin'">Show all {{ timeline.list.pins.length }}</button></h2>
        <ItemRow v-for="it in pins" :key="it.id" :item="it" :now="now" :arrived="timeline.arrived.has(it.id)" @menu="menu = { item: it, at: $event }" @view="viewed = it" />
      </template>
      <template v-for="day in days" :key="day.name">
        <h2>{{ day.name }}</h2>
        <template v-for="{ key, upload, item: it } in day.rows" :key="key">
          <UploadRow v-if="upload" :upload="upload" />
          <ItemRow v-else :item="it" :now="now" :arrived="timeline.arrived.has(it.id)" @menu="menu = { item: it, at: $event }" @view="viewed = it" />
        </template>
      </template>
      <p v-if="empty" class="empty">{{ emptyText }}</p>
    </div>

    <Composer @sent="onSent" />
    <Transition name="fade"><Viewer v-if="viewed" :item="viewed" @close="viewed = null" /></Transition>
    <ItemMenu v-if="menu" :item="menu.item" :at="menu.at" @close="menu = null" />
  </main>
</template>
