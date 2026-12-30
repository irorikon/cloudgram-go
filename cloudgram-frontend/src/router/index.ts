import { createRouter, createWebHistory } from 'vue-router'
import { useGuestStore } from '@/store/guest'
import { useUserStore } from '@/store/user'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/',
      redirect: { name: 'home' },
    },
    {
      // 路径参数为当前目录 ID（根目录时省略），刷新后可恢复到原目录
      path: '/drive/:folderId?',
      name: 'home',
      component: () => import('@/views/HomeView.vue'),
      meta: { requiresAuth: true },
    },
    {
      // 回收站属于管理操作，访客只读模式下不可用，因此要求登录
      path: '/trash',
      name: 'trash',
      component: () => import('@/views/TrashView.vue'),
      meta: { requiresAuth: true, requiresLogin: true },
    },
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
    },
    {
      path: '/about',
      name: 'about',
      component: () => import('@/views/AboutView.vue'),
    },
    {
      path: '/:pathMatch(.*)*',
      name: 'not-found',
      component: () => import('@/views/NotFoundView.vue'),
    },
  ],
})

router.beforeEach(async (to) => {
  const userStore = useUserStore()
  const guestStore = useGuestStore()
  // 本地记录的过期时间已到：清理登录态并按未登录处理，避免带着过期令牌发起请求
  if (userStore.isLoggedIn && userStore.isExpired) {
    userStore.clearUser()
  }
  if (to.meta.requiresAuth && !userStore.isLoggedIn) {
    // 要求登录的页面（如回收站）直接跳转登录页，不进入访客只读视图
    if (to.meta.requiresLogin) {
      return {
        name: 'login',
        query: { login: '1', redirect: to.fullPath },
      }
    }
    // 未登录时确认访客访问是否开启：开启则进入只读的访客视图，否则跳转登录页
    if (await guestStore.load()) {
      return
    }
    return {
      name: 'login',
      query: to.fullPath !== '/' && to.fullPath !== '/home' ? { redirect: to.fullPath } : undefined,
    }
  }
  if (to.name === 'login') {
    if (userStore.isLoggedIn) {
      return { name: 'home' }
    }
    // 访客访问开启时默认直接进入只读文件列表，仅当用户主动点击「登录」（query.login=1）才展示登录页
    const manualLogin = to.query.login === '1'
    if (!manualLogin && (await guestStore.load())) {
      const redirect = typeof to.query.redirect === 'string' ? to.query.redirect : ''
      return redirect.startsWith('/') && !redirect.startsWith('/login') ? redirect : { name: 'home' }
    }
  }
})

export default router
