<template>
  <div class="error-page">
    <div class="error-content">
      <h1>404</h1>
      <h2>页面未找到</h2>
      <p>抱歉，您访问的页面不存在</p>
      <el-button type="primary" @click="goHome">
        <el-icon><HomeFilled /></el-icon>
        返回首页
      </el-button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'
import { HomeFilled } from '@element-plus/icons-vue'

const router = useRouter()

function goHome() {
  router.push('/')
}
</script>

<style scoped>
.error-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, #f5f7fa 0%, #e4e7ed 100%);
}

.error-content {
  text-align: center;
}

.error-content h1 {
  font-size: 120px;
  margin: 0;
  color: var(--el-color-primary);
  font-weight: 700;
}

.error-content h2 {
  font-size: 24px;
  margin: 20px 0 10px;
  color: var(--el-text-color-primary);
}

.error-content p {
  color: var(--el-text-color-secondary);
  margin-bottom: 30px;
}
</style>
