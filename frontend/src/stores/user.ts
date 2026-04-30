import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import Cookie from 'js-cookie'
import { authApi, type User } from '@/api'
import { appConfig } from '@/config'

export const useUserStore = defineStore('user', () => {
  // 状态
  const user = ref<User | null>(null)
  const token = ref<string | null>(null)

  // 计算属性
  const isLoggedIn = computed(() => !!token.value)
  const username = computed(() => user.value?.username || '')
  const role = computed(() => user.value?.role || '')
  const balance = computed(() => user.value?.balance?.minutes || 0)

  // 是否是管理员
  const isAdmin = computed(() => role.value === 'admin')

  // 是否是超级管理员 (已废弃，统一使用 admin)
  const isSuperAdmin = computed(() => role.value === 'admin')

  // 是否是代理商 (已废弃)
  const isReseller = computed(() => false)

  // 登录
  async function login(email: string, password: string, twoFACode?: string) {
    const res = await authApi.login({ email, password, two_fa_code: twoFACode })
    const { access_token, user: userData } = res.data

    // 保存 Token
    token.value = access_token
    Cookie.set(appConfig.cookie.tokenName, access_token, { expires: appConfig.cookie.tokenExpires })

    // 保存用户信息
    user.value = userData

    return res
  }

  // 登出
  async function logout() {
    try {
      await authApi.logout()
    } catch (e) {
      // 忽略错误
    }

    // 清除状态
    token.value = null
    user.value = null
    Cookie.remove(appConfig.cookie.tokenName)
  }

  // 获取用户信息
  async function fetchUser() {
    const res = await authApi.getCurrentUser()
    user.value = res.data
    return res.data
  }

  // 检查登录状态
  async function checkAuth() {
    const savedToken = Cookie.get(appConfig.cookie.tokenName)
    if (!savedToken) {
      return false
    }

    token.value = savedToken

    try {
      await fetchUser()
      return true
    } catch (e) {
      token.value = null
      user.value = null
      Cookie.remove(appConfig.cookie.tokenName)
      return false
    }
  }

  // 更新用户信息
  function updateUser(userData: Partial<User>) {
    if (user.value) {
      user.value = { ...user.value, ...userData }
    }
  }

  // 更新用户资料
  async function updateProfile(data: { nickname?: string; avatar?: string; bio?: string }) {
    try {
      const resp = await authApi.updateProfile(data)
      if (resp.data && user.value) {
        user.value = { ...user.value, ...resp.data }
      }
    } catch (err) {
      console.error('Failed to update profile:', err)
      throw err
    }
  }

  return {
    // 状态
    user,
    token,
    // 计算属性
    isLoggedIn,
    username,
    role,
    balance,
    isAdmin,
    isSuperAdmin,
    isReseller,
    // 方法
    login,
    logout,
    fetchUser,
    checkAuth,
    updateUser,
    updateProfile,
  }
})

export default useUserStore
