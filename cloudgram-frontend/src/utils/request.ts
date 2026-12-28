import axios, { AxiosError } from 'axios'
import type { AxiosRequestConfig, AxiosResponse, InternalAxiosRequestConfig } from 'axios'
import router from '@/router'
import { useUserStore } from '@/store/user'
import { toast } from '@/utils/toast'

/** 后端统一响应结构 */
export interface ApiResponse<T = unknown> {
  code: number
  message: string
  data: T
}

export class RequestError extends Error {
  code: number

  constructor(code: number, message: string) {
    super(message)
    this.name = 'RequestError'
    this.code = code
  }
}

export interface RequestConfig extends AxiosRequestConfig {
  /** 跳过 Authorization 头（登录等公开接口） */
  skipAuth?: boolean
}

const SKIP_AUTH_HEADER = 'X-Skip-Auth'

export const API_BASE_URL = String(import.meta.env.VITE_API_BASE_URL || '/api').replace(/\/+$/, '')

const axiosInstance = axios.create({
  baseURL: API_BASE_URL,
  timeout: 15000,
  headers: {
    'Content-Type': 'application/json',
  },
})

axiosInstance.interceptors.request.use(
  (config: InternalAxiosRequestConfig) => {
    // 通过临时请求头传递 skipAuth 标记（axios 会丢弃自定义配置字段）
    if (config.headers.get(SKIP_AUTH_HEADER)) {
      config.headers.delete(SKIP_AUTH_HEADER)
      return config
    }

    const token = useUserStore().token
    if (token) {
      config.headers.set('Authorization', `Bearer ${token}`)
    }

    // FormData 由浏览器自动生成 boundary，必须移除 Content-Type
    if (config.data instanceof FormData) {
      config.headers.delete('Content-Type')
    }

    return config
  },
  (error: AxiosError) => Promise.reject(error)
)

function handleUnauthorized() {
  const userStore = useUserStore()
  const hadToken = Boolean(userStore.token)
  userStore.clearUser()
  // 访客（未持有令牌）请求收到 401 时交给调用方展示错误，避免误报“登录已过期”或跳转登录页
  if (!hadToken) {
    return
  }
  const current = router.currentRoute.value
  if (current.name === 'login') {
    return
  }
  toast.warning('登录已过期，请重新登录')
  router.replace({
    name: 'login',
    query: current.fullPath !== '/' ? { redirect: current.fullPath } : undefined,
  })
}

axiosInstance.interceptors.response.use(
  (response: AxiosResponse) => {
    const { data: result, config } = response

    // 二进制 / 文本响应直接返回原始数据
    const responseType = config.responseType
    if (responseType === 'blob' || responseType === 'text' || responseType === 'arraybuffer') {
      return result as unknown as AxiosResponse
    }

    // 统一业务结构 { code, message, data }
    if (result && typeof result === 'object' && 'code' in result) {
      const payload = result as ApiResponse
      if (payload.code !== 0) {
        if (payload.code === 401) {
          handleUnauthorized()
        }
        return Promise.reject(new RequestError(payload.code, payload.message || '请求失败'))
      }
      return (payload.data !== undefined ? payload.data : payload) as unknown as AxiosResponse
    }

    return result as unknown as AxiosResponse
  },
  (error: AxiosError<{ message?: string }>) => {
    if (axios.isCancel(error)) {
      return Promise.reject(new RequestError(-2, '请求已取消'))
    }

    const status = error.response?.status ?? -1
    if (status === 401) {
      handleUnauthorized()
      return Promise.reject(
        new RequestError(401, error.response?.data?.message || '登录已过期，请重新登录')
      )
    }

    let message = error.response?.data?.message
    if (!message) {
      if (error.code === 'ECONNABORTED') {
        message = '请求超时，请稍后重试'
      } else if (!error.response) {
        message = '网络异常，请检查网络连接'
      } else {
        message = error.message || `请求失败（${status}）`
      }
    }
    return Promise.reject(new RequestError(status, message))
  }
)

function send<T>(config: RequestConfig): Promise<T> {
  const { skipAuth, ...rest } = config
  const finalConfig: AxiosRequestConfig = skipAuth
    ? { ...rest, headers: { ...rest.headers, [SKIP_AUTH_HEADER]: '1' } }
    : rest
  return axiosInstance.request(finalConfig) as unknown as Promise<T>
}

export const request = {
  get<T = unknown>(url: string, config: RequestConfig = {}) {
    return send<T>({ ...config, url, method: 'GET' })
  },
  post<T = unknown>(url: string, data?: unknown, config: RequestConfig = {}) {
    return send<T>({ ...config, url, method: 'POST', data })
  },
  put<T = unknown>(url: string, data?: unknown, config: RequestConfig = {}) {
    return send<T>({ ...config, url, method: 'PUT', data })
  },
  upload<T = unknown>(url: string, formData: FormData, config: RequestConfig = {}) {
    return send<T>({
      timeout: 30 * 60 * 1000,
      ...config,
      url,
      method: 'POST',
      data: formData,
    })
  },
}

export default request
