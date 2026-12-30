<template>
  <div class="flex h-full items-center justify-center overflow-y-auto px-4 py-10">
    <div class="w-full max-w-sm">
      <!-- 品牌区：Logo 与 CloudGram 文字同排垂直居中，副标题单独一行居中 -->
      <div class="mb-8 flex flex-col items-center gap-2">
        <div class="flex items-center gap-3">
          <AppLogo class="h-10 w-10 shrink-0" />
          <h1 class="text-xl font-semibold leading-none tracking-tight">CloudGram</h1>
        </div>
        <p class="text-center text-xs text-[var(--text-muted)]">基于 Telegram 的无限存储云盘</p>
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

            <div class="flex justify-end">
              <button
                type="button"
                class="inline-flex items-center gap-1 text-[11px] text-[var(--text-muted)] transition-colors hover:text-[var(--primary)]"
                :aria-expanded="showPasswordTips"
                aria-controls="login-password-tips"
                @click="showPasswordTips = !showPasswordTips"
              >
                <span>忘记密码？</span>
                <ChevronDown
                  :size="12"
                  class="transition-transform"
                  :class="showPasswordTips ? 'rotate-180' : ''"
                />
              </button>
            </div>

            <div
              v-if="showPasswordTips"
              id="login-password-tips"
              class="rounded-md border border-[var(--border)] bg-[var(--surface-low)] px-3 py-2.5 text-[11px] leading-relaxed text-[var(--text-secondary)]"
            >
              <p class="font-medium text-[var(--text-primary)]">如何重置密码</p>
              <p class="mt-1">
                本系统不提供在线找回密码。忘记密码时，请在服务器上显式设置新密码后重启服务，以下方式任选其一：
              </p>
              <ul class="mt-1.5 list-disc space-y-1 pl-4">
                <li>
                  编辑配置文件 <code class="font-mono text-[var(--text-primary)]">config.yaml</code> 中的
                  <code class="font-mono text-[var(--text-primary)]">auth.password</code>
                </li>
                <li>
                  启动参数
                  <code class="font-mono text-[var(--text-primary)]">-P/--password</code>
                </li>
                <li>
                  环境变量
                  <code class="font-mono text-[var(--text-primary)]">AUTH_PASSWORD</code>
                </li>
              </ul>
              <p class="mt-1.5">
                服务启动时会用该密码覆盖数据库中的密码，随后用新密码登录即可；用户名默认为
                <code class="font-mono text-[var(--text-primary)]">admin</code>（或你此前修改过的用户名）。
                如仍可登录其他设备，也可在「账户设置」中直接修改密码。
              </p>
            </div>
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
import { ChevronDown, Eye, LoaderCircle, TriangleAlert } from 'lucide-vue-next'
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
/** 忘记密码提示展开状态，仅在本地展示重置说明，不发起任何请求 */
const showPasswordTips = ref(false)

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
