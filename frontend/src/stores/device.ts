import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { deviceApi, deviceGroupApi, type Device, type DeviceGroup, type DeviceStatus, type DevicePlatform } from '@/api'

export const useDeviceStore = defineStore('device', () => {
  // 状态
  const devices = ref<Device[]>([])
  const groups = ref<DeviceGroup[]>([])
  const currentDevice = ref<Device | null>(null)
  const total = ref(0)
  const loading = ref(false)

  // 筛选条件
  const filters = ref({
    page: 1,
    page_size: 20,
    platform: '' as DevicePlatform | '',
    status: '' as DeviceStatus | '',
    group_id: '',
    search: '',
  })

  // 计算属性
  const runningDevices = computed(() =>
    devices.value.filter((d) => d.status === 'running')
  )

  const runningCount = computed(() => runningDevices.value.length)

  // 获取设备列表
  async function fetchDevices() {
    loading.value = true
    try {
      const res = await deviceApi.list({
        page: filters.value.page,
        page_size: filters.value.page_size,
        platform: filters.value.platform || undefined,
        status: filters.value.status || undefined,
        group_id: filters.value.group_id || undefined,
        search: filters.value.search || undefined,
      })
      // 兼容 items 和 list 两种格式
      devices.value = res.data.items || res.data.list || []
      total.value = res.data.total
    } finally {
      loading.value = false
    }
  }

  // 获取设备详情
  async function fetchDevice(deviceId: string) {
    const res = await deviceApi.get(deviceId)
    currentDevice.value = res.data
    return res.data
  }

  // 创建设备
  async function createDevice(data: any) {
    const res = await deviceApi.create(data)
    await fetchDevices()
    return res.data
  }

  // 更新设备
  async function updateDevice(deviceId: string, data: any) {
    await deviceApi.update(deviceId, data)
    await fetchDevices()
  }

  // 删除设备
  async function deleteDevice(deviceId: string) {
    await deviceApi.delete(deviceId)
    await fetchDevices()
  }

  // 启动设备
  async function startDevice(deviceId: string) {
    await deviceApi.start(deviceId)
    // 更新本地状态
    const device = devices.value.find((d) => d.device_id === deviceId)
    if (device) {
      device.status = 'starting'
    }
  }

  // 停止设备
  async function stopDevice(deviceId: string) {
    await deviceApi.stop(deviceId)
    const device = devices.value.find((d) => d.device_id === deviceId)
    if (device) {
      device.status = 'stopping'
    }
  }

  // 重启设备
  async function restartDevice(deviceId: string) {
    await deviceApi.restart(deviceId)
  }

  // 克隆设备
  async function cloneDevice(deviceId: string, name: string) {
    const res = await deviceApi.clone(deviceId, name)
    await fetchDevices()
    return res.data
  }

  // 批量操作
  async function batchStart(ids: string[]) {
    await deviceApi.batchStart(ids)
    await fetchDevices()
  }

  async function batchStop(ids: string[]) {
    await deviceApi.batchStop(ids)
    await fetchDevices()
  }

  async function batchDelete(ids: string[]) {
    await deviceApi.batchDelete(ids)
    await fetchDevices()
  }

  // 获取分组列表
  async function fetchGroups() {
    const res = await deviceGroupApi.list()
    groups.value = res.data
  }

  // 创建分组
  async function createGroup(name: string, parentId?: string) {
    const res = await deviceGroupApi.create(name, parentId)
    await fetchGroups()
    return res.data
  }

  // 更新分组
  async function updateGroup(groupId: string, name: string) {
    await deviceGroupApi.update(groupId, name)
    await fetchGroups()
  }

  // 删除分组
  async function deleteGroup(groupId: string) {
    await deviceGroupApi.delete(groupId)
    await fetchGroups()
  }

  // 更新筛选条件
  function setFilters(newFilters: Partial<typeof filters.value>) {
    filters.value = { ...filters.value, ...newFilters }
  }

  // 重置筛选条件
  function resetFilters() {
    filters.value = {
      page: 1,
      page_size: 20,
      platform: '',
      status: '',
      group_id: '',
      search: '',
    }
  }

  // 更新设备状态（用于 WebSocket 推送）
  function updateDeviceStatus(deviceId: string, status: DeviceStatus) {
    const device = devices.value.find((d) => d.device_id === deviceId)
    if (device) {
      device.status = status
    }
    if (currentDevice.value?.device_id === deviceId) {
      currentDevice.value.status = status
    }
  }

  return {
    // 状态
    devices,
    groups,
    currentDevice,
    total,
    loading,
    filters,
    // 计算属性
    runningDevices,
    runningCount,
    // 方法
    fetchDevices,
    fetchDevice,
    createDevice,
    updateDevice,
    deleteDevice,
    startDevice,
    stopDevice,
    restartDevice,
    cloneDevice,
    batchStart,
    batchStop,
    batchDelete,
    fetchGroups,
    createGroup,
    updateGroup,
    deleteGroup,
    setFilters,
    resetFilters,
    updateDeviceStatus,
  }
})

export default useDeviceStore
