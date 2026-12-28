<template>
  <div class="flex h-full items-center justify-center overflow-y-auto px-4 py-10">
    <div class="w-full max-w-sm">
      <div class="mb-8 flex flex-col items-center gap-3">
        <AppLogo class="h-14 w-14" />
        <div class="text-center">
          <h1 class="text-lg font-semibold tracking-tight">CloudGram</h1>
          <p class="mt-1 text-xs text-[var(--text-muted)]">基于 Telegram 的无限存储云盘</p>
        </div>
      </div>

      <form
        class="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-5 shadow-2xl shadow-black/40"
        @submit.prevent="onSubmit"
      >
        <div class="flex flex-col gap-4">
          <div class="flex flex-col gap-1.5">
            <label class="field-label" for="login-username">用户名</label>
            <input
              id="login-username"
              v-model.trim="form.username"
              class="input"
              type="text"
              autocomplete="username"
              placeholder="请输入用户名"
              :disabled="loading"
              required
            />
          </div>

          <div class="flex flex-col gap-1.5">
            <label class="field-label" for="login-password">密码</label>
            <input
              id="login-password"
              v-model="form.password"
              class="input"
              type="password"
              autocomplete="current-password"
              placeholder="请输入密码"
              :disabled="loading"
              required
            />
          </div>

          <p
            v-if="error"
            class="flex items-start gap-1.5 rounded-md border border-[var(--danger)]/30 bg-[var(--danger)]/10 px-3 py-2 text-xs text-[var(--danger)]"
          >
            <TriangleAlert :size="14" class="mt-0.5 shrink-0" />
            <span class="break-words">{{ error }}</span>
          </p>

          <button type="submit" class="btn-primary w-full py-2 text-sm" :disabled="loading">
            <LoaderCircle v-if="loading" :size="15" class="animate-spin" />
            <span>{{ loading ? '登录中…' : '登录' }}</span>
          </button>
        </div>
      </form>

      <button
        v-if="guestEnabled"
        type="button"
        class="btn-secondary mt-3 w-full py-2 text-sm"
        :disabled="guestLoading"
        @click="browseAsGuest"
      >
        <LoaderCircle v-if="guestLoading" :size="15" class="animate-spin" />
        <Eye v-else :size="15" />
        <span>以访客身份浏览（只读）</span>
      </button>

      <div class="mt-6 flex items-center justify-center gap-4 text-[11px] text-[var(--text-muted)]">
        <RouterLink class="transition-colors hover:text-[var(--primary)]" to="/about">
          关于 CloudGram
        </RouterLink>
        <span class="text-[var(--border-subtle)]">·</span>
        <a
          class="inline-flex items-center gap-1 transition-colors hover:text-[var(--primary)]"
          href="https://github.com/irorikon/cloudgram-go"
          target="_blank"
          rel="noopener noreferrer"
        >
          <GithubIcon :size="12" />
          GitHub
        </a>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Eye, LoaderCircle, TriangleAlert } from 'lucide-vue-next'
import AppLogo from '@/components/AppLogo.vue'
import GithubIcon from '@/components/GithubIcon.vue'
import { login } from '@/api/auth'
import { useGuestStore } from '@/store/guest'
import { errorMessage, toast } from '@/utils/toast'

const route = useRoute()
const router = useRouter()
const guestStore = useGuestStore()

const form = reactive({
  username: '',
  password: '',
})

const loading = ref(false)
const error = ref('')

/** 管理员开启访客访问时，登录页提供只读浏览入口 */
const guestEnabled = ref(false)
const guestLoading = ref(false)

async function refreshGuestStatus() {
  guestEnabled.value = await guestStore.load(true)
}

async function browseAsGuest() {
  if (guestLoading.value) {
    return
  }
  guestLoading.value = true
  try {
    const enabled = await guestStore.load(true)
    guestEnabled.value = enabled
    if (!enabled) {
      toast.warning('管理员未开启访客访问')
      return
    }
    await router.replace('/')
  } finally {
    guestLoading.value = false
  }
}

onMounted(() => {
  void refreshGuestStatus()
})

async function onSubmit() {
  if (loading.value) {
    return
  }
  error.value = ''
  if (!form.username || !form.password) {
    error.value = '请输入用户名和密码'
    return
  }

  loading.value = true
  try {
    await login({ username: form.username, password: form.password })
    toast.success('登录成功')
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : ''
    await router.replace(redirect && redirect.startsWith('/') ? redirect : '/')
  } catch (err) {
    error.value = errorMessage(err, '登录失败，请检查用户名和密码')
  } finally {
    loading.value = false
  }
}
</script>
