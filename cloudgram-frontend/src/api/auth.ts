import { request } from '@/utils/request'
import { useUserStore } from '@/store/user'
import type { AccountProfile, LoginParams, LoginResponse, UpdateAccountParams } from '@/types/login'

/** 将字符串按 UTF-8 编码后再做 base64，兼容中文密码 */
function encodePassword(password: string): string {
  const bytes = new TextEncoder().encode(password)
  let binary = ''
  bytes.forEach((byte) => {
    binary += String.fromCharCode(byte)
  })
  return btoa(binary)
}

function applySession(response: LoginResponse) {
  const userStore = useUserStore()
  userStore.setSession(response.user?.username ?? '', response.token, response.expiresAt ?? 0)
}

/** 用户登录，成功后自动写入 store */
export async function login(params: LoginParams): Promise<LoginResponse> {
  const response = await request.post<LoginResponse>(
    'base/login',
    {
      username: params.username,
      password: encodePassword(params.password),
    },
    { skipAuth: true }
  )
  applySession(response)
  return response
}

/** 刷新 Token，成功后自动更新 store */
export async function refreshToken(): Promise<LoginResponse> {
  const response = await request.get<LoginResponse>('auth/refresh')
  applySession(response)
  return response
}

/** 获取当前账户信息（单用户系统只有一个账号） */
export async function getProfile(): Promise<AccountProfile> {
  return request.get<AccountProfile>('auth/profile')
}

/** 修改用户名和/或密码，成功后后端会签发新令牌并自动更新 store */
export async function updateAccount(params: UpdateAccountParams): Promise<LoginResponse> {
  const payload: Record<string, string> = {
    current_password: encodePassword(params.currentPassword),
  }
  if (params.newUsername) {
    payload.new_username = params.newUsername
  }
  if (params.newPassword) {
    payload.new_password = encodePassword(params.newPassword)
  }
  const response = await request.put<LoginResponse>('auth/account', payload)
  applySession(response)
  return response
}

/** 退出登录：通知后端把当前令牌加入黑名单，不负责清理本地状态 */
export async function logout(): Promise<void> {
  await request.post('auth/logout')
}
