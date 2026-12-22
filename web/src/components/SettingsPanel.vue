<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../lib/api'
import { useLayer } from '../lib/layers'
import { bytes } from '../lib/time'
import { showError, showToast } from '../lib/toast'

defineProps({ username: String, version: String })
const emit = defineEmits(['close', 'signed-out'])
useLayer(() => emit('close'))

const storage = ref(null)
onMounted(async () => {
  storage.value = await api('GET', '/api/storage').catch(() => null)
})

const current = ref('')
const next = ref('')
const error = ref('')
const busy = ref(false)

async function changePassword() {
  if (busy.value) return
  if (!current.value || !next.value) return (error.value = 'Fill in both passwords')
  busy.value = true
  error.value = ''
  try {
    await api('POST', '/api/auth/password', { currentPassword: current.value, newPassword: next.value })
    current.value = next.value = ''
    showToast('Password changed, other devices are signed out')
  } catch (err) {
    error.value = err.message
  } finally {
    busy.value = false
  }
}

async function signOut(path) {
  try {
    await api('POST', path)
    emit('signed-out')
  } catch (err) {
    showError(err)
  }
}
</script>
<template>
  <section class="panel" aria-label="Settings">
    <div class="scroll">
      <div class="card">
        <div class="row"><span>Server</span><span class="dim">{{ version }}</span></div>
        <div class="row"><span>Files</span><span class="dim"><template v-if="storage">{{ bytes(storage.used) }} used<template v-if="'free' in storage"> · {{ bytes(storage.free) }} free</template></template></span></div>
      </div>
      <form class="card" novalidate @submit.prevent="changePassword">
        <h2>Change password</h2>
        <input type="text" :value="username" autocomplete="username" hidden />
        <input v-model="current" class="field" type="password" placeholder="Current password" aria-label="Current password" autocomplete="current-password" />
        <input v-model="next" class="field" type="password" placeholder="New password (8 characters or more)" aria-label="New password" autocomplete="new-password" />
        <p class="error" role="alert">{{ error }}</p>
        <button class="btn pri" :disabled="busy">Change</button>
      </form>
      <div class="card">
        <h2>Signed in as {{ username }}</h2>
        <div class="buttons">
          <button class="btn" @click="signOut('/api/auth/logout')">Sign out</button>
          <button class="btn" @click="signOut('/api/auth/logout-all')">Sign out all devices</button>
        </div>
      </div>
    </div>
  </section>
</template>
