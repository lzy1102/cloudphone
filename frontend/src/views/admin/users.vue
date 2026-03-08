<template>
  <div class="admin-users-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>用户管理</span>
          <el-button type="primary" @click="showCreateDialog">
            <el-icon><Plus /></el-icon>
            创建用户
          </el-button>
        </div>
      </template>

      <!-- 筛选条件 -->
      <el-form :inline="true" class="filter-form">
        <el-form-item label="搜索">
          <el-input v-model="filter.keyword" placeholder="用户名/邮箱/手机" clearable @keyup.enter="loadUsers" style="width: 200px" />
        </el-form-item>
        <el-form-item label="角色">
          <el-select v-model="filter.role" placeholder="全部" clearable @change="loadUsers" style="width: 120px">
            <el-option label="普通用户" value="user" />
            <el-option label="代理商" value="reseller" />
            <el-option label="管理员" value="admin" />
          </el-select>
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
        <el-table-column prop="phone" label="手机号" width="130" />
        <el-table-column prop="role" label="角色" width="100">
          <template #default="{ row }">
            <el-tag :type="getRoleType(row.role)" size="small">
              {{ getRoleText(row.role) }}
            </el-tag>
          </template>
        </el-table-column>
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
        <el-table-column prop="created_at" label="注册时间" width="160">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template #default="{ row }">
            <el-button size="small" text @click="editUser(row)">编辑</el-button>
            <el-button size="small" text @click="showQuotaDialog(row)">配额</el-button>
            <el-button size="small" text type="danger" @click="toggleUserStatus(row)">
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

    <!-- 创建/编辑用户对话框 -->
    <el-dialog v-model="dialogVisible" :title="editingUser ? '编辑用户' : '创建用户'" width="500px">
      <el-form :model="userForm" :rules="userRules" ref="formRef" label-width="100px">
        <el-form-item label="用户名" prop="username">
          <el-input v-model="userForm.username" :disabled="!!editingUser" />
        </el-form-item>
        <el-form-item label="邮箱" prop="email">
          <el-input v-model="userForm.email" />
        </el-form-item>
        <el-form-item label="手机号">
          <el-input v-model="userForm.phone" />
        </el-form-item>
        <el-form-item label="密码" prop="password" v-if="!editingUser">
          <el-input v-model="userForm.password" type="password" show-password />
        </el-form-item>
        <el-form-item label="角色" prop="role">
          <el-select v-model="userForm.role" style="width: 100%">
            <el-option label="普通用户" value="user" />
            <el-option label="代理商" value="reseller" />
            <el-option label="管理员" value="admin" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveUser" :loading="saving">保存</el-button>
      </template>
    </el-dialog>

    <!-- 配额设置对话框 -->
    <el-dialog v-model="quotaDialogVisible" title="配额设置" width="400px">
      <el-form :model="quotaForm" label-width="120px">
        <el-form-item label="最大设备数">
          <el-input-number v-model="quotaForm.max_devices" :min="0" :max="100" />
        </el-form-item>
        <el-form-item label="最大运行设备">
          <el-input-number v-model="quotaForm.max_running_devices" :min="0" :max="100" />
        </el-form-item>
        <el-form-item label="存储空间 (GB)">
          <el-input-number v-model="quotaForm.max_storage_gb" :min="0" :max="1000" />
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

interface User {
  id: string
  username: string
  email: string
  phone?: string
  role: string
  balance?: number
  device_count: number
  status: string
  created_at: string
}

const loading = ref(false)
const saving = ref(false)
const savingQuota = ref(false)
const dialogVisible = ref(false)
const quotaDialogVisible = ref(false)
const editingUser = ref<User | null>(null)
const users = ref<User[]>([])
const total = ref(0)
const currentPage = ref(1)
const pageSize = ref(20)

const formRef = ref<FormInstance>()
const userForm = reactive({
  username: '',
  email: '',
  phone: '',
  password: '',
  role: 'user',
})

const userRules: FormRules = {
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  email: [{ required: true, message: '请输入邮箱', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
  role: [{ required: true, message: '请选择角色', trigger: 'change' }],
}

const quotaForm = reactive({
  user_id: '',
  max_devices: 5,
  max_running_devices: 3,
  max_storage_gb: 10,
})

const filter = reactive({
  keyword: '',
  role: '',
  status: '',
})

// 加载用户列表
async function loadUsers() {
  loading.value = true
  try {
    // const res = await adminApi.getUsers({
    //   page: currentPage.value,
    //   page_size: pageSize.value,
    //   keyword: filter.keyword,
    //   role: filter.role,
    //   status: filter.status,
    // })
    // users.value = res.data.items
    // total.value = res.data.total

    // 模拟数据
    users.value = [
      {
        id: '1',
        username: 'user001',
        email: 'user001@example.com',
        phone: '13800138001',
        role: 'user',
        balance: 100.00,
        device_count: 3,
        status: 'active',
        created_at: new Date().toISOString(),
      },
      {
        id: '2',
        username: 'reseller001',
        email: 'reseller@example.com',
        role: 'reseller',
        balance: 1000.00,
        device_count: 20,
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
  userForm.phone = ''
  userForm.password = ''
  userForm.role = 'user'
  dialogVisible.value = true
}

// 编辑用户
function editUser(user: User) {
  editingUser.value = user
  userForm.username = user.username
  userForm.email = user.email
  userForm.phone = user.phone || ''
  userForm.role = user.role
  dialogVisible.value = true
}

// 保存用户
async function saveUser() {
  const valid = await formRef.value?.validate()
  if (!valid) return

  saving.value = true
  try {
    if (editingUser.value) {
      // await adminApi.updateUser(editingUser.value.id, userForm)
      ElMessage.success('更新成功')
    } else {
      // await adminApi.createUser(userForm)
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

// 切换用户状态
async function toggleUserStatus(user: User) {
  try {
    const action = user.status === 'active' ? '禁用' : '启用'
    await ElMessageBox.confirm(`确定要${action}用户 "${user.username}" 吗？`, '确认操作', { type: 'warning' })
    // await adminApi.toggleUserStatus(user.id)
    ElMessage.success('操作成功')
    loadUsers()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('操作失败')
    }
  }
}

// 显示配额对话框
function showQuotaDialog(user: User) {
  quotaForm.user_id = user.id
  quotaForm.max_devices = 5
  quotaForm.max_running_devices = 3
  quotaForm.max_storage_gb = 10
  quotaDialogVisible.value = true
}

// 保存配额
async function saveQuota() {
  savingQuota.value = true
  try {
    // await adminApi.setUserQuota(quotaForm.user_id, quotaForm)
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

// 获取角色类型
function getRoleType(role: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger' | 'primary'> = {
    user: '',
    reseller: 'warning',
    admin: 'danger',
    super_admin: 'danger',
  }
  return map[role] || ''
}

// 获取角色文本
function getRoleText(role: string) {
  const map: Record<string, string> = {
    user: '普通用户',
    reseller: '代理商',
    admin: '管理员',
    super_admin: '超级管理员',
  }
  return map[role] || role
}

onMounted(() => {
  loadUsers()
})
</script>

<style scoped>
.admin-users-page {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.filter-form {
  margin-bottom: 20px;
}
</style>
