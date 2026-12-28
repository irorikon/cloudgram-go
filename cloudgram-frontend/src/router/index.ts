import { createRouter, createWebHistory } from 'vue-router'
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

router.beforeEach((to) => {
  const userStore = useUserStore()
  // 本地记录的过期时间已到：清理登录态并按未登录处理，避免带着过期令牌发起请求
  if (userStore.isLoggedIn && userStore.isExpired) {
    userStore.clearUser()
  }
  if (to.meta.requiresAuth && !userStore.isLoggedIn) {
    return {
      name: 'login',
      query: to.fullPath !== '/' && to.fullPath !== '/home' ? { redirect: to.fullPath } : undefined,
    }
  }
  if (to.name === 'login' && userStore.isLoggedIn) {
    return { name: 'home' }
  }
})

export default router
