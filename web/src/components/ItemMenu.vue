<script setup>
import { nextTick, onMounted, reactive, ref } from 'vue'
import { isPhone } from '../lib/device'
import { useLayer } from '../lib/layers'
import { removeItem, restoreItem, setPinned } from '../lib/timeline'
import { showError, showToast } from '../lib/toast'
import Icon from './Icon.vue'

const props = defineProps({ item: Object, at: Object })
const emit = defineEmits(['close'])
const menu = ref(null)
const pos = reactive({})
useLayer(() => emit('close'))

onMounted(async () => {
  if (!isPhone) {
    const { offsetWidth: w, offsetHeight: h } = menu.value
    pos.left = `${Math.max(8, Math.min(props.at.x, window.innerWidth - w - 8))}px`
    pos.top = `${Math.max(8, Math.min(props.at.y, window.innerHeight - h - 8))}px`
  }
  await nextTick()
  menu.value?.querySelector('button').focus({ preventScroll: true })
})

function pin() {
  emit('close')
  setPinned(props.item, !props.item.pinnedAt).catch(showError)
}

async function remove() {
  const it = props.item
  emit('close')
  try {
    await removeItem(it)
    showToast('Deleted', { undo: () => restoreItem(it).catch(showError) })
  } catch (err) {
    showError(err)
  }
}
</script>
<template>
  <div class="veil" :class="{ dim: isPhone }" @click.self="emit('close')" @contextmenu.prevent="emit('close')">
    <div ref="menu" class="menu" role="menu" :style="pos">
      <button role="menuitem" @click="pin"><Icon name="pin" />{{ item.pinnedAt ? 'Unpin' : 'Pin' }}</button>
      <button role="menuitem" class="danger" @click="remove"><Icon name="trash" />Delete</button>
    </div>
  </div>
</template>
