<template>
  <el-container class="layout-container" :class="{ 'is-mobile': isMobile }">
    <!-- 桌面端侧边栏 -->
    <el-aside v-if="!isMobile" :width="isCollapse ? '64px' : '220px'" class="layout-aside">
      <div class="logo">
        <img src="@/assets/logo.svg" alt="Logo" />
        <span v-show="!isCollapse">云手机</span>
      </div>
      <el-menu
        :default-active="activeMenu"
        :collapse="isCollapse"
        :unique-opened="true"
        background-color="#304156"
        text-color="#bfcbd9"
        active-text-color="#409eff"
        router
      >
        <template v-for="route in menuRoutes" :key="route.path">
          <el-menu-item v-if="!route.children" :index="`/${route.path}`">
            <el-icon><component :is="route.meta?.icon" /></el-icon>
            <span>{{ route.meta?.title }}</span>
          </el-menu-item>
          <el-sub-menu v-else :index="`/${route.path}`">
            <template #title>
              <el-icon><component :is="route.meta?.icon" /></el-icon>
              <span>{{ route.meta?.title }}</span>
            </template>
            <el-menu-item
              v-for="child in route.children"
              :key="child.path"
              :index="`/${route.path}/${child.path}`"
            >
              <el-icon><component :is="child.meta?.icon" /></el-icon>
              <span>{{ child.meta?.title }}</span>
            </el-menu-item>
          </el-sub-menu>
        </template>
      </el-menu>
    </el-aside>

    <!-- 移动端侧边栏抽屉 -->
    <el-drawer
      v-if="isMobile"
      v-model="drawerVisible"
      direction="ltr"
      :show-close="false"
      :with-header="false"
      size="220px"
      class="mobile-drawer"
    >
      <div class="logo">
        <img src="@/assets/logo.svg" alt="Logo" />
        <span>云手机</span>
      </div>
      <el-menu
        :default-active="activeMenu"
        :unique-opened="true"
        background-color="#304156"
        text-color="#bfcbd9"
        active-text-color="#409eff"
        router
        @select="onMenuSelect"
      >
        <template v-for="route in menuRoutes" :key="route.path">
          <el-menu-item v-if="!route.children" :index="`/${route.path}`">
            <el-icon><component :is="route.meta?.icon" /></el-icon>
            <span>{{ route.meta?.title }}</span>
          </el-menu-item>
          <el-sub-menu v-else :index="`/${route.path}`">
            <template #title>
              <el-icon><component :is="route.meta?.icon" /></el-icon>
              <span>{{ route.meta?.title }}</span>
            </template>
            <el-menu-item
              v-for="child in route.children"
              :key="child.path"
              :index="`/${route.path}/${child.path}`"
            >
              <el-icon><component :is="child.meta?.icon" /></el-icon>
              <span>{{ child.meta?.title }}</span>
            </el-menu-item>
          </el-sub-menu>
        </template>
      </el-menu>
    </el-drawer>

    <!-- 主体内容 -->
    <el-container class="layout-main">
      <!-- 顶部导航 -->
      <el-header class="layout-header" :class="{ 'mobile-header': isMobile }">
        <div class="header-left">
          <el-icon v-if="isMobile" class="menu-btn" @click="drawerVisible = true">
            <Expand />
          </el-icon>
          <el-icon v-else class="collapse-btn" @click="toggleCollapse">
            <component :is="isCollapse ? 'Expand' : 'Fold'" />
          </el-icon>
          <el-breadcrumb v-if="!isMobile" separator="/">
            <el-breadcrumb-item v-for="item in breadcrumbs" :key="item.path">
              {{ item.meta?.title }}
            </el-breadcrumb-item>
          </el-breadcrumb>
          <span v-else class="mobile-title">{{ currentTitle }}</span>
        </div>
        <div class="header-right">
          <el-dropdown @command="handleCommand" trigger="click">
            <span class="user-info">
              <el-avatar :size="isMobile ? 28 : 32" :src="userStore.user?.profile?.avatar">
                {{ userStore.username?.charAt(0)?.toUpperCase() }}
              </el-avatar>
              <span v-if="!isMobile" class="username">{{ userStore.username }}</span>
              <el-icon><ArrowDown /></el-icon>
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="profile">个人中心</el-dropdown-item>
                <el-dropdown-item command="settings">系统设置</el-dropdown-item>
                <el-dropdown-item divided command="logout">退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </el-header>

      <!-- 内容区域 -->
      <el-main class="layout-content" :class="{ 'mobile-content': isMobile }">
        <router-view v-slot="{ Component }">
          <transition name="fade" mode="out-in">
            <keep-alive :exclude="['DeviceMultiView', 'DeviceDetail']">
              <component :is="Component" />
            </keep-alive>
          </transition>
        </router-view>
      </el-main>
    </el-container>
  </el-container>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useUserStore } from '@/stores'
import { ElMessageBox } from 'element-plus'
import { useMobile } from '@/composables/useMobile'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()
const { isMobile } = useMobile()

const isCollapse = ref(false)
const drawerVisible = ref(false)

const activeMenu = computed(() => route.meta.activeMenu as string || route.path)

const breadcrumbs = computed(() => {
  const matched = route.matched.filter((item) => item.meta?.title)
  return matched
})

const currentTitle = computed(() => {
  const last = breadcrumbs.value[breadcrumbs.value.length - 1]
  return last?.meta?.title || ''
})

const menuRoutes = computed(() => {
  const routes = router.options.routes.find((r) => r.path === '/')?.children || []
  return routes.filter((r) => {
    if (r.meta?.hidden) return false
    const roles = r.meta?.roles as string[] | undefined
    if (roles && roles.length > 0 && !roles.includes(userStore.role)) return false
    return true
  })
})

function toggleCollapse() {
  isCollapse.value = !isCollapse.value
}

function onMenuSelect() {
  drawerVisible.value = false
}

async function handleCommand(command: string) {
  switch (command) {
    case 'profile':
      router.push('/profile')
      break
    case 'settings':
      router.push('/settings')
      break
    case 'logout':
      try {
        await ElMessageBox.confirm('确定要退出登录吗？', '提示', {
          type: 'warning',
        })
        await userStore.logout()
        router.push('/login')
      } catch (e) {
        // 取消
      }
      break
  }
}
</script>

<style lang="scss" scoped>
.layout-container {
  height: 100vh;
}

.layout-aside {
  background-color: #304156;
  transition: width 0.3s;
  overflow-x: hidden;
  transform: translateZ(0);

  .logo {
    height: 60px;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0 15px;
    color: #fff;
    font-size: 18px;
    font-weight: bold;

    img {
      width: 32px;
      height: 32px;
      margin-right: 10px;
    }
  }

  .el-menu {
    border-right: none;
  }
}

.layout-main {
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.layout-header {
  height: 60px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 20px;
  background: #fff;
  box-shadow: 0 1px 4px rgba(0, 21, 41, 0.08);
  flex-shrink: 0;

  .header-left {
    display: flex;
    align-items: center;
    min-width: 0;

    .collapse-btn,
    .menu-btn {
      font-size: 20px;
      cursor: pointer;
      margin-right: 15px;
      flex-shrink: 0;
    }
  }

  .header-right {
    flex-shrink: 0;

    .user-info {
      display: flex;
      align-items: center;
      cursor: pointer;

      .username {
        margin: 0 8px;
      }
    }
  }
}

.mobile-header {
  height: 48px;
  padding: 0 12px;

  .mobile-title {
    font-size: 16px;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
}

.layout-content {
  background: #f0f2f5;
  padding: 20px;
  overflow-y: auto;
}

.mobile-content {
  padding: 12px;
}

.mobile-drawer {
  :deep(.el-drawer__body) {
    padding: 0;
    background-color: #304156;
  }

  .logo {
    height: 60px;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0 15px;
    color: #fff;
    font-size: 18px;
    font-weight: bold;

    img {
      width: 32px;
      height: 32px;
      margin-right: 10px;
    }
  }

  .el-menu {
    border-right: none;
  }
}

.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.3s;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
