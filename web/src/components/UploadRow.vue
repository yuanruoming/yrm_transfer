<script setup>
import { computed } from 'vue'
import { bytes } from '../lib/time'
import { cancelUpload, retryUpload } from '../lib/uploads'
import Icon from './Icon.vue'

const props = defineProps({ upload: Object })
const percent = computed(() => props.upload.size ? Math.floor(props.upload.sent / props.upload.size * 100) : 0)
</script>
<template>
  <article class="item">
    <span class="kind"><Icon name="file" /></span>
    <div class="body">
      <div class="text">{{ upload.name }}</div>
      <div v-if="upload.state !== 'error'" class="bar" role="progressbar" :aria-valuenow="percent" aria-label="Upload"><div :style="{ width: `${percent}%` }"></div></div>
      <div class="meta">
        <span v-if="upload.state === 'error'" class="warn-t">{{ upload.error }}</span>
        <span v-else-if="upload.state === 'queued'">Waiting · {{ bytes(upload.size) }}</span>
        <template v-else>
          <span>{{ percent }}% of {{ bytes(upload.size) }}</span>
          <span v-if="upload.state === 'waiting'" class="warn-t">No connection, trying again…</span>
          <span v-else-if="upload.speed">{{ bytes(upload.speed) }}/s</span>
        </template>
      </div>
    </div>
    <button v-if="upload.state === 'error'" class="ico pri" aria-label="Try again" title="Try again" @click="retryUpload(upload)"><Icon name="retry" /></button>
    <button class="ico" aria-label="Cancel upload" title="Cancel upload" @click="cancelUpload(upload)"><Icon name="close" /></button>
  </article>
</template>
