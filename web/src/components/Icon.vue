<script>
const PATHS = {
  text: 'M5 6h14M12 6v13',
  link: 'M10 14a4 4 0 0 0 6 0l3-3a4 4 0 0 0-6-6l-1 1M14 10a4 4 0 0 0-6 0l-3 3a4 4 0 0 0 6 6l1-1',
  pin: 'M9 3h6l-1 7 4 4H6l4-4zM12 14v7',
  more: 'M5 12h.01M12 12h.01M19 12h.01',
  paste: 'M8 5H6v16h12V5h-2M9 3h6v4H9zM9 12h6M9 16h4',
  trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13',
  copy: 'M8 8h12v12H8zM16 8V4H4v12h4',
  close: 'M6 6l12 12M18 6L6 18',
  settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 4.5v5M9 14.5v5',
}
</script>
<script setup>
defineProps({ name: { type: String, required: true } })
</script>
<template>
  <svg viewBox="0 0 24 24" aria-hidden="true" :class="`i-${name}`"><path :d="PATHS[name]" /></svg>
</template>
