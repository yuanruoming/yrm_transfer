import { createApp } from 'vue'
import './style.css'
import App from './App.vue'
import { isPhone } from './lib/device'
import { installLayers } from './lib/layers'
import { installLongPress } from './lib/longPress'

document.documentElement.classList.toggle('phone', isPhone)
// The space a scrollbar takes, so that lists line up with what is above them.
const probe = document.body.appendChild(Object.assign(document.createElement('div'), { className: 'scroll' }))
document.documentElement.style.setProperty('--bar-w', `${probe.offsetWidth - probe.clientWidth}px`)
probe.remove()

installLayers()
installLongPress()
createApp(App).mount('#app')
