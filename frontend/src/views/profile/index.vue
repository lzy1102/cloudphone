<template>
  <div class="profile-page">
    <el-row :gutter="20">
      <el-col :span="8">
        <el-card class="profile-card">
          <div class="avatar-section">
            <el-avatar :size="100" :src="user?.avatar">
              {{ user?.username?.charAt(0).toUpperCase() }}
            </el-avatar>
            <el-button size="small" class="change-avatar-btn">更换头像</el-button>
          </div>
          <h3 class="username">{{ user?.username }}</h3>
          <p class="email">{{ user?.email }}</p>
          <el-tag :type="getRoleType(user?.role)" size="small">
            {{ getRoleText(user?.role) }}
          </el-tag>
        </el-card>
      </el-col>

      <el-col :span="16">
        <el-card>
          <el-tabs v-model="activeTab">
            <el-tab-pane label="基本信息" name="info">
              <el-form :model="profileForm" label-width="100px">
                <el-form-item label="用户名">
                  <el-input v-model="profileForm.username" disabled />
                </el-form-item>
                <el-form-item label="昵称">
                  <el-input v-model="profileForm.nickname" placeholder="设置昵称" />
                </el-form-item>
                <el-form-item label="邮箱">
                  <el-input v-model="profileForm.email" />
                </el-form-item>
                <el-form-item label="手机号">
                  <el-input v-model="profileForm.phone" placeholder="绑定手机号" />
                </el-form-item>
                <el-form-item label="个人简介">
                  <el-input v-model="profileForm.bio" type="textarea" :rows="3" placeholder="介绍一下自己" />
                </el-form-item>
                <el-form-item>
                  <el-button type="primary" @click="saveProfile" :loading="saving">保存修改</el-button>
                </el-form-item>
              </el-form>
            </el-tab-pane>

            <el-tab-pane label="安全设置" name="security">
              <el-form label-width="120px">
                <el-form-item label="登录密码">
                  <el-button @click="showPasswordDialog">修改密码</el-button>
                </el-form-item>
                <!-- 开发阶段暂时隐藏两步验证
                <el-form-item label="两步验证">
                  <el-switch v-model="twoFactorEnabled" />
                </el-form-item>
                -->
              </el-form>
            </el-tab-pane>
          </el-tabs>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { useUserStore } from '@/stores/user'

const userStore = useUserStore()
const user = ref(userStore.user)

const activeTab = ref('info')
const saving = ref(false)

const profileForm = reactive({
  username: '',
  nickname: '',
  email: '',
  phone: '',
  bio: '',
})

function getRoleType(role?: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger' | 'primary'> = {
    user: '',
    reseller: 'warning',
    admin: 'success',
    super_admin: 'danger',
  }
  return map[role || ''] || ''
}

function getRoleText(role?: string) {
  const map: Record<string, string> = {
    user: '普通用户',
    reseller: '代理商',
    admin: '管理员',
    super_admin: '超级管理员',
  }
  return map[role || ''] || role || '-'
}

async function saveProfile() {
  saving.value = true
  try {
    await userStore.updateProfile(profileForm)
    ElMessage.success('保存成功')
  } catch (error) {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

function showPasswordDialog() {
  ElMessage.info('密码修改功能开发中')
}

onMounted(() => {
  if (user.value) {
    profileForm.username = user.value.username
    profileForm.nickname = user.value.nickname || ''
    profileForm.email = user.value.email
    profileForm.phone = user.value.phone || ''
    profileForm.bio = user.value.bio || ''
  }
})
</script>

<style scoped>
.profile-page {
  padding: 20px;
}

.profile-card {
  text-align: center;
  padding: 20px;
}

.avatar-section {
  margin-bottom: 20px;
}

.change-avatar-btn {
  display: block;
  margin: 10px auto 0;
}

.username {
  margin: 0 0 5px 0;
}

.email {
  color: var(--el-text-color-secondary);
  margin: 0 0 10px 0;
  font-size: 14px;
}
</style>
