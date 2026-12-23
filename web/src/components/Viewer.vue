<script setup>
import { onMounted, reactive, ref } from 'vue'
import { isPhone } from '../lib/device'
import { useLayer } from '../lib/layers'
import { canCopyImage, copyItem, fileUrl } from '../lib/media'
import { clock } from '../lib/time'
import Icon from './Icon.vue'

defineProps({ item: Object })
const emit = defineEmits(['close'])
const failed = ref(false)
const large = ref(false)
const box = ref(null)
useLayer(() => emit('close'))
onMounted(() => box.value.focus({ preventScroll: true })) // off the thumbnail behind it

// Browsers hide their own controls while a video plays, so a computer gets a bar that stays.
const video = ref(null)
const play = reactive({ time: 0, length: 0, paused: true, muted: false })
function update() {
  const v = video.value
  if (!v) return
  if (!v.seeking) play.time = v.currentTime
  play.length = Number.isFinite(v.duration) ? v.duration : 0
  play.paused = v.paused
  play.muted = v.muted
}
function toggle() {
  const v = video.value
  if (!v) return
  if (v.paused) v.play().catch(() => {}) // a broken file is reported by its error event
  else v.pause()
}
function seek(e) {
  play.time = Number(e.target.value)
  video.value.currentTime = play.time
}
function mute() {
  video.value.muted = !video.value.muted
}
</script>
<template>
  <section class="veil dim viewer" :class="{ large }" @click.self="emit('close')">
    <div ref="box" class="window" role="dialog" aria-modal="true" :aria-label="item.text" tabindex="-1" @keydown.space.self.prevent="toggle">
      <header>
        <span>{{ item.text }}</span>
        <button v-if="item.kind === 'image' && canCopyImage" class="ico" aria-label="Copy" title="Copy" @click="copyItem(item)"><Icon name="copy" /></button>
        <a class="ico" :href="fileUrl(item, true)" download aria-label="Download" title="Download"><Icon name="download" /></a>
        <button v-if="!isPhone" class="ico" :aria-label="large ? 'Smaller' : 'Larger'" :title="large ? 'Smaller' : 'Larger'" @click="large = !large"><Icon :name="large ? 'shrink' : 'expand'" /></button>
        <button class="ico" aria-label="Close" title="Close" @click="emit('close')"><Icon name="close" /></button>
      </header>
      <div class="stage">
        <p v-if="failed">This browser cannot show it. Download it instead.</p>
        <img v-else-if="item.kind === 'image'" :src="fileUrl(item)" :alt="item.text" @error="failed = true" />
        <video v-else-if="isPhone" :src="fileUrl(item)" controls autoplay playsinline @error="failed = true"></video>
        <video
          v-else ref="video" :src="fileUrl(item)" autoplay playsinline @click="toggle" @error="failed = true"
          @timeupdate="update" @seeked="update" @durationchange="update" @play="update" @pause="update" @volumechange="update"
        ></video>
      </div>
      <div v-if="item.kind === 'video' && !isPhone && !failed" class="controls">
        <button class="ico" :aria-label="play.paused ? 'Play' : 'Pause'" @click="toggle"><Icon :name="play.paused ? 'play' : 'pause'" /></button>
        <input type="range" min="0" :max="play.length" step="0.1" :value="play.time" :disabled="!play.length" aria-label="Position" @input="seek" />
        <span>{{ clock(play.time) }} / {{ clock(play.length) }}</span>
        <button class="ico" :aria-label="play.muted ? 'Unmute' : 'Mute'" @click="mute"><Icon :name="play.muted ? 'muted' : 'sound'" /></button>
      </div>
    </div>
  </section>
</template>
