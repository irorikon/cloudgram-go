// 定义登录参数接口
export interface LoginParams {
  username: string
  password: string
}

// 定义后端登录响应接口（model/response.LoginResponse）
export interface LoginResponse {
  token: string
  expiresAt: number
  user: {
    username: string
  }
}

// 单用户账户信息（model/response.AccountProfile）
export interface AccountProfile {
  username: string
  singleUser: boolean
  /** 当前令牌过期时间（毫秒时间戳） */
  expiresAt: number
  /** 账户信息最后修改时间（毫秒时间戳），未落库时为 0 */
  updatedAt: number
}

// 修改账户参数，新用户名/新密码留空表示不修改
export interface UpdateAccountParams {
  currentPassword: string
  newUsername?: string
  newPassword?: string
}
