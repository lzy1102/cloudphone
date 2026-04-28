import { createRouter, createWebHistory, RouteRecordRaw } from 'vue-router'
import NProgress from 'nprogress'
import Cookie from 'js-cookie'
import { useUserStore } from '@/stores/user'

// 路由配置
export const constantRoutes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/login/index.vue'),
    meta: { title: '登录', hidden: true },
  },
  {
    path: '/register',
    name: 'Register',
    component: () => import('@/views/register/index.vue'),
    meta: { title: '注册', hidden: true },
  },
  {
    path: '/404',
    name: '404',
    component: () => import('@/views/error/404.vue'),
    meta: { title: '404', hidden: true },
  },
]

export const asyncRoutes: RouteRecordRaw[] = [
  {
    path: '/',
    component: () => import('@/layouts/DefaultLayout.vue'),
    redirect: '/dashboard',
    children: [
      {
        path: 'dashboard',
        name: 'Dashboard',
        component: () => import('@/views/dashboard/index.vue'),
        meta: { title: '仪表盘', icon: 'Odometer' },
      },
      {
        path: 'devices',
        name: 'Devices',
        component: () => import('@/views/device/index.vue'),
        meta: { title: '设备管理', icon: 'Cellphone' },
      },
      {
        path: 'devices/multi-view',
        name: 'DeviceMultiView',
        component: () => import('@/views/device/multi-view.vue'),
        meta: { title: '多设备视图', icon: 'Grid' },
      },
      {
        path: 'devices/:id',
        name: 'DeviceDetail',
        component: () => import('@/views/device/detail.vue'),
        meta: { title: '设备详情', hidden: true, activeMenu: '/devices' },
      },
      {
        path: 'backups',
        name: 'Backups',
        component: () => import('@/views/backup/index.vue'),
        meta: { title: '备份管理', icon: 'Folder', roles: ['admin', 'super_admin'] },
      },
      {
        path: 'scripts',
        name: 'Scripts',
        component: () => import('@/views/script/index.vue'),
        meta: { title: '自动化', icon: 'Cpu' },
      },
      {
        path: 'billing',
        name: 'Billing',
        component: () => import('@/views/billing/index.vue'),
        meta: { title: '计费中心', icon: 'Wallet' },
      },
      {
        path: 'profile',
        name: 'Profile',
        component: () => import('@/views/profile/index.vue'),
        meta: { title: '个人中心', hidden: true },
      },
      {
        path: 'settings',
        name: 'Settings',
        component: () => import('@/views/settings/index.vue'),
        meta: { title: '系统设置', icon: 'Setting' },
      },
      {
        path: 'notifications',
        name: 'Notifications',
        component: () => import('@/views/notifications/index.vue'),
        meta: { title: '通知中心', icon: 'Bell' },
      },
      {
        path: 'device-groups',
        name: 'DeviceGroups',
        component: () => import('@/views/device-groups/index.vue'),
        meta: { title: '设备分组', icon: 'FolderOpened' },
      },
      {
        path: 'proxies',
        name: 'Proxies',
        component: () => import('@/views/proxy/index.vue'),
        meta: { title: '代理管理', icon: 'Connection' },
      },
      {
        path: 'audit-logs',
        name: 'AuditLogs',
        component: () => import('@/views/audit-logs/index.vue'),
        meta: { title: '审计日志', icon: 'Document' },
      },
      {
        path: 'files',
        name: 'Files',
        component: () => import('@/views/files/index.vue'),
        meta: { title: '文件管理', icon: 'FolderOpened' },
      },
      {
        path: 'app-market',
        name: 'AppMarket',
        component: () => import('@/views/app-market/index.vue'),
        meta: { title: '应用商店', icon: 'Goods' },
      },
      {
        path: 'monitoring',
        name: 'Monitoring',
        component: () => import('@/views/monitoring/index.vue'),
        meta: { title: '性能监控', icon: 'DataAnalysis' },
      },
      {
        path: 'settings/login-history',
        name: 'LoginHistory',
        component: () => import('@/views/settings/login-history.vue'),
        meta: { title: '登录历史', hidden: true, activeMenu: '/settings' },
      },
      // 管理员路由
      {
        path: 'admin/users',
        name: 'AdminUsers',
        component: () => import('@/views/admin/users.vue'),
        meta: { title: '用户管理', icon: 'User', roles: ['admin', 'super_admin'] },
      },
      {
        path: 'admin/billing',
        name: 'AdminBilling',
        component: () => import('@/views/admin/billing.vue'),
        meta: { title: '计费管理', icon: 'Money', roles: ['admin', 'super_admin'] },
      },
      {
        path: 'admin/agents',
        name: 'AdminAgents',
        component: () => import('@/views/admin/agents.vue'),
        meta: { title: '节点管理', icon: 'Connection', roles: ['super_admin'] },
      },
      // 代理商路由
      {
        path: 'reseller/users',
        name: 'ResellerUsers',
        component: () => import('@/views/reseller/users.vue'),
        meta: { title: '子用户管理', icon: 'UserFilled', roles: ['reseller'] },
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/404',
    meta: { hidden: true },
  },
]

// 创建路由
const router = createRouter({
  history: createWebHistory(),
  routes: [...constantRoutes, ...asyncRoutes],
})

// 路由守卫
router.beforeEach(async (to, _from, next) => {
  NProgress.start()

  // 设置页面标题
  document.title = `${to.meta.title || ''} - 云手机`

  // 检查登录状态
  const token = Cookie.get('token')

  if (!token) {
    // 未登录
    if (to.path === '/login' || to.path === '/register') {
      next()
    } else {
      next(`/login?redirect=${to.path}`)
    }
    return
  }

  // 已登录，访问登录页则跳转首页
  if (to.path === '/login' || to.path === '/register') {
    next('/')
    return
  }

  // 确保用户状态已加载
  const userStore = useUserStore()
  if (!userStore.token) {
    const isAuthed = await userStore.checkAuth()
    if (!isAuthed) {
      next(`/login?redirect=${to.path}`)
      return
    }
  }

  // 检查权限
  const roles = to.meta.roles as string[] | undefined
  if (roles && roles.length > 0) {
    if (!roles.includes(userStore.role)) {
      next('/404')
      return
    }
  }

  next()
})

router.afterEach(() => {
  NProgress.done()
})

export default router
