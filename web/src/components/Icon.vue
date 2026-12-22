<script>
const PATHS = {
  text: 'M5 6h14M12 6v13',
  link: 'M10 14a4 4 0 0 0 6 0l3-3a4 4 0 0 0-6-6l-1 1M14 10a4 4 0 0 0-6 0l-3 3a4 4 0 0 0 6 6l1-1',
  pin: 'M9 3h6l-1 7 4 4H6l4-4zM12 14v7',
  more: 'M5 12h.01M12 12h.01M19 12h.01',
  paste: 'M8 5H6v16h12V5h-2M9 3h6v4H9zM9 12h6M9 16h4',
  trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13',
  copy: 'M8 8h12v12H8zM16 8V4H4v12h4',
  image: 'M4 5h16v14H4zM4 16l5-5 4 4 2-2 5 4M15.5 9h.01',
  video: 'M4 5h16v14H4zM10 9l5 3-5 3z',
  file: 'M14 3H6v18h12V7zM14 3v4h4',
  download: 'M12 4v11M7 11l5 5 5-5M5 20h14',
  plus: 'M12 5v14M5 12h14',
  retry: 'M20 12a8 8 0 1 1-2.5-5.8M20 3v5h-5',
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
