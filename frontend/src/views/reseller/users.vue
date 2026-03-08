<template>
  <div class="reseller-users-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>子用户管理</span>
          <el-button type="primary" @click="showCreateDialog">
            <el-icon><Plus /></el-icon>
            创建子用户
          </el-button>
        </div>
      </template>

      <!-- 统计信息 -->
      <el-row :gutter="20" class="stats-row">
        <el-col :span="6">
          <div class="stat-item">
            <div class="stat-value">{{ stats.totalUsers }}</div>
            <div class="stat-label">子用户总数</div>
          </div>
        </el-col>
        <el-col :span="6">
          <div class="stat-item">
            <div class="stat-value">{{ stats.activeUsers }}</div>
            <div class="stat-label">活跃用户</div>
          </div>
        </el-col>
        <el-col :span="6">
          <div class="stat-item">
            <div class="stat-value">{{ stats.totalDevices }}</div>
            <div class="stat-label">设备总数</div>
          </div>
        </el-col>
        <el-col :span="6">
          <div class="stat-item">
            <div class="stat-value">¥{{ stats.totalConsumption.toFixed(2) }}</div>
            <div class="stat-label">总消费</div>
          </div>
        </el-col>
      </el-row>

      <!-- 搜索 -->
      <el-form :inline="true" class="filter-form">
        <el-form-item label="搜索">
          <el-input v-model="filter.keyword" placeholder="用户名/邮箱" clearable @keyup.enter="loadUsers" style="width: 200px" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="filter.status" placeholder="全部" clearable @change="loadUsers" style="width: 100px">
            <el-option label="正常" value="active" />
            <el-option label="禁用" value="disabled" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="loadUsers">搜索</el-button>
        </el-form-item>
      </el-form>

      <!-- 用户列表 -->
      <el-table :data="users" v-loading="loading" stripe>
        <el-table-column prop="username" label="用户名" width="120" />
        <el-table-column prop="email" label="邮箱" width="200" />
        <el-table-column prop="balance" label="余额" width="100">
          <template #default="{ row }">
            ¥{{ row.balance?.toFixed(2) || '0.00' }}
          </template>
        </el-table-column>
        <el-table-column prop="device_count" label="设备数" width="80" />
        <el-table-column prop="status" label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'danger'" size="small">
              {{ row.status === 'active' ? '正常' : '禁用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" width="160">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="250" fixed="right">
          <template #default="{ row }">
            <el-button size="small" text @click="editUser(row)">编辑</el-button>
            <el-button size="small" text @click="rechargeUser(row)">充值</el-button>
            <el-button size="small" text @click="setQuota(row)">配额</el-button>
            <el-button size="small" text type="danger" @click="toggleStatus(row)">
              {{ row.status === 'active' ? '禁用' : '启用' }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页 -->
      <el-pagination
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :total="total"
        :page-sizes="[20, 50, 100]"
        layout="total, sizes, prev, pager, next"
        background
        @current-change="loadUsers"
        @size-change="loadUsers"
      />
    </el-card>

    <!-- 创建/编辑子用户对话框 -->
    <el-dialog v-model="dialogVisible" :title="editingUser ? '编辑子用户' : '创建子用户'" width="450px">
      <el-form :model="userForm" :rules="userRules" ref="formRef" label-width="100px">
        <el-form-item label="用户名" prop="username">
          <el-input v-model="userForm.username" :disabled="!!editingUser" />
        </el-form-item>
        <el-form-item label="邮箱" prop="email">
          <el-input v-model="userForm.email" />
        </el-form-item>
        <el-form-item label="密码" prop="password" v-if="!editingUser">
          <el-input v-model="userForm.password" type="password" show-password />
        </el-form-item>
        <el-form-item label="最大设备数">
          <el-input-number v-model="userForm.max_devices" :min="1" :max="100" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveUser" :loading="saving">保存</el-button>
      </template>
    </el-dialog>

    <!-- 充值对话框 -->
    <el-dialog v-model="rechargeDialogVisible" title="余额充值" width="400px">
      <el-form :model="rechargeForm" label-width="100px">
        <el-form-item label="用户">
          <span>{{ rechargeForm.username }}</span>
        </el-form-item>
        <el-form-item label="当前余额">
          <span>¥{{ rechargeForm.currentBalance.toFixed(2) }}</span>
        </el-form-item>
        <el-form-item label="充值金额">
          <el-input-number v-model="rechargeForm.amount" :min="1" :max="10000" :precision="2" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="rechargeForm.remark" type="textarea" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="rechargeDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="doRecharge" :loading="recharging">确认充值</el-button>
      </template>
    </el-dialog>

    <!-- 配额设置对话框 -->
    <el-dialog v-model="quotaDialogVisible" title="配额设置" width="400px">
      <el-form :model="quotaForm" label-width="120px">
        <el-form-item label="最大设备数">
          <el-input-number v-model="quotaForm.max_devices" :min="1" :max="100" />
        </el-form-item>
        <el-form-item label="最大运行设备">
          <el-input-number v-model="quotaForm.max_running" :min="1" :max="100" />
        </el-form-item>
        <el-form-item label="存储空间 (GB)">
          <el-input-number v-model="quotaForm.max_storage" :min="1" :max="100" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="quotaDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveQuota" :loading="savingQuota">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { ElMessage, ElMessageBox, FormInstance, FormRules } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'

interface SubUser {
  id: string
  username: string
  email: string
  balance?: number
  device_count: number
  status: string
  created_at: string
}

const loading = ref(false)
const saving = ref(false)
const recharging = ref(false)
const savingQuota = ref(false)
const dialogVisible = ref(false)
const rechargeDialogVisible = ref(false)
const quotaDialogVisible = ref(false)
const editingUser = ref<SubUser | null>(null)
const users = ref<SubUser[]>([])
const total = ref(0)
const currentPage = ref(1)
const pageSize = ref(20)

const stats = reactive({
  totalUsers: 10,
  activeUsers: 8,
  totalDevices: 45,
  totalConsumption: 2580.00,
})

const filter = reactive({
  keyword: '',
  status: '',
})

const formRef = ref<FormInstance>()
const userForm = reactive({
  username: '',
  email: '',
  password: '',
  max_devices: 5,
})

const userRules: FormRules = {
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  email: [{ required: true, message: '请输入邮箱', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
}

const rechargeForm = reactive({
  user_id: '',
  username: '',
  currentBalance: 0,
  amount: 100,
  remark: '',
})

const quotaForm = reactive({
  user_id: '',
  max_devices: 5,
  max_running: 3,
  max_storage: 10,
})

// 加载用户列表
async function loadUsers() {
  loading.value = true
  try {
    // const res = await resellerApi.getSubUsers({
    //   page: currentPage.value,
    //   page_size: pageSize.value,
    //   keyword: filter.keyword,
    //   status: filter.status,
    // })
    // users.value = res.data.items
    // total.value = res.data.total

    // 模拟数据
    users.value = [
      {
        id: '1',
        username: 'sub001',
        email: 'sub001@example.com',
        balance: 50.00,
        device_count: 3,
        status: 'active',
        created_at: new Date().toISOString(),
      },
      {
        id: '2',
        username: 'sub002',
        email: 'sub002@example.com',
        balance: 120.50,
        device_count: 5,
        status: 'active',
        created_at: new Date(Date.now() - 86400000).toISOString(),
      },
    ]
    total.value = 2
  } catch (error) {
    ElMessage.error('加载失败')
  } finally {
    loading.value = false
  }
}

// 显示创建对话框
function showCreateDialog() {
  editingUser.value = null
  userForm.username = ''
  userForm.email = ''
  userForm.password = ''
  userForm.max_devices = 5
  dialogVisible.value = true
}

// 编辑用户
function editUser(user: SubUser) {
  editingUser.value = user
  userForm.username = user.username
  userForm.email = user.email
  userForm.max_devices = 5
  dialogVisible.value = true
}

// 保存用户
async function saveUser() {
  const valid = await formRef.value?.validate()
  if (!valid) return

  saving.value = true
  try {
    if (editingUser.value) {
      // await resellerApi.updateSubUser(editingUser.value.id, userForm)
      ElMessage.success('更新成功')
    } else {
      // await resellerApi.createSubUser(userForm)
      ElMessage.success('创建成功')
    }
    dialogVisible.value = false
    loadUsers()
  } catch (error) {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

// 切换状态
async function toggleStatus(user: SubUser) {
  try {
    const action = user.status === 'active' ? '禁用' : '启用'
    await ElMessageBox.confirm(`确定要${action}用户 "${user.username}" 吗？`, '确认操作', { type: 'warning' })
    // await resellerApi.toggleSubUserStatus(user.id)
    ElMessage.success('操作成功')
    loadUsers()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('操作失败')
    }
  }
}

// 充值
function rechargeUser(user: SubUser) {
  rechargeForm.user_id = user.id
  rechargeForm.username = user.username
  rechargeForm.currentBalance = user.balance || 0
  rechargeForm.amount = 100
  rechargeForm.remark = ''
  rechargeDialogVisible.value = true
}

// 执行充值
async function doRecharge() {
  recharging.value = true
  try {
    // await resellerApi.rechargeSubUser(rechargeForm.user_id, {
    //   amount: rechargeForm.amount,
    //   remark: rechargeForm.remark,
    // })
    ElMessage.success('充值成功')
    rechargeDialogVisible.value = false
    loadUsers()
  } catch (error) {
    ElMessage.error('充值失败')
  } finally {
    recharging.value = false
  }
}

// 设置配额
function setQuota(user: SubUser) {
  quotaForm.user_id = user.id
  quotaForm.max_devices = 5
  quotaForm.max_running = 3
  quotaForm.max_storage = 10
  quotaDialogVisible.value = true
}

// 保存配额
async function saveQuota() {
  savingQuota.value = true
  try {
    // await resellerApi.setSubUserQuota(quotaForm.user_id, quotaForm)
    ElMessage.success('配额设置成功')
    quotaDialogVisible.value = false
  } catch (error) {
    ElMessage.error('设置失败')
  } finally {
    savingQuota.value = false
  }
}

// 格式化时间
function formatTime(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

onMounted(() => {
  loadUsers()
})
</script>

<style scoped>
.reseller-users-page {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.stats-row {
  margin-bottom: 20px;
}

.stat-item {
  text-align: center;
  padding: 20px;
  background: var(--el-fill-color-light);
  border-radius: 8px;
}

.stat-value {
  font-size: 24px;
  font-weight: bold;
  color: var(--el-color-primary);
}

.stat-label {
  font-size: 14px;
  color: var(--el-text-color-secondary);
  margin-top: 8px;
}

.filter-form {
  margin-bottom: 20px;
}
</style>
