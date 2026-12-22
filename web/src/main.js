import { createApp } from 'vue'
import './style.css'
import App from './App.vue'
import { isPhone } from './lib/device'
import { installLayers } from './lib/layers'
import { installLongPress } from './lib/longPress'

document.documentElement.classList.toggle('phone', isPhone)
installLayers()
installLongPress()
createApp(App).mount('#app')
