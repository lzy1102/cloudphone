package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
)

// AgentClientInterface Agent 客户端接口
type AgentClientInterface interface {
	SendCommand(ctx context.Context, agentID, command string, payload interface{}, response interface{}) error
	PublishCommand(ctx context.Context, agentID, command string, payload interface{}) error
	CreateDevice(ctx context.Context, agentID string, req *DeviceRequest) (*DeviceResponse, error)
	StartDevice(ctx context.Context, agentID, deviceID string) (*DeviceResponse, error)
	StopDevice(ctx context.Context, agentID, deviceID string) (*DeviceResponse, error)
	RestartDevice(ctx context.Context, agentID, deviceID string) (*DeviceResponse, error)
	DeleteDevice(ctx context.Context, agentID, deviceID string) error
	Tap(ctx context.Context, agentID, deviceID string, x, y int) error
	Swipe(ctx context.Context, agentID, deviceID string, x1, y1, x2, y2, duration int) error
	InputText(ctx context.Context, agentID, deviceID, text string) error
	KeyEvent(ctx context.Context, agentID, deviceID string, keyCode int) error
	GetScreenshot(ctx context.Context, agentID, deviceID string) (*ScreenshotResponse, error)
	PickColor(ctx context.Context, agentID, deviceID string, x, y int) (*PickColorResponse, error)
	PickColors(ctx context.Context, agentID, deviceID string, points []map[string]int) (*PickColorsResponse, error)
	FindMultiColor(ctx context.Context, agentID, deviceID, firstColor, offsetColors string, region []int, threshold float64, colorTolerance int) (*FindMultiColorResponse, error)
	CmpColorEx(ctx context.Context, agentID, deviceID, colorStr string, region []int, sim float64, colorTolerance int) (*FindMultiColorResponse, error)
	GetMetrics(ctx context.Context, agentID, deviceID string) (*MetricsResponse, error)
	ConnectStream(ctx context.Context, agentID string, req *StreamConnectRequest) error
	DisconnectStream(ctx context.Context, agentID, deviceID string) error
	PushFile(ctx context.Context, agentID string, req *FilePushRequest) (map[string]interface{}, error)
	ListFiles(ctx context.Context, agentID string, req *FileListRequest) (map[string]interface{}, error)
	DeleteFile(ctx context.Context, agentID string, req *FileDeleteRequest) (map[string]interface{}, error)
	SetClipboard(ctx context.Context, agentID, deviceID, text string, paste bool) error
	GetClipboard(ctx context.Context, agentID, deviceID string) error
	RotateDevice(ctx context.Context, agentID, deviceID string) error
	MockLocation(ctx context.Context, agentID, deviceID string, latitude, longitude float64) error
	InstallApp(ctx context.Context, agentID string, req *AppInstallRequest) (*AppInstallResponse, error)
	UninstallApp(ctx context.Context, agentID, deviceID, packageName string) error
	ListApps(ctx context.Context, agentID, deviceID string) (map[string]interface{}, error)
}

// Client Agent 客户端
type Client struct {
	nc     *nats.Conn
	js     nats.JetStreamContext
	config Config
}

// Config 配置
type Config struct {
	NATSURL    string
	ClusterID  string
	Timeout    time.Duration
}

// DefaultConfig 默认配置
var DefaultConfig = Config{
	NATSURL:    "nats://localhost:4222",
	ClusterID:  "cloudphone",
	Timeout:    30 * time.Second,
}

// NewClient 创建 Agent 客户端
func NewClient(config Config) (*Client, error) {
	nc, err := nats.Connect(config.NATSURL,
		nats.ReconnectWait(2*time.Second),
		nats.MaxReconnects(-1),
		nats.Timeout(5*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to NATS: %w", err)
	}

	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("failed to get JetStream: %w", err)
	}

	return &Client{
		nc:     nc,
		js:     js,
		config: config,
	}, nil
}

func NewClientWithConn(nc *nats.Conn) (*Client, error) {
	js, err := nc.JetStream()
	if err != nil {
		return nil, fmt.Errorf("failed to get JetStream: %w", err)
	}

	return &Client{
		nc:     nc,
		js:     js,
	}, nil
}

// Close 关闭连接
func (c *Client) Close() {
	if c.nc != nil {
		c.nc.Close()
	}
}

// AgentInfo Agent 信息
type AgentInfo struct {
	AgentID      string    `json:"agent_id"`
	AgentName    string    `json:"agent_name"`
	Status       string    `json:"status"`
	Host         string    `json:"host"`
	IPAddress    string    `json:"ip_address"`
	DeviceCount  int       `json:"device_count"`
	RunningCount int       `json:"running_count"`
	LastSeen     time.Time `json:"last_seen"`
	Version      string    `json:"version"`
}

// DeviceRequest 设备请求
type DeviceRequest struct {
	DeviceID  string                 `json:"device_id"`
	UserID    string                 `json:"user_id"`
	Name      string                 `json:"name"`
	Platform  string                 `json:"platform,omitempty"`
	AutoStart bool                   `json:"auto_start"`
	Config    map[string]interface{} `json:"config"`
}

// DeviceResponse 设备响应
type DeviceResponse struct {
	Success     bool   `json:"success"`
	DeviceID    string `json:"device_id"`
	ContainerID string `json:"container_id"`
	Status      string `json:"status"`
	ADBPort     int    `json:"adb_port"`
	StreamPort  int    `json:"stream_port"`
	Error       string `json:"error,omitempty"`
}

// InputRequest 输入请求
type InputRequest struct {
	DeviceID    string `json:"device_id"`
	InputType   string `json:"input_type"` // tap, swipe, input, key
	X          int    `json:"x,omitempty"`
	Y          int    `json:"y,omitempty"`
	X2         int    `json:"x2,omitempty"`
	Y2         int    `json:"y2,omitempty"`
	Text       string `json:"text,omitempty"`
	KeyCode    int    `json:"key_code,omitempty"`
	Duration   int    `json:"duration,omitempty"`
}

// InputResponse 输入响应
type InputResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// ScreenshotResponse 截图响应
type ScreenshotResponse struct {
	Success bool   `json:"success"`
	Data    []byte `json:"data,omitempty"`
	Error   string `json:"error,omitempty"`
}

// PickColorResponse 取色响应
type PickColorResponse struct {
	Success bool           `json:"success"`
	Color   *ColorInfo     `json:"color,omitempty"`
	Error   string         `json:"error,omitempty"`
}

// ColorInfo 颜色信息
type ColorInfo struct {
	Hex string `json:"hex"`
	RGB []int  `json:"rgb"`
	X   int    `json:"x"`
	Y   int    `json:"y"`
}

// PickColorsResponse 多点取色响应
type PickColorsResponse struct {
	Success bool              `json:"success"`
	Data    *PickColorsData   `json:"data,omitempty"`
	Error   string            `json:"error,omitempty"`
}

// PickColorsData 多点取色数据
type PickColorsData struct {
	FirstColor   string           `json:"first_color"`
	OffsetColors string           `json:"offset_colors"`
	Points       []PickColorPoint `json:"points"`
}

// PickColorPoint 取色点信息
type PickColorPoint struct {
	X   int    `json:"x"`
	Y   int    `json:"y"`
	Hex string `json:"hex"`
	RGB []int  `json:"rgb"`
	DX  int    `json:"dx"`
	DY  int    `json:"dy"`
}

// FindMultiColorResponse 多点找色响应
type FindMultiColorResponse struct {
	Success   bool     `json:"success"`
	Found     bool     `json:"found"`
	X         int      `json:"x,omitempty"`
	Y         int      `json:"y,omitempty"`
	Positions [][2]int `json:"positions,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// MetricsResponse 指标响应
type MetricsResponse struct {
	DeviceID     string  `json:"device_id"`
	CPUPercent   float64 `json:"cpu_percent"`
	MemoryUsage  int64   `json:"memory_usage"`
	MemoryLimit  int64   `json:"memory_limit"`
	NetworkRx    int64   `json:"network_rx"`
	NetworkTx    int64   `json:"network_tx"`
	Uptime       int64   `json:"uptime"`
}

// SendCommand 发送命令到 Agent
func (c *Client) SendCommand(ctx context.Context, agentID, command string, payload interface{}, response interface{}) error {
	// 主题格式: command.{agentID}.{command}
	// 例如: command.agent-001.device.create
	subject := fmt.Sprintf("command.%s.%s", agentID, command)

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	msg, err := c.nc.RequestWithContext(ctx, subject, data)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}

	if response != nil {
		if err := json.Unmarshal(msg.Data, response); err != nil {
			return fmt.Errorf("failed to unmarshal response: %w", err)
		}
	}

	return nil
}

// PublishCommand 发送命令到指定 Agent（即发即忘，不等待响应）
func (c *Client) PublishCommand(ctx context.Context, agentID, command string, payload interface{}) error {
	subject := fmt.Sprintf("command.%s.%s", agentID, command)
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}
	return c.nc.Publish(subject, data)
}

// BroadcastCommand 广播命令到所有 Agent
func (c *Client) BroadcastCommand(ctx context.Context, command string, payload interface{}) error {
	subject := fmt.Sprintf("agent.broadcast.%s", command)

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	return c.nc.Publish(subject, data)
}

// CreateDevice 创建设备
func (c *Client) CreateDevice(ctx context.Context, agentID string, req *DeviceRequest) (*DeviceResponse, error) {
	var resp DeviceResponse
	err := c.SendCommand(ctx, agentID, "device.create", req, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// StartDevice 启动设备
func (c *Client) StartDevice(ctx context.Context, agentID, deviceID string) (*DeviceResponse, error) {
	var resp DeviceResponse
	err := c.SendCommand(ctx, agentID, "device.start", map[string]string{"device_id": deviceID}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// StopDevice 停止设备
func (c *Client) StopDevice(ctx context.Context, agentID, deviceID string) (*DeviceResponse, error) {
	var resp DeviceResponse
	err := c.SendCommand(ctx, agentID, "device.stop", map[string]string{"device_id": deviceID}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// RestartDevice 重启设备
func (c *Client) RestartDevice(ctx context.Context, agentID, deviceID string) (*DeviceResponse, error) {
	var resp DeviceResponse
	err := c.SendCommand(ctx, agentID, "device.restart", map[string]string{"device_id": deviceID}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// DeleteDevice 删除设备
func (c *Client) DeleteDevice(ctx context.Context, agentID, deviceID string) error {
	return c.SendCommand(ctx, agentID, "device.delete", map[string]string{"device_id": deviceID}, nil)
}

// SendInput 发送输入
func (c *Client) SendInput(ctx context.Context, agentID string, req *InputRequest) (*InputResponse, error) {
	var resp InputResponse
	err := c.SendCommand(ctx, agentID, "input.execute", req, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// Tap 点击
func (c *Client) Tap(ctx context.Context, agentID, deviceID string, x, y int) error {
	_, err := c.SendInput(ctx, agentID, &InputRequest{
		DeviceID:  deviceID,
		InputType: "tap",
		X:        x,
		Y:        y,
	})
	return err
}

// Swipe 滑动
func (c *Client) Swipe(ctx context.Context, agentID, deviceID string, x1, y1, x2, y2, duration int) error {
	_, err := c.SendInput(ctx, agentID, &InputRequest{
		DeviceID:  deviceID,
		InputType: "swipe",
		X:        x1,
		Y:        y1,
		X2:       x2,
		Y2:       y2,
		Duration:  duration,
	})
	return err
}

// InputText 输入文本
func (c *Client) InputText(ctx context.Context, agentID, deviceID, text string) error {
	_, err := c.SendInput(ctx, agentID, &InputRequest{
		DeviceID:  deviceID,
		InputType: "input",
		Text:      text,
	})
	return err
}

// KeyEvent 按键事件
func (c *Client) KeyEvent(ctx context.Context, agentID, deviceID string, keyCode int) error {
	_, err := c.SendInput(ctx, agentID, &InputRequest{
		DeviceID:  deviceID,
		InputType: "key",
		KeyCode:   keyCode,
	})
	return err
}

// GetScreenshot 获取截图
func (c *Client) GetScreenshot(ctx context.Context, agentID, deviceID string) (*ScreenshotResponse, error) {
	var resp ScreenshotResponse
	err := c.SendCommand(ctx, agentID, "device.screenshot", map[string]string{"device_id": deviceID}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// PickColor 取色
func (c *Client) PickColor(ctx context.Context, agentID, deviceID string, x, y int) (*PickColorResponse, error) {
	var resp PickColorResponse
	err := c.SendCommand(ctx, agentID, "device.pick_color", map[string]interface{}{
		"device_id": deviceID,
		"x":         x,
		"y":         y,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// PickColors 多点取色
func (c *Client) PickColors(ctx context.Context, agentID, deviceID string, points []map[string]int) (*PickColorsResponse, error) {
	var resp PickColorsResponse
	err := c.SendCommand(ctx, agentID, "device.pick_colors", map[string]interface{}{
		"device_id": deviceID,
		"points":    points,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// FindMultiColor 多点找色
func (c *Client) FindMultiColor(ctx context.Context, agentID, deviceID, firstColor, offsetColors string, region []int, threshold float64, colorTolerance int) (*FindMultiColorResponse, error) {
	payload := map[string]interface{}{
		"device_id":        deviceID,
		"first_color":      firstColor,
		"offset_colors":    offsetColors,
		"threshold":        threshold,
		"color_tolerance":  colorTolerance,
	}
	if len(region) == 4 {
		payload["region"] = region
	}
	var resp FindMultiColorResponse
	err := c.SendCommand(ctx, agentID, "device.find_multi_color", payload, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// CmpColorEx 多点比色 - 懒人精灵 cmpColorEx 兼容接口
func (c *Client) CmpColorEx(ctx context.Context, agentID, deviceID, colorStr string, region []int, sim float64, colorTolerance int) (*FindMultiColorResponse, error) {
	payload := map[string]interface{}{
		"device_id":       deviceID,
		"color_str":       colorStr,
		"sim":             sim,
		"color_tolerance": colorTolerance,
	}
	if len(region) == 4 {
		payload["region"] = region
	}
	var resp FindMultiColorResponse
	err := c.SendCommand(ctx, agentID, "device.cmp_color_ex", payload, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetMetrics 获取指标
func (c *Client) GetMetrics(ctx context.Context, agentID, deviceID string) (*MetricsResponse, error) {
	var resp MetricsResponse
	err := c.SendCommand(ctx, agentID, "device.metrics", map[string]string{"device_id": deviceID}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// StreamConnectRequest Stream 连接请求
type StreamConnectRequest struct {
	DeviceID   string `json:"device_id"`
	StreamURL  string `json:"stream_url"`
	SessionKey string `json:"session_key"`
}

// StreamConnectResponse Stream 连接响应
type StreamConnectResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// ConnectStream 通知 Agent 连接到 Stream Server
func (c *Client) ConnectStream(ctx context.Context, agentID string, req *StreamConnectRequest) error {
	var resp StreamConnectResponse
	err := c.SendCommand(ctx, agentID, "stream.connect", req, &resp)
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("stream connect failed: %s", resp.Error)
	}
	return nil
}

// DisconnectStream 通知 Agent 断开 Stream 连接
func (c *Client) DisconnectStream(ctx context.Context, agentID, deviceID string) error {
	return c.SendCommand(ctx, agentID, "stream.disconnect", map[string]string{"device_id": deviceID}, nil)
}

// BackupCreateRequest 备份创建请求
type BackupCreateRequest struct {
	DeviceID      string            `json:"device_id"`
	BackupID      string            `json:"backup_id"`
	UploadURL     string            `json:"upload_url"`
	UploadHeaders map[string]string `json:"upload_headers,omitempty"`
	Timeout       int               `json:"timeout,omitempty"`
}

// BackupCreateResponse 备份创建响应
type BackupCreateResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
	Size    int    `json:"size,omitempty"`
}

// CreateBackup 创建备份
func (c *Client) CreateBackup(ctx context.Context, agentID string, req *BackupCreateRequest) (*BackupCreateResponse, error) {
	var resp BackupCreateResponse
	err := c.SendCommand(ctx, agentID, "backup.create", req, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// BackupRestoreRequest 备份恢复请求
type BackupRestoreRequest struct {
	DeviceID      string            `json:"device_id"`
	BackupID      string            `json:"backup_id"`
	DownloadURL   string            `json:"download_url"`
	DownloadHeaders map[string]string `json:"download_headers,omitempty"`
	Timeout       int               `json:"timeout,omitempty"`
}

// BackupRestoreResponse 备份恢复响应
type BackupRestoreResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// RestoreBackup 恢复备份
func (c *Client) RestoreBackup(ctx context.Context, agentID string, req *BackupRestoreRequest) (*BackupRestoreResponse, error) {
	var resp BackupRestoreResponse
	err := c.SendCommand(ctx, agentID, "backup.restore", req, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// FilePushRequest 文件推送请求
type FilePushRequest struct {
	DeviceID        string            `json:"device_id"`
	DownloadURL     string            `json:"download_url"`
	DownloadHeaders map[string]string `json:"download_headers,omitempty"`
	RemotePath      string            `json:"remote_path"`
	FileName        string            `json:"file_name"`
	Timeout         int               `json:"timeout,omitempty"`
}

// PushFile 推送文件到设备
func (c *Client) PushFile(ctx context.Context, agentID string, req *FilePushRequest) (map[string]interface{}, error) {
	var resp map[string]interface{}
	err := c.SendCommand(ctx, agentID, "file.push", req, &resp)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

type FileListRequest struct {
	DeviceID   string `json:"device_id"`
	RemotePath string `json:"path"`
}

func (c *Client) ListFiles(ctx context.Context, agentID string, req *FileListRequest) (map[string]interface{}, error) {
	var resp map[string]interface{}
	err := c.SendCommand(ctx, agentID, "file.list", req, &resp)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

type FileDeleteRequest struct {
	DeviceID string `json:"device_id"`
	Path     string `json:"path"`
}

func (c *Client) DeleteFile(ctx context.Context, agentID string, req *FileDeleteRequest) (map[string]interface{}, error) {
	var resp map[string]interface{}
	err := c.SendCommand(ctx, agentID, "file.delete", req, &resp)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// AppInstallRequest 应用安装请求
type AppInstallRequest struct {
	DeviceID    string   `json:"device_id"`
	APKPaths    []string `json:"apk_paths,omitempty"`
	DownloadURL string   `json:"download_url,omitempty"`
	FileName    string   `json:"file_name,omitempty"`
	Reinstall   bool     `json:"reinstall,omitempty"`
}

// AppInstallResponse 应用安装响应
type AppInstallResponse struct {
	Success   bool     `json:"success"`
	Installed []string `json:"installed,omitempty"`
	Failed    []string `json:"failed,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// InstallApp 安装应用到设备（超时 5 分钟，大 APK 安装需要较长时间）
func (c *Client) InstallApp(ctx context.Context, agentID string, req *AppInstallRequest) (*AppInstallResponse, error) {
	var resp AppInstallResponse
	// 使用 5 分钟超时，避免大 APK 安装超时
	installCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	err := c.SendCommand(installCtx, agentID, "app.install", req, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// UninstallApp 卸载应用
func (c *Client) UninstallApp(ctx context.Context, agentID, deviceID, packageName string) error {
	return c.SendCommand(ctx, agentID, "app.uninstall", map[string]string{
		"device_id":     deviceID,
		"package_name":  packageName,
	}, nil)
}

// ListApps 列出已安装应用
func (c *Client) ListApps(ctx context.Context, agentID, deviceID string) (map[string]interface{}, error) {
	var resp map[string]interface{}
	err := c.SendCommand(ctx, agentID, "app.list", map[string]string{"device_id": deviceID}, &resp)
	return resp, err
}

func (c *Client) SetClipboard(ctx context.Context, agentID, deviceID, text string, paste bool) error {
	return c.SendCommand(ctx, agentID, "clipboard.set", map[string]interface{}{
		"device_id": deviceID,
		"text":      text,
		"paste":     paste,
	}, nil)
}

func (c *Client) GetClipboard(ctx context.Context, agentID, deviceID string) error {
	return c.SendCommand(ctx, agentID, "clipboard.get", map[string]string{
		"device_id": deviceID,
	}, nil)
}

func (c *Client) RotateDevice(ctx context.Context, agentID, deviceID string) error {
	return c.SendCommand(ctx, agentID, "device.rotate", map[string]string{
		"device_id": deviceID,
	}, nil)
}

func (c *Client) MockLocation(ctx context.Context, agentID, deviceID string, latitude, longitude float64) error {
	return c.SendCommand(ctx, agentID, "location.mock", map[string]interface{}{
		"device_id": deviceID,
		"latitude":  latitude,
		"longitude": longitude,
	}, nil)
}

// Manager Agent 管理器
type Manager struct {
	client *Client
	agents sync.Map // agentID -> *AgentInfo
}

// NewManager 创建管理器
func NewManager(client *Client) *Manager {
	return &Manager{
		client: client,
	}
}

// RegisterAgent 注册 Agent
func (m *Manager) RegisterAgent(info *AgentInfo) {
	m.agents.Store(info.AgentID, info)
}

// UnregisterAgent 注销 Agent
func (m *Manager) UnregisterAgent(agentID string) {
	m.agents.Delete(agentID)
}

// GetAgent 获取 Agent 信息
func (m *Manager) GetAgent(agentID string) (*AgentInfo, bool) {
	value, ok := m.agents.Load(agentID)
	if !ok {
		return nil, false
	}
	return value.(*AgentInfo), true
}

// GetAllAgents 获取所有 Agent
func (m *Manager) GetAllAgents() []*AgentInfo {
	var agents []*AgentInfo
	m.agents.Range(func(key, value interface{}) bool {
		agents = append(agents, value.(*AgentInfo))
		return true
	})
	return agents
}

// SelectAgent 选择一个可用的 Agent
func (m *Manager) SelectAgent() (*AgentInfo, error) {
	var selected *AgentInfo
	minDevices := int(^uint(0) >> 1) // Max int

	m.agents.Range(func(key, value interface{}) bool {
		agent := value.(*AgentInfo)
		if agent.Status == "online" && agent.DeviceCount < minDevices {
			selected = agent
			minDevices = agent.DeviceCount
		}
		return true
	})

	if selected == nil {
		return nil, fmt.Errorf("no available agent")
	}

	return selected, nil
}

// UpdateAgentHeartbeat 更新 Agent 心跳
func (m *Manager) UpdateAgentHeartbeat(agentID string, deviceCount, runningCount int) {
	if info, ok := m.GetAgent(agentID); ok {
		info.DeviceCount = deviceCount
		info.RunningCount = runningCount
		info.LastSeen = time.Now()
		info.Status = "online"
		m.agents.Store(agentID, info)
	}
}

// Client returns the underlying client
func (m *Manager) Client() AgentClientInterface {
	return m.client
}
