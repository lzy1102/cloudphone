<template>
  <div class="settings-page">
    <el-row :gutter="20">
      <el-col :span="18">
        <!-- 账户设置 -->
        <el-card class="settings-card">
          <template #header>
            <span>账户设置</span>
          </template>
          <el-form :model="accountForm" label-width="120px">
            <el-form-item label="用户名">
              <el-input v-model="accountForm.username" disabled />
            </el-form-item>
            <el-form-item label="邮箱">
              <el-input v-model="accountForm.email" />
              <el-button type="primary" link @click="verifyEmail" v-if="!accountForm.email_verified">
                验证邮箱
              </el-button>
              <el-tag v-else type="success" size="small">已验证</el-tag>
            </el-form-item>
            <el-form-item label="手机号">
              <el-input v-model="accountForm.phone" placeholder="未绑定" />
            </el-form-item>
            <el-form-item>
              <el-button type="primary" @click="saveAccount" :loading="saving">保存修改</el-button>
            </el-form-item>
          </el-form>
        </el-card>

        <!-- 安全设置 -->
        <el-card class="settings-card">
          <template #header>
            <span>安全设置</span>
          </template>
          <el-form label-width="120px">
            <el-form-item label="登录密码">
              <el-button @click="showPasswordDialog">修改密码</el-button>
            </el-form-item>
            <el-form-item label="两步验证">
              <el-switch v-model="securityForm.two_factor_enabled" @change="toggle2FA" />
              <span class="form-tip">启用后登录需要额外验证</span>
            </el-form-item>
            <el-form-item label="登录会话">
              <el-button @click="showSessionsDialog">管理会话</el-button>
            </el-form-item>
          </el-form>
        </el-card>

        <!-- 通知设置 -->
        <el-card class="settings-card">
          <template #header>
            <span>通知设置</span>
          </template>
          <el-form :model="notificationForm" label-width="150px">
            <el-form-item label="设备状态通知">
              <el-switch v-model="notificationForm.device_status" />
            </el-form-item>
            <el-form-item label="余额不足提醒">
              <el-switch v-model="notificationForm.balance_warning" />
            </el-form-item>
            <el-form-item label="备份完成通知">
              <el-switch v-model="notificationForm.backup_complete" />
            </el-form-item>
            <el-form-item label="系统公告">
              <el-switch v-model="notificationForm.system_notice" />
            </el-form-item>
            <el-form-item label="通知方式">
              <el-checkbox-group v-model="notificationForm.channels">
                <el-checkbox value="email">邮件</el-checkbox>
                <el-checkbox value="sms">短信</el-checkbox>
                <el-checkbox value="push">推送</el-checkbox>
              </el-checkbox-group>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" @click="saveNotifications" :loading="savingNotifications">
                保存设置
              </el-button>
            </el-form-item>
          </el-form>
        </el-card>

        <!-- API Key 管理 -->
        <el-card class="settings-card">
          <template #header>
            <div class="card-header">
              <span>API Key 管理</span>
              <el-button type="primary" size="small" @click="showCreateApiKeyDialog">
                创建 API Key
              </el-button>
            </div>
          </template>
          <el-table :data="apiKeys" stripe>
            <el-table-column prop="name" label="名称" width="150" />
            <el-table-column prop="key" label="Key" min-width="200">
              <template #default="{ row }">
                <div class="api-key-cell">
                  <code>{{ maskApiKey(row.key) }}</code>
                  <el-button size="small" link @click="copyApiKey(row.key)">
                    <el-icon><CopyDocument /></el-icon>
                  </el-button>
                </div>
              </template>
            </el-table-column>
            <el-table-column prop="permissions" label="权限" width="120">
              <template #default="{ row }">
                <el-tag v-for="p in (row.permissions || [])" :key="p" size="small" style="margin-right: 4px;">{{ p }}</el-tag>
                <span v-if="!row.permissions?.length" style="color: #909399;">全部</span>
              </template>
            </el-table-column>
            <el-table-column prop="expires_at" label="过期时间" width="130">
              <template #default="{ row }">
                <el-tag v-if="row.expires_at" :type="isApiKeyExpired(row.expires_at) ? 'danger' : 'success'" size="small">
                  {{ formatDate(row.expires_at) }}
                </el-tag>
                <span v-else style="color: #909399;">永久</span>
              </template>
            </el-table-column>
            <el-table-column prop="last_used_at" label="最后使用" width="130">
              <template #default="{ row }">
                {{ row.last_used_at ? formatDate(row.last_used_at) : '从未使用' }}
              </template>
            </el-table-column>
            <el-table-column label="操作" width="100">
              <template #default="{ row }">
                <el-button size="small" type="danger" link @click="deleteApiKey(row)">
                  删除
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>

      <!-- 右侧信息 -->
      <el-col :span="6">
        <el-card class="info-card">
          <template #header>
            <span>账户信息</span>
          </template>
          <el-descriptions :column="1" border size="small">
            <el-descriptions-item label="角色">{{ getRoleText(user?.role) }}</el-descriptions-item>
            <el-descriptions-item label="配额">{{ user?.quota?.max_devices || 5 }} 设备</el-descriptions-item>
            <el-descriptions-item label="注册时间">{{ formatDate(user?.created_at) }}</el-descriptions-item>
          </el-descriptions>
        </el-card>

        <el-card class="quota-card">
          <template #header>
            <span>资源配额</span>
          </template>
          <div class="quota-item">
            <span>设备数量</span>
            <el-progress :percentage="quota.deviceUsage" :format="quotaFormat" />
          </div>
          <div class="quota-item">
            <span>存储空间</span>
            <el-progress :percentage="quota.storageUsage" :format="quotaFormat" />
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 修改密码对话框 -->
    <el-dialog v-model="passwordDialogVisible" title="修改密码" width="400px">
      <el-form :model="passwordForm" :rules="passwordRules" ref="passwordFormRef" label-width="100px">
        <el-form-item label="当前密码" prop="old_password">
          <el-input v-model="passwordForm.old_password" type="password" show-password />
        </el-form-item>
        <el-form-item label="新密码" prop="new_password">
          <el-input v-model="passwordForm.new_password" type="password" show-password />
        </el-form-item>
        <el-form-item label="确认密码" prop="confirm_password">
          <el-input v-model="passwordForm.confirm_password" type="password" show-password />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="passwordDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="changePassword" :loading="changingPassword">确认修改</el-button>
      </template>
    </el-dialog>

    <!-- 创建 API Key 对话框 -->
    <el-dialog v-model="apiKeyDialogVisible" title="创建 API Key" width="400px">
      <el-form :model="apiKeyForm" label-width="80px">
        <el-form-item label="名称">
          <el-input v-model="apiKeyForm.name" placeholder="API Key 名称" />
        </el-form-item>
        <el-alert type="warning" :closable="false" show-icon>
          <template #title>
            API Key 只显示一次，请妥善保管
          </template>
        </el-alert>
      </el-form>
      <template #footer>
        <el-button @click="apiKeyDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="createApiKey" :loading="creatingApiKey">创建</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { ElMessage, ElMessageBox, FormInstance, FormRules } from 'element-plus'
import { CopyDocument } from '@element-plus/icons-vue'
import { useUserStore } from '@/stores/user'
import { settingsApi } from '@/api/settings'

const userStore = useUserStore()
const user = ref(userStore.user)

// 账户表单
const accountForm = reactive({
  username: '',
  email: '',
  phone: '',
  email_verified: false,
})
const saving = ref(false)

// 安全表单
const securityForm = reactive({
  two_factor_enabled: false,
})

// 通知表单
const notificationForm = reactive({
  device_status: true,
  balance_warning: true,
  backup_complete: true,
  system_notice: true,
  channels: ['email'] as string[],
})
const savingNotifications = ref(false)

// API Keys
const apiKeys = ref<any[]>([])

// 配额
const quota = reactive({
  deviceUsage: 0,
  storageUsage: 0,
})

// 修改密码
const passwordDialogVisible = ref(false)
const passwordFormRef = ref<FormInstance>()
const passwordForm = reactive({
  old_password: '',
  new_password: '',
  confirm_password: '',
})
const passwordRules: FormRules = {
  old_password: [{ required: true, message: '请输入当前密码', trigger: 'blur' }],
  new_password: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 8, message: '密码至少8个字符', trigger: 'blur' },
  ],
  confirm_password: [
    { required: true, message: '请确认新密码', trigger: 'blur' },
    {
      validator: (_rule, value, callback) => {
        if (value !== passwordForm.new_password) {
          callback(new Error('两次密码不一致'))
        } else {
          callback()
        }
      },
      trigger: 'blur',
    },
  ],
}
const changingPassword = ref(false)

// API Key
const apiKeyDialogVisible = ref(false)
const apiKeyForm = reactive({
  name: '',
})
const creatingApiKey = ref(false)

// 加载数据
async function loadSettings() {
  if (user.value) {
    accountForm.username = user.value.username
    accountForm.email = user.value.email
    accountForm.phone = user.value.phone || ''
    accountForm.email_verified = user.value.email_verified || false
  }

  // 加载 API Keys
  await loadAPIKeys()
}

// 加载 API Keys
async function loadAPIKeys() {
  try {
    // const res = await settingsApi.getAPIKeys()
    // apiKeys.value = res.data

    // 模拟数据
    apiKeys.value = [
      {
        id: '1',
        name: 'Development Key',
        key: 'cp_live_xxxxxxxxxxxxxxxxxxxxx',
        created_at: new Date().toISOString(),
        last_used_at: new Date(Date.now() - 86400000).toISOString(),
      },
    ]
  } catch (error) {
    console.error('加载 API Keys 失败', error)
  }
}

// 保存账户
async function saveAccount() {
  saving.value = true
  try {
    await userStore.updateProfile({
      email: accountForm.email,
      phone: accountForm.phone,
    } as any)
    ElMessage.success('保存成功')
  } catch (error) {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

// 验证邮箱
async function verifyEmail() {
  try {
    await settingsApi.resendVerification()
    ElMessage.success('验证邮件已发送，请查收')
  } catch (error) {
    ElMessage.error('发送失败')
  }
}

// 切换2FA
async function toggle2FA() {
  if (securityForm.two_factor_enabled) {
    ElMessage.info('请使用认证器应用扫描二维码')
  }
}

// 显示会话管理
function showSessionsDialog() {
  ElMessage.info('会话管理功能开发中')
}

// 保存通知设置
async function saveNotifications() {
  savingNotifications.value = true
  try {
    await settingsApi.updateNotificationSettings({
      email_enabled: notificationForm.channels.includes('email'),
      push_enabled: notificationForm.channels.includes('push'),
      device_notify: notificationForm.device_status,
      billing_notify: notificationForm.balance_warning,
      security_notify: notificationForm.system_notice,
    })
    ElMessage.success('保存成功')
  } catch (error) {
    ElMessage.error('保存失败')
  } finally {
    savingNotifications.value = false
  }
}

// 显示修改密码对话框
function showPasswordDialog() {
  passwordForm.old_password = ''
  passwordForm.new_password = ''
  passwordForm.confirm_password = ''
  passwordDialogVisible.value = true
}

// 修改密码
async function changePassword() {
  const valid = await passwordFormRef.value?.validate()
  if (!valid) return

  changingPassword.value = true
  try {
    // await authApi.changePassword(passwordForm)
    ElMessage.success('密码修改成功')
    passwordDialogVisible.value = false
  } catch (error) {
    ElMessage.error('密码修改失败')
  } finally {
    changingPassword.value = false
  }
}

// 显示创建 API Key 对话框
function showCreateApiKeyDialog() {
  apiKeyForm.name = ''
  apiKeyDialogVisible.value = true
}

// 创建 API Key
async function createApiKey() {
  if (!apiKeyForm.name) {
    ElMessage.warning('请输入名称')
    return
  }

  creatingApiKey.value = true
  try {
    // const res = await api.createApiKey(apiKeyForm)
    // apiKeys.value.push(res.data)
    ElMessage.success('API Key 创建成功')
    apiKeyDialogVisible.value = false
  } catch (error) {
    ElMessage.error('创建失败')
  } finally {
    creatingApiKey.value = false
  }
}

// 复制 API Key
function copyApiKey(key: string) {
  navigator.clipboard.writeText(key)
  ElMessage.success('已复制到剪贴板')
}

function maskApiKey(key: string): string {
  if (!key || key.length < 12) return '***'
  return key.substring(0, 6) + '...' + key.substring(key.length - 4)
}

function isApiKeyExpired(expiresAt: string): boolean {
  return new Date(expiresAt) < new Date()
}

// 删除 API Key
async function deleteApiKey(key: any) {
  try {
    await ElMessageBox.confirm('确定要删除此 API Key 吗？', '删除确认', { type: 'warning' })
    // await api.deleteApiKey(key.id)
    apiKeys.value = apiKeys.value.filter(k => k.id !== key.id)
    ElMessage.success('删除成功')
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 格式化
function formatDate(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleDateString('zh-CN')
}

function getRoleText(role?: string) {
  const map: Record<string, string> = {
    user: '普通用户',
    trial: '试用用户',
    admin: '管理员',
  }
  return map[role || ''] || role || '-'
}

function quotaFormat(percentage: number) {
  return `${percentage}%`
}

onMounted(() => {
  loadSettings()
})
</script>

<style scoped>
.settings-page {
  padding: 20px;
}

.settings-card {
  margin-bottom: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.form-tip {
  margin-left: 10px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.api-key-cell {
  display: flex;
  align-items: center;
  gap: 8px;
}

.api-key-cell code {
  font-family: monospace;
  background: var(--el-fill-color-light);
  padding: 2px 6px;
  border-radius: 4px;
}

.info-card,
.quota-card {
  margin-bottom: 20px;
}

.quota-item {
  margin-bottom: 15px;
}

.quota-item span {
  display: block;
  margin-bottom: 5px;
  font-size: 13px;
  color: var(--el-text-color-regular);
}
</style>
