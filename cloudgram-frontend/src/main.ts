import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import { setupStore } from './store'
import { initTheme } from './utils/theme'
import './style.css'

const app = createApp(App)
setupStore(app)
initTheme()
app.use(router)
app.mount('#app')
