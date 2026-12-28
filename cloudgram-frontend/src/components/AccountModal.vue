<template>
  <BaseModal
    v-model="open"
    title="账户管理"
    subtitle="单用户系统 · 仅支持一个账号"
    size="md"
    :close-on-backdrop="!busy"
  >
    <div class="flex flex-col gap-4">
      <!-- 当前账号信息 -->
      <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-3 py-3">
        <div class="flex items-center gap-3">
          <span
            class="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[var(--surface-high)] text-sm font-semibold text-[var(--primary)] uppercase"
          >
            {{ initial }}
          </span>
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <span class="truncate text-sm font-medium" :title="displayName">
                {{ displayName }}
              </span>
              <span
                class="shrink-0 rounded bg-[var(--primary)]/15 px-1.5 py-0.5 text-[10px] font-medium text-[var(--primary)]"
              >
                单用户
              </span>
            </div>
            <div class="mt-0.5 text-[11px] text-[var(--text-muted)]">
              登录有效期至 {{ expiresText }}
            </div>
          </div>
          <button type="button" class="btn-secondary" :disabled="busy" @click="onLogout">
            <LogOut :size="13" />
            <span>退出登录</span>
          </button>
        </div>
      </div>
      <p class="-mt-2 text-[11px] text-[var(--text-muted)]">
        本系统为单用户系统，不提供注册和多账号。修改用户名或密码后，其他设备上的登录会立即失效。
      </p>

      <!-- 修改用户名 / 密码 -->
      <form class="flex flex-col gap-3" @submit.prevent="onSubmit">
        <div class="flex flex-col gap-1.5">
          <label class="field-label" for="account-current-password">当前密码</label>
          <input
            id="account-current-password"
            v-model="form.currentPassword"
            class="input"
            type="password"
            autocomplete="current-password"
            placeholder="修改用户名或密码前需要验证当前密码"
            :disabled="busy"
            required
          />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="field-label" for="account-new-username">新用户名（留空则不修改）</label>
          <input
            id="account-new-username"
            v-model="form.newUsername"
            class="input"
            type="text"
            autocomplete="username"
            placeholder="1-32 个字符，不能包含空格"
            :disabled="busy"
          />
        </div>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="flex flex-col gap-1.5">
            <label class="field-label" for="account-new-password">新密码（留空则不修改）</label>
            <input
              id="account-new-password"
              v-model="form.newPassword"
              class="input"
              type="password"
              autocomplete="new-password"
              placeholder="至少 6 位"
              :disabled="busy"
            />
          </div>
          <div class="flex flex-col gap-1.5">
            <label class="field-label" for="account-confirm-password">确认新密码</label>
            <input
              id="account-confirm-password"
              v-model="form.confirmPassword"
              class="input"
              type="password"
              autocomplete="new-password"
              placeholder="再次输入新密码"
              :disabled="busy"
            />
          </div>
        </div>
        <p
          v-if="formHint"
          class="flex items-start gap-1.5 rounded-md border border-[var(--danger)]/30 bg-[var(--danger)]/10 px-3 py-2 text-xs text-[var(--danger)]"
        >
          <TriangleAlert :size="14" class="mt-0.5 shrink-0" />
          <span class="break-words">{{ formHint }}</span>
        </p>
      </form>
    </div>

    <template #footer>
      <button type="button" class="btn-secondary" :disabled="busy" @click="open = false">
        关闭
      </button>
      <button type="button" class="btn-primary" :disabled="busy" @click="onSubmit">
        <LoaderCircle v-if="saving" :size="13" class="animate-spin" />
        <Save v-else :size="13" />
        <span>{{ saving ? '保存中…' : '保存修改' }}</span>
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { LoaderCircle, LogOut, Save, TriangleAlert } from 'lucide-vue-next'
import BaseModal from '@/components/BaseModal.vue'
import { getProfile, logout as logoutApi, updateAccount } from '@/api/auth'
import { useUserStore } from '@/store/user'
import type { AccountProfile } from '@/types/login'
import { errorMessage, toast } from '@/utils/toast'

const open = defineModel<boolean>({ required: true })

const userStore = useUserStore()

const profile = ref<AccountProfile | null>(null)
const saving = ref(false)
const loggingOut = ref(false)
const formHint = ref('')

const form = reactive({
  currentPassword: '',
  newUsername: '',
  newPassword: '',
  confirmPassword: '',
})

const busy = computed(() => saving.value || loggingOut.value)

const displayName = computed(() => profile.value?.username || userStore.username || '未登录')

const initial = computed(() => displayName.value.slice(0, 1).toUpperCase() || '?')

const expiresText = computed(() => {
  const timestamp = profile.value?.expiresAt || userStore.expiresAt
  if (!timestamp) {
    return '未知'
  }
  return new Date(timestamp).toLocaleString()
})

function resetForm() {
  form.currentPassword = ''
  form.newUsername = ''
  form.newPassword = ''
  form.confirmPassword = ''
  formHint.value = ''
}

async function loadProfile() {
  try {
    profile.value = await getProfile()
  } catch (error) {
    // 账户信息仅用于展示，加载失败不影响修改表单
    profile.value = null
    formHint.value = errorMessage(error, '获取账户信息失败')
  }
}

function validate(): string {
  if (!form.currentPassword) {
    return '请输入当前密码'
  }
  const username = form.newUsername.trim()
  const newPassword = form.newPassword
  if (!username && !newPassword) {
    return '请填写新用户名或新密码'
  }
  if (username && (username.length > 32 || /\s/.test(username))) {
    return '用户名长度需为 1-32 个字符，且不能包含空白字符'
  }
  if (newPassword) {
    if (newPassword.length < 6 || newPassword.length > 64) {
      return '新密码长度需为 6-64 个字符'
    }
    if (newPassword !== form.confirmPassword) {
      return '两次输入的新密码不一致'
    }
  } else if (form.confirmPassword) {
    return '请填写新密码或清空确认密码'
  }
  return ''
}

async function onSubmit() {
  if (busy.value) {
    return
  }
  formHint.value = ''
  const message = validate()
  if (message) {
    formHint.value = message
    return
  }

  const newUsername = form.newUsername.trim()
  saving.value = true
  try {
    await updateAccount({
      currentPassword: form.currentPassword,
      newUsername: newUsername && newUsername !== userStore.username ? newUsername : undefined,
      newPassword: form.newPassword || undefined,
    })
    toast.success('账户信息已更新，其他设备需要重新登录')
    resetForm()
    await loadProfile()
    open.value = false
  } catch (error) {
    formHint.value = errorMessage(error, '修改账户失败')
  } finally {
    saving.value = false
  }
}

async function onLogout() {
  if (busy.value) {
    return
  }
  loggingOut.value = true
  try {
    await logoutApi()
  } catch {
    // 令牌已失效时后端会返回 401，此时仍然继续退出本地登录
  } finally {
    loggingOut.value = false
  }
  open.value = false
  userStore.logout()
  toast.info('已退出登录')
}

watch(open, (visible) => {
  if (!visible) {
    return
  }
  resetForm()
  profile.value = null
  void loadProfile()
})
</script>

