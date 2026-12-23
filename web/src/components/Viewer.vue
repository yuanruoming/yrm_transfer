<script setup>
// Photo and video window. A computer gets our own video controls: the browser's hide while
// a video plays. Space play / pause, ← → 5 seconds, ↑ ↓ volume, M mute, F full screen.
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { isPhone } from '../lib/device'
import { useLayer } from '../lib/layers'
import { canCopyImage, copyItem, fileUrl } from '../lib/media'
import { clock } from '../lib/time'
import Icon from './Icon.vue'

const props = defineProps({ item: Object })
const emit = defineEmits(['close'])
const isVideo = props.item.kind === 'video'
const box = ref(null)
const failed = ref(false)

const recall = (key) => {
  try { return localStorage.getItem(key) } catch { return null }
}
const remember = (key, value) => {
  try { localStorage.setItem(key, value) } catch { /* storage is blocked */ }
}

const large = ref(recall('viewer_large') === '1')
watch(large, (on) => remember('viewer_large', on ? '1' : '0'))
function toggleSize() {
  if (!isPhone && !full.value) large.value = !large.value
}

const full = ref(false)
const onFull = () => {
  full.value = !!document.fullscreenElement
  wake()
}
function toggleFull() {
  if (document.fullscreenElement) document.exitFullscreen()
  else box.value.requestFullscreen().catch(() => {})
}
useLayer(() => (document.fullscreenElement ? document.exitFullscreen() : emit('close')))

const video = ref(null)
const savedVolume = parseFloat(recall('viewer_volume'))
const play = reactive({ time: 0, length: 0, paused: true, muted: false, volume: savedVolume >= 0 && savedVolume <= 1 ? savedVolume : 1 })
const level = computed(() => (play.muted ? 0 : play.volume))

function update() {
  const v = video.value
  if (!v) return
  if (!v.seeking) play.time = v.currentTime
  play.length = Number.isFinite(v.duration) ? v.duration : 0
  play.paused = v.paused
  play.muted = v.muted
  play.volume = v.volume
}
function onMeta(e) {
  // Browsers play only the sound when they do not know the picture format.
  if (!e.target.videoWidth) failed.value = true
}
function toggle() {
  const v = video.value
  if (!v) return
  if (v.paused) v.play().catch(() => {}) // a broken file is reported by its error event
  else v.pause()
}
function seek(time) {
  if (!video.value || !play.length) return
  play.time = Math.min(play.length, Math.max(0, time))
  video.value.currentTime = play.time
}
function setVolume(n) {
  if (!video.value) return
  video.value.volume = Math.round(Math.min(1, Math.max(0, n)) * 100) / 100
  video.value.muted = false
  remember('viewer_volume', video.value.volume)
}
function mute() {
  if (!video.value) return
  if (play.volume) video.value.muted = !video.value.muted
  else setVolume(0.5)
}

// In full screen the controls hide while nothing is touched.
const awake = ref(true)
let timer = 0
function wake() {
  awake.value = true
  clearTimeout(timer)
  timer = setTimeout(() => { awake.value = false }, 2500)
}
const idle = computed(() => full.value && !awake.value && !play.paused)

function onKey(e) {
  if (!isVideo || isPhone || failed.value || e.altKey || e.ctrlKey || e.metaKey) return
  const run = {
    ' ': () => e.repeat || toggle(),
    ArrowLeft: () => seek(play.time - 5),
    ArrowRight: () => seek(play.time + 5),
    ArrowUp: () => setVolume(level.value + 0.05),
    ArrowDown: () => setVolume(level.value - 0.05),
    m: mute,
    f: toggleFull,
  }[e.key.length === 1 ? e.key.toLowerCase() : e.key]
  if (!run) return
  e.preventDefault()
  wake()
  run()
}

onMounted(() => {
  document.addEventListener('fullscreenchange', onFull)
  window.addEventListener('keydown', onKey, true)
  box.value.focus({ preventScroll: true }) // off the thumbnail behind it
  if (video.value) video.value.volume = play.volume
})
onBeforeUnmount(() => {
  clearTimeout(timer)
  document.removeEventListener('fullscreenchange', onFull)
  window.removeEventListener('keydown', onKey, true)
  if (document.fullscreenElement) document.exitFullscreen()
  // Removing the element alone does not stop the sound or the download.
  const v = box.value.querySelector('video')
  if (v) {
    v.pause()
    v.removeAttribute('src')
    v.load()
  }
})
</script>
<template>
  <section class="veil dim viewer" :class="{ large }" @click.self="emit('close')">
    <div ref="box" class="window" :class="{ idle }" role="dialog" aria-modal="true" :aria-label="item.text" tabindex="-1" @pointermove="wake">
      <header @dblclick.self="toggleSize">
        <span @dblclick="toggleSize">{{ item.text }}</span>
        <button v-if="item.kind === 'image' && canCopyImage" class="ico" aria-label="Copy" title="Copy" @click="copyItem(item)"><Icon name="copy" /></button>
        <a class="ico" :href="fileUrl(item, true)" download aria-label="Download" title="Download"><Icon name="download" /></a>
        <button v-if="!isPhone && !full" class="ico" :aria-label="large ? 'Smaller' : 'Larger'" :title="large ? 'Smaller' : 'Larger'" @click="toggleSize"><Icon :name="large ? 'restore' : 'maximize'" /></button>
        <button class="ico" aria-label="Close" title="Close" @click="emit('close')"><Icon name="close" /></button>
      </header>
      <div class="stage">
        <p v-if="failed">This browser cannot show it. Download it instead.</p>
        <img v-else-if="!isVideo" :src="fileUrl(item)" :alt="item.text" @error="failed = true" />
        <video v-else-if="isPhone" :src="fileUrl(item)" controls autoplay playsinline @loadedmetadata="onMeta" @error="failed = true"></video>
        <video
          v-else ref="video" :src="fileUrl(item)" autoplay playsinline @click="toggle" @dblclick="toggleFull" @loadedmetadata="onMeta" @error="failed = true"
          @timeupdate="update" @seeked="update" @durationchange="update" @play="update" @pause="update" @volumechange="update"
        ></video>
      </div>
      <div v-if="isVideo && !isPhone && !failed" class="controls">
        <button class="ico" :aria-label="play.paused ? 'Play' : 'Pause'" @click="toggle"><Icon :name="play.paused ? 'play' : 'pause'" /></button>
        <input type="range" min="0" :max="play.length" step="0.1" :value="play.time" :disabled="!play.length" aria-label="Position" @input="seek(Number($event.target.value))" />
        <span>{{ clock(play.time) }} / {{ clock(play.length) }}</span>
        <button class="ico" :aria-label="level ? 'Mute' : 'Unmute'" @click="mute"><Icon :name="level ? 'sound' : 'muted'" /></button>
        <input class="volume" type="range" min="0" max="1" step="0.01" :value="level" aria-label="Volume" @input="setVolume(Number($event.target.value))" />
        <button class="ico" :aria-label="full ? 'Exit full screen' : 'Full screen'" @click="toggleFull"><Icon :name="full ? 'shrink' : 'expand'" /></button>
      </div>
    </div>
  </section>
</template>
