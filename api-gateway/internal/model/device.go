package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Device 设备模型
type Device struct {
	ID             primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	DeviceID       string             `bson:"device_id" json:"device_id"`
	UserID         primitive.ObjectID `bson:"user_id" json:"user_id"`
	Name           string             `bson:"name" json:"name"`
	GroupID        primitive.ObjectID `bson:"group_id,omitempty" json:"group_id,omitempty"`
	TemplateID     string             `bson:"template_id,omitempty" json:"template_id,omitempty"`
	Tags           []string           `bson:"tags,omitempty" json:"tags,omitempty"`
	Status         string             `bson:"status" json:"status"`
	Platform       string             `bson:"platform" json:"platform"` // android, ios
	Config         *DeviceConfig      `bson:"config" json:"config"`
	Proxy          *DeviceProxy       `bson:"proxy,omitempty" json:"proxy,omitempty"`
	Automation     *DeviceAutomation  `bson:"automation,omitempty" json:"automation,omitempty"`
	AgentID        string             `bson:"agent_id" json:"agent_id"`
	AgentURL       string             `bson:"agent_url,omitempty" json:"agent_url,omitempty"`
	ContainerID    string             `bson:"container_id,omitempty" json:"container_id,omitempty"`
	ADBPort        int                `bson:"adb_port,omitempty" json:"adb_port,omitempty"`
	StreamPort     int                `bson:"stream_port,omitempty" json:"stream_port,omitempty"`
	Notes          string             `bson:"notes,omitempty" json:"notes,omitempty"`
	StartedAt      *time.Time         `bson:"started_at,omitempty" json:"started_at,omitempty"`
	StoppedAt      *time.Time         `bson:"stopped_at,omitempty" json:"stopped_at,omitempty"`
	Metrics        *DeviceMetrics     `bson:"metrics,omitempty" json:"metrics,omitempty"`
	LastActive     time.Time          `bson:"last_active_at" json:"last_active_at"`
	CreatedAt      time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt      time.Time          `bson:"updated_at" json:"updated_at"`
	AutoStartError string             `bson:"-" json:"auto_start_error,omitempty"`
}

// DeviceMetrics 设备指标
type DeviceMetrics struct {
	CPUPercent  float64   `bson:"cpu_percent" json:"cpu_percent"`
	MemoryUsage int64     `bson:"memory_usage" json:"memory_usage"`
	MemoryLimit int64     `bson:"memory_limit" json:"memory_limit"`
	NetworkRx   int64     `bson:"network_rx" json:"network_rx"`
	NetworkTx   int64     `bson:"network_tx" json:"network_tx"`
	UpdatedAt   time.Time `bson:"updated_at" json:"updated_at"`
}

// DeviceConfig 设备配置
type DeviceConfig struct {
	CPU            int     `bson:"cpu" json:"cpu"`
	Memory         int     `bson:"memory" json:"memory"`
	Storage        int     `bson:"storage" json:"storage"`
	Width          int     `bson:"width" json:"width"`
	Height         int     `bson:"height" json:"height"`
	DPI            int     `bson:"dpi" json:"dpi"`
	FPS            int     `bson:"fps" json:"fps"`
	AndroidVersion string  `bson:"android_version,omitempty" json:"android_version,omitempty"` // Android 版本 (Android 设备)
	OSVersion      string  `bson:"os_version,omitempty" json:"os_version,omitempty"`           // 通用 OS 版本 (iOS/Android)
	Locale         string  `bson:"locale,omitempty" json:"locale,omitempty"`
	Timezone       string  `bson:"timezone,omitempty" json:"timezone,omitempty"`
	DeviceProfile  string  `bson:"device_profile,omitempty" json:"device_profile,omitempty"` // 设备伪装档案: xiaomi_10/samsungs21/pixel_6/huawei_p40/oppo_find_x3，空=自动分配
	Latitude       float64 `bson:"latitude,omitempty" json:"latitude,omitempty"`             // 初始GPS纬度（出口地区绑定）
	Longitude      float64 `bson:"longitude,omitempty" json:"longitude,omitempty"`           // 初始GPS经度
}

// DeviceProxy 设备代理
type DeviceProxy struct {
	Enabled bool   `bson:"enabled" json:"enabled"`
	ProxyID string `bson:"proxy_id,omitempty" json:"proxy_id,omitempty"`
	Name    string `bson:"name,omitempty" json:"name,omitempty"`
	Type    string `bson:"type,omitempty" json:"type,omitempty"` // http, https, socks5, socks5h
	Host    string `bson:"host,omitempty" json:"host,omitempty"`
	Port    int    `bson:"port,omitempty" json:"port,omitempty"`
	URL     string `bson:"url,omitempty" json:"url,omitempty"` // 完整代理URL: socks5://user:pass@host:port
	DNS     string `bson:"dns,omitempty" json:"dns,omitempty"` // DNS 服务器
	Region  string `bson:"region,omitempty" json:"region,omitempty"`
}

// DeviceAutomation 自动化状态
type DeviceAutomation struct {
	Running    bool      `bson:"running" json:"running"`
	ScriptID   string    `bson:"script_id,omitempty" json:"script_id,omitempty"`
	ScriptName string    `bson:"script_name,omitempty" json:"script_name,omitempty"`
	TaskID     string    `bson:"task_id,omitempty" json:"task_id,omitempty"`
	StartedAt  time.Time `bson:"started_at,omitempty" json:"started_at,omitempty"`
}

// DeviceGroup 设备分组
type DeviceGroup struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID    primitive.ObjectID `bson:"user_id" json:"user_id"`
	Name      string             `bson:"name" json:"name"`
	ParentID  primitive.ObjectID `bson:"parent_id,omitempty" json:"parent_id,omitempty"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time          `bson:"updated_at" json:"updated_at"`
}

// FileInfo 文件信息
type FileInfo struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
}

// Script 脚本
type Script struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID      primitive.ObjectID `bson:"user_id" json:"user_id"`
	Name        string             `bson:"name" json:"name"`
	Description string             `bson:"description" json:"description"`
	Language    string             `bson:"language" json:"language"`
	Content     string             `bson:"content" json:"content"`
	IsSystem    bool               `bson:"is_system" json:"is_system"`   // 是否是系统脚本（管理员创建）
	CreatedBy   primitive.ObjectID `bson:"created_by" json:"created_by"` // 创建者
	CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt   time.Time          `bson:"updated_at" json:"updated_at"`
}

// AutomationTask 自动化任务
type AutomationTask struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID      primitive.ObjectID `bson:"user_id" json:"user_id"`
	DeviceID    primitive.ObjectID `bson:"device_id" json:"device_id"`
	ScriptID    primitive.ObjectID `bson:"script_id" json:"script_id"`
	Status      string             `bson:"status" json:"status"`
	Result      string             `bson:"result,omitempty" json:"result,omitempty"`
	Error       string             `bson:"error,omitempty" json:"error,omitempty"`
	StartedAt   time.Time          `bson:"started_at,omitempty" json:"started_at,omitempty"`
	CompletedAt time.Time          `bson:"completed_at,omitempty" json:"completed_at,omitempty"`
	CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
}

// Schedule 定时任务
type Schedule struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID    primitive.ObjectID `bson:"user_id" json:"user_id"`
	DeviceID  primitive.ObjectID `bson:"device_id,omitempty" json:"device_id,omitempty"`
	Name      string             `bson:"name" json:"name"`
	Type      string             `bson:"type" json:"type"` // start, stop, script, backup
	Cron      string             `bson:"cron" json:"cron"`
	ScriptID  primitive.ObjectID `bson:"script_id,omitempty" json:"script_id,omitempty"`
	Enabled   bool               `bson:"enabled" json:"enabled"`
	LastRunAt time.Time          `bson:"last_run_at,omitempty" json:"last_run_at,omitempty"`
	NextRunAt time.Time          `bson:"next_run_at,omitempty" json:"next_run_at,omitempty"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time          `bson:"updated_at" json:"updated_at"`
}

// Proxy 代理
type Proxy struct {
	ID         primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	UserID     primitive.ObjectID  `bson:"user_id" json:"user_id"`
	Name       string              `bson:"name" json:"name"`
	Type       string              `bson:"type" json:"type"` // http, https, socks5, socks5h
	Host       string              `bson:"host" json:"host"`
	Port       int                 `bson:"port" json:"port"`
	Username   string              `bson:"username,omitempty" json:"username,omitempty"`
	Password   string              `bson:"password,omitempty" json:"password,omitempty"`
	URL        string              `bson:"url,omitempty" json:"url,omitempty"`       // 完整代理URL
	DNS        string              `bson:"dns,omitempty" json:"dns,omitempty"`       // DNS 服务器
	Region     string              `bson:"region,omitempty" json:"region,omitempty"` // 地区标签
	Status     string              `bson:"status" json:"status"`                     // active, inactive, testing
	Latency    int                 `bson:"latency" json:"latency"`                   // 延迟 ms
	IsUsed     bool                `bson:"is_used" json:"is_used"`                   // 是否被使用
	DeviceID   *primitive.ObjectID `bson:"device_id,omitempty" json:"device_id,omitempty"`
	DeviceName string              `bson:"device_name,omitempty" json:"device_name,omitempty"`
	CreatedAt  time.Time           `bson:"created_at" json:"created_at"`
	UpdatedAt  time.Time           `bson:"updated_at" json:"updated_at"`
}

// ProxyTestResult 代理测试结果
type ProxyTestResult struct {
	ProxyID primitive.ObjectID `json:"proxy_id"`
	Success bool               `json:"success"`
	Latency int                `json:"latency"`
	Error   string             `json:"error,omitempty"`
}

// AppCategory 应用分类
type AppCategory struct {
	ID   string `bson:"_id" json:"id"`
	Name string `bson:"name" json:"name"`
	Icon string `bson:"icon" json:"icon"`
	Sort int    `bson:"sort" json:"sort"`
}

// App 应用
type App struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Name        string             `bson:"name" json:"name"`
	PackageName string             `bson:"package_name" json:"package_name"`
	CategoryID  primitive.ObjectID `bson:"category_id" json:"category_id"`
	Icon        string             `bson:"icon" json:"icon"`
	Version     string             `bson:"version" json:"version"`
	Size        int64              `bson:"size" json:"size"`
	Description string             `bson:"description" json:"description"`
	DownloadURL string             `bson:"download_url" json:"download_url"`
	CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
}

// InstalledApp 已安装应用
type InstalledApp struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	DeviceID    primitive.ObjectID `bson:"device_id" json:"device_id"`
	AppID       primitive.ObjectID `bson:"app_id" json:"app_id"`
	Name        string             `bson:"name" json:"name"`
	PackageName string             `bson:"package_name" json:"package_name"`
	Version     string             `bson:"version" json:"version"`
	InstalledAt time.Time          `bson:"installed_at" json:"installed_at"`
}

// LoginHistory 登录历史
type LoginHistory struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID    primitive.ObjectID `bson:"user_id" json:"user_id"`
	IPAddress string             `bson:"ip_address" json:"ip_address"`
	UserAgent string             `bson:"user_agent" json:"user_agent"`
	Success   bool               `bson:"success" json:"success"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
}

// IPWhitelist IP 白名单
type IPWhitelist struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID    primitive.ObjectID `bson:"user_id" json:"user_id"`
	IP        string             `bson:"ip" json:"ip"`
	Note      string             `bson:"note,omitempty" json:"note,omitempty"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
}

// Agent Agent 节点
type Agent struct {
	ID            primitive.ObjectID     `bson:"_id,omitempty" json:"id"`
	AgentID       string                 `bson:"agent_id" json:"agent_id"`
	Name          string                 `bson:"name" json:"name"`
	Host          string                 `bson:"host" json:"host"`
	Port          int                    `bson:"port" json:"port"`
	IPAddress     string                 `bson:"ip_address,omitempty" json:"ip_address,omitempty"`
	Status        string                 `bson:"status" json:"status"`
	MaxDevices    int                    `bson:"max_devices" json:"max_devices"`
	DeviceCount   int                    `bson:"device_count" json:"device_count"`
	RunningCount  int                    `bson:"running_count" json:"running_count"`
	Version       string                 `bson:"version" json:"version"`
	LastHeartbeat time.Time              `bson:"last_heartbeat" json:"last_heartbeat"`
	Labels        map[string]interface{} `bson:"labels,omitempty" json:"labels,omitempty"`
	Resources     *AgentResources        `bson:"resources,omitempty" json:"resources,omitempty"`
	CreatedAt     time.Time              `bson:"created_at" json:"created_at"`
	UpdatedAt     time.Time              `bson:"updated_at" json:"updated_at"`
}

// AgentResources Agent 资源信息
type AgentResources struct {
	CPUCores      int     `bson:"cpu_cores" json:"cpu_cores"`
	MemoryMB      int     `bson:"memory_mb" json:"memory_mb"`
	UsedCPU       int     `bson:"used_cpu" json:"used_cpu"`
	UsedMemory    int     `bson:"used_memory" json:"used_memory"`
	CPUPercent    float64 `bson:"cpu_percent,omitempty" json:"cpu_percent,omitempty"`
	MemoryPercent float64 `bson:"memory_percent,omitempty" json:"memory_percent,omitempty"`
	DiskPercent   float64 `bson:"disk_percent,omitempty" json:"disk_percent,omitempty"`
}

// 设备平台常量
const (
	PlatformAndroid = "android"
	PlatformIOS     = "ios"
)

// 设备状态常量
const (
	DeviceStatusCreating = "creating"
	DeviceStatusPending  = "pending"
	DeviceStatusStarting = "starting"
	DeviceStatusRunning  = "running"
	DeviceStatusStopping = "stopping"
	DeviceStatusStopped  = "stopped"
	DeviceStatusError    = "error"
	DeviceStatusDeleted  = "deleted"
)

// ToBSON 转换为 BSON 格式
func (d *Device) ToBSON() bson.M {
	return bson.M{
		"device_id":      d.DeviceID,
		"user_id":        d.UserID,
		"name":           d.Name,
		"group_id":       d.GroupID,
		"template_id":    d.TemplateID,
		"tags":           d.Tags,
		"status":         d.Status,
		"platform":       d.Platform,
		"config":         d.Config,
		"proxy":          d.Proxy,
		"automation":     d.Automation,
		"agent_id":       d.AgentID,
		"agent_url":      d.AgentURL,
		"container_id":   d.ContainerID,
		"adb_port":       d.ADBPort,
		"stream_port":    d.StreamPort,
		"notes":          d.Notes,
		"last_active_at": d.LastActive,
		"created_at":     d.CreatedAt,
		"updated_at":     d.UpdatedAt,
	}
}

// 默认设备配置
func DefaultDeviceConfig() *DeviceConfig {
	return &DeviceConfig{
		CPU:            2,
		Memory:         2048,
		Storage:        8192,
		Width:          1080,
		Height:         2340,
		DPI:            443,
		FPS:            60,
		AndroidVersion: "12",
		OSVersion:      "12",
		Locale:         "zh_CN",
		Timezone:       "Asia/Shanghai",
	}
}

// DefaultIOSDeviceConfig 默认 iOS 设备配置
func DefaultIOSDeviceConfig() *DeviceConfig {
	return &DeviceConfig{
		CPU:       4,
		Memory:    4096,
		Storage:   16384,
		Width:     390,
		Height:    844,
		DPI:       460,
		FPS:       60,
		OSVersion: "17.0",
		Locale:    "zh_CN",
		Timezone:  "Asia/Shanghai",
	}
}
