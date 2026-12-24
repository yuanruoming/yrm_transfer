import { ref } from 'vue'
import { isPhone } from './device'

// Computers with enough room get a sidebar. Phones and narrow windows keep the single column.
const query = window.matchMedia('(min-width: 800px)')
export const wide = ref(false)

function update() {
  wide.value = query.matches && !isPhone
  document.documentElement.classList.toggle('wide', wide.value)
}
query.addEventListener('change', update)
update()
