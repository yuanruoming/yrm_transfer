<script setup>
import { FILTERS } from '../lib/filters'
import { timeline } from '../lib/timeline'
import Icon from './Icon.vue'

const settings = defineModel('settings', { type: Boolean })

function choose(key) {
  settings.value = false
  timeline.filter = key
}
</script>
<template>
  <nav class="side">
    <button v-for="f in FILTERS" :key="f.key" :class="{ on: !settings && timeline.filter === f.key }" :aria-pressed="!settings && timeline.filter === f.key" @click="choose(f.key)"><Icon :name="f.icon" />{{ f.label }}</button>
    <button class="last" :class="{ on: settings }" :aria-pressed="settings" @click="settings = true"><Icon name="settings" />Settings</button>
  </nav>
</template>
