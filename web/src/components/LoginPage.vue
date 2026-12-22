<script setup>
import { ref } from 'vue'
import { api } from '../lib/api'

const props = defineProps({ setup: Boolean })
const emit = defineEmits(['done'])
const username = ref('')
const password = ref('')
const repeat = ref('')
const remember = ref(true)
const error = ref('')
const busy = ref(false)

async function submit() {
  if (busy.value) return
  if (!username.value.trim() || !password.value) return (error.value = 'Enter a username and password')
  if (props.setup && password.value !== repeat.value) return (error.value = 'The passwords are different')
  busy.value = true
  error.value = ''
  try {
    emit('done', await api('POST', props.setup ? '/api/auth/setup' : '/api/auth/login', {
      username: username.value, password: password.value, remember: remember.value,
    }))
  } catch (err) {
    error.value = err.message
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <form class="login" novalidate @submit.prevent="submit">
    <img src="/favicon.svg" alt="" width="60" height="60" />
    <h1>{{ setup ? 'Create your account' : 'YRM Transfer' }}</h1>
    <input v-model="username" class="field" placeholder="Username" aria-label="Username" autocomplete="username" autocapitalize="none" spellcheck="false" />
    <input v-model="password" class="field" type="password" :placeholder="setup ? 'Password (8 characters or more)' : 'Password'" aria-label="Password" :autocomplete="setup ? 'new-password' : 'current-password'" />
    <input v-if="setup" v-model="repeat" class="field" type="password" placeholder="Repeat the password" aria-label="Repeat the password" autocomplete="new-password" />
    <label v-else class="check"><input v-model="remember" type="checkbox" /> Remember me</label>
    <p class="error" role="alert">{{ error }}</p>
    <button class="btn pri wide" :disabled="busy">{{ setup ? 'Create account' : 'Sign in' }}</button>
  </form>
</template>
