<script setup>
import { ref } from 'vue'
import { api, setSession, setSignedOutHandler } from './lib/api'
import { start, stop } from './lib/timeline'
import { hideToast, toast } from './lib/toast'
import { wide } from './lib/wide'
import Icon from './components/Icon.vue'
import LoginPage from './components/LoginPage.vue'
import SettingsPanel from './components/SettingsPanel.vue'
import Sidebar from './components/Sidebar.vue'
import TimelinePage from './components/TimelinePage.vue'

const state = ref('loading') // loading, failed, setup, login, ready
const session = ref({})
const settings = ref(false)

function signedIn(data) {
  session.value = data
  setSession(data.csrfToken)
  settings.value = false
  state.value = 'ready'
  start(data.build)
}

function signedOut() {
  stop()
  setSession('')
  settings.value = false
  state.value = 'login'
}
setSignedOutHandler(signedOut)

async function boot() {
  state.value = 'loading'
  try {
    const data = await api('GET', '/api/bootstrap')
    if (data.authenticated) signedIn(data)
    else state.value = data.setupRequired ? 'setup' : 'login'
  } catch {
    state.value = 'failed'
  }
}
boot()

function undo() {
  const run = toast.undo
  hideToast()
  run()
}
</script>
<template>
  <LoginPage v-if="state === 'setup' || state === 'login'" :setup="state === 'setup'" @done="signedIn" />
  <div v-else-if="state === 'failed'" class="login"><p>No connection to the server</p><button class="btn pri" @click="boot">Try again</button></div>
  <template v-else-if="state === 'ready'">
    <div class="page">
    <Sidebar v-if="wide" v-model:settings="settings" />
    <header v-else class="top">
      <img src="/favicon.svg" alt="" width="30" height="30" />
      <h1>{{ settings ? 'Settings' : 'Transfer' }}</h1>
      <button class="ico" :aria-label="settings ? 'Close' : 'Settings'" @click="settings = !settings"><Icon :name="settings ? 'close' : 'settings'" /></button>
    </header>
    <div class="below">
    <TimelinePage :inert="settings" />
    <SettingsPanel v-if="settings" :username="session.username" :version="session.version" @close="settings = false" @signed-out="signedOut" />
    </div>
    </div>
  </template>
  <div v-if="toast.text" class="toast" :class="{ error: toast.error }" role="status">{{ toast.text }}<button v-if="toast.undo" @click="undo">Undo</button></div>
</template>
