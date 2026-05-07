<template>
  <el-config-provider :locale="zhCn">
    <router-view />
  </el-config-provider>
</template>

<script setup lang="ts">
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import { watch, onMounted } from 'vue'
import { useUserStore } from '@/stores/user'
import { useNotifyWebSocket } from '@/composables/useNotifyWebSocket'

const userStore = useUserStore()
const { start, stop } = useNotifyWebSocket()

onMounted(() => {
  if (userStore.isLoggedIn) {
    start()
  }
})

watch(() => userStore.isLoggedIn, (loggedIn) => {
  if (loggedIn) {
    start()
  } else {
    stop()
  }
})
</script>

<style>
#app {
  width: 100%;
  height: 100%;
}
</style>
