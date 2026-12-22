<script setup>
import { ref } from 'vue'
import { useLayer } from '../lib/layers'
import { canCopyImage, copyItem, fileUrl } from '../lib/media'
import Icon from './Icon.vue'

defineProps({ item: Object })
const emit = defineEmits(['close'])
const failed = ref(false)
useLayer(() => emit('close'))
</script>
<template>
  <section class="veil viewer" role="dialog" aria-modal="true" :aria-label="item.text">
    <header>
      <span>{{ item.text }}</span>
      <button v-if="item.kind === 'image' && canCopyImage" class="ico" aria-label="Copy" title="Copy" @click="copyItem(item)"><Icon name="copy" /></button>
      <a class="ico" :href="fileUrl(item, true)" download aria-label="Download" title="Download"><Icon name="download" /></a>
      <button class="ico" aria-label="Close" title="Close" @click="emit('close')"><Icon name="close" /></button>
    </header>
    <div class="stage" @click.self="emit('close')">
      <p v-if="failed">This browser cannot show it. Download it instead.</p>
      <img v-else-if="item.kind === 'image'" :src="fileUrl(item)" :alt="item.text" @error="failed = true" />
      <video v-else :src="fileUrl(item)" controls autoplay playsinline @error="failed = true"></video>
    </div>
  </section>
</template>
