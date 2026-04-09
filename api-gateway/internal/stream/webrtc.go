// Package stream WebRTC 信令处理
// 提供 WebRTC offer/answer/ICE 交换的信令服务
package stream

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/gin-gonic/gin"
	"github.com/nats-io/nats.go"
	"go.uber.org/zap"
)

// WebRTCSignalingMessage WebRTC 信令消息
type WebRTCSignalingMessage struct {
	Type      string `json:"type"`       // offer, answer, ice-candidate
	PeerID    string `json:"peer_id"`    // P2P 连接 ID
	DeviceID  string `json:"device_id"`  // 设备 ID
	UserID    string `json:"user_id"`    // 用户 ID
	SDP       string `json:"sdp"`        // SDP (for offer/answer)
	SDPType   string `json:"sdp_type"`   // SDP type (offer/answer)
	Candidate string `json:"candidate"`  // ICE candidate
	SDPMid    string `json:"sdp_mid"`    // SDP mid
	SDPMLine  int    `json:"sdp_mline"`  // SDP m-line index
	Timestamp int64  `json:"timestamp"`  // 时间戳
}

// WebRTCPeer WebRTC 对等连接信息
type WebRTCPeer struct {
	PeerID     string    `json:"peer_id"`
	UserID     string    `json:"user_id"`
	DeviceID   string    `json:"device_id"`
	AgentID    string    `json:"agent_id"`
	CreatedAt  time.Time `json:"created_at"`
	LastActive time.Time `json:"last_active"`
}

// WebRTCHandler WebRTC 信令处理器
type WebRTCHandler struct {
	hub        *Hub
	log        *zap.Logger
	sessionMgr *jwt.SessionManager
	nc         *nats.Conn // NATS 连接

	// WebRTC peers: peerID -> *WebRTCPeer
	peers sync.Map

	// 用户到 peer 的映射: userID -> peerID
	userPeers sync.Map

	// 设备到 peer 的映射: deviceID -> []peerID
	devicePeers sync.Map
}

// NewWebRTCHandler 创建 WebRTC 处理器
func NewWebRTCHandler(hub *Hub, log *zap.Logger, sessionSecret string, nc *nats.Conn) *WebRTCHandler {
	h := &WebRTCHandler{
		hub:        hub,
		log:        log,
		sessionMgr: jwt.NewSessionManager(sessionSecret, "cloudphone-webrtc", 30*time.Minute),
		nc:         nc,
	}

	// 订阅来自 Agent 的 WebRTC 信令消息
	if nc != nil {
		go h.subscribeAgentMessages()
	}

	return h
}

// subscribeAgentMessages 订阅来自 Agent 的 WebRTC 消息
func (h *WebRTCHandler) subscribeAgentMessages() {
	// 订阅 Agent 的 answer 和 ICE 消息
	sub, err := h.nc.Subscribe("webrtc.agent.*", func(msg *nats.Msg) {
		var signaling WebRTCSignalingMessage
		if err := json.Unmarshal(msg.Data, &signaling); err != nil {
			h.log.Error("Failed to parse WebRTC signaling message", zap.Error(err))
			return
		}

		h.handleAgentSignaling(&signaling)
	})

	if err != nil {
		h.log.Error("Failed to subscribe to agent WebRTC messages", zap.Error(err))
		return
	}

	h.log.Info("Subscribed to agent WebRTC messages", zap.String("subject", sub.Subject))
}

// handleAgentSignaling 处理来自 Agent 的信令消息
func (h *WebRTCHandler) handleAgentSignaling(msg *WebRTCSignalingMessage) {
	switch msg.Type {
	case "answer":
		// 转发 answer 到对应的用户
		h.forwardToUser(msg)
	case "ice-candidate":
		// 转发 ICE candidate 到对应的用户
		h.forwardToUser(msg)
	default:
		h.log.Warn("Unknown signaling message type from agent", zap.String("type", msg.Type))
	}
}

// forwardToUser 转发消息到用户（通过 WebSocket）
func (h *WebRTCHandler) forwardToUser(msg *WebRTCSignalingMessage) {
	// 查找 peer
	if peer, ok := h.peers.Load(msg.PeerID); ok {
		p := peer.(*WebRTCPeer)

		// 查找用户的 WebSocket 连接
		if session, ok := h.hub.GetDeviceSession(p.DeviceID); ok {
			if session.UserConn != nil {
				data, _ := json.Marshal(map[string]interface{}{
					"type":        "webrtc_" + msg.Type,
					"peer_id":     msg.PeerID,
					"sdp":         msg.SDP,
					"sdp_type":    msg.SDPType,
					"candidate":   msg.Candidate,
					"sdp_mid":     msg.SDPMid,
					"sdp_mline":   msg.SDPMLine,
					"timestamp":   msg.Timestamp,
				})

				select {
				case session.UserConn.Send <- data:
					h.log.Debug("Forwarded WebRTC signaling to user",
						zap.String("peer_id", msg.PeerID),
						zap.String("type", msg.Type),
					)
				default:
					h.log.Warn("User send buffer full, dropping WebRTC signaling",
						zap.String("peer_id", msg.PeerID),
					)
				}
			}
		}
	}
}

// HandleCreateOffer 创建 WebRTC Offer
// POST /api/webrtc/offer
func (h *WebRTCHandler) HandleCreateOffer(c *gin.Context) {
	// 验证 JWT
	token := c.GetHeader("Authorization")
	if len(token) > 7 && token[:7] == "Bearer " {
		token = token[7:]
	}

	claims, err := h.sessionMgr.ValidateSession(token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}

	// 解析请求
	var req struct {
		DeviceID string `json:"device_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "device_id required"})
		return
	}

	// 检查设备是否有活跃的 Agent 连接
	session, hasSession := h.hub.GetDeviceSession(req.DeviceID)
	if !hasSession || session.AgentConn == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":     "device not available",
			"fallback":  "websocket",
			"message":   "No active agent connection, please use WebSocket",
		})
		return
	}

	// 生成 peer ID
	peerID := generatePeerID()

	// 创建 peer 记录
	peer := &WebRTCPeer{
		PeerID:     peerID,
		UserID:     claims.UserID,
		DeviceID:   req.DeviceID,
		AgentID:    session.AgentID,
		CreatedAt:  time.Now(),
		LastActive: time.Now(),
	}
	h.peers.Store(peerID, peer)
	h.userPeers.Store(claims.UserID, peerID)

	// 更新设备 peer 映射
	if peers, ok := h.devicePeers.Load(req.DeviceID); ok {
		peerList := peers.([]string)
		peerList = append(peerList, peerID)
		h.devicePeers.Store(req.DeviceID, peerList)
	} else {
		h.devicePeers.Store(req.DeviceID, []string{peerID})
	}

	// 发送 offer 请求到 Agent（通过 NATS）
	offerRequest := WebRTCSignalingMessage{
		Type:      "request_offer",
		PeerID:    peerID,
		DeviceID:  req.DeviceID,
		UserID:    claims.UserID,
		Timestamp: time.Now().UnixMilli(),
	}

	// 发布到 NATS，让 Agent 创建 offer
	if h.nc != nil {
		data, _ := json.Marshal(offerRequest)
		subject := "webrtc.agent." + session.AgentID
		if err := h.nc.Publish(subject, data); err != nil {
			h.log.Error("Failed to send offer request to agent", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to contact agent"})
			return
		}
	}

	h.log.Info("WebRTC offer request sent to agent",
		zap.String("peer_id", peerID),
		zap.String("device_id", req.DeviceID),
		zap.String("agent_id", session.AgentID),
	)

	// 返回 peer ID，等待 Agent 返回 offer
	c.JSON(http.StatusOK, gin.H{
		"peer_id":   peerID,
		"device_id": req.DeviceID,
		"status":    "pending",
		"message":   "Offer request sent to agent, waiting for response",
	})
}

// HandleAnswer 处理 WebRTC Answer
// POST /api/webrtc/answer
func (h *WebRTCHandler) HandleAnswer(c *gin.Context) {
	// 验证 JWT
	token := c.GetHeader("Authorization")
	if len(token) > 7 && token[:7] == "Bearer " {
		token = token[7:]
	}

	_, err := h.sessionMgr.ValidateSession(token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}

	// 解析请求
	var req struct {
		PeerID  string `json:"peer_id" binding:"required"`
		SDP     string `json:"sdp" binding:"required"`
		SDPType string `json:"type"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "peer_id and sdp required"})
		return
	}

	// 查找 peer
	peer, ok := h.peers.Load(req.PeerID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "peer not found"})
		return
	}

	p := peer.(*WebRTCPeer)
	p.LastActive = time.Now()

	// 发送 answer 到 Agent（通过 NATS）
	answer := WebRTCSignalingMessage{
		Type:      "answer",
		PeerID:    req.PeerID,
		DeviceID:  p.DeviceID,
		UserID:    p.UserID,
		SDP:       req.SDP,
		SDPType:   req.SDPType,
		Timestamp: time.Now().UnixMilli(),
	}

	if h.nc != nil {
		data, _ := json.Marshal(answer)
		subject := "webrtc.agent." + p.AgentID
		if err := h.nc.Publish(subject, data); err != nil {
			h.log.Error("Failed to send answer to agent", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to send answer"})
			return
		}
	}

	h.log.Info("WebRTC answer sent to agent",
		zap.String("peer_id", req.PeerID),
		zap.String("device_id", p.DeviceID),
	)

	c.JSON(http.StatusOK, gin.H{
		"peer_id": req.PeerID,
		"status":  "connected",
	})
}

// HandleICECandidate 处理 ICE Candidate
// POST /api/webrtc/ice
func (h *WebRTCHandler) HandleICECandidate(c *gin.Context) {
	// 验证 JWT
	token := c.GetHeader("Authorization")
	if len(token) > 7 && token[:7] == "Bearer " {
		token = token[7:]
	}

	_, err := h.sessionMgr.ValidateSession(token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}

	// 解析请求
	var req struct {
		PeerID     string `json:"peer_id" binding:"required"`
		Candidate  string `json:"candidate" binding:"required"`
		SDPMid     string `json:"sdp_mid"`
		SDPMLine   int    `json:"sdp_mline_index"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "peer_id and candidate required"})
		return
	}

	// 查找 peer
	peer, ok := h.peers.Load(req.PeerID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "peer not found"})
		return
	}

	p := peer.(*WebRTCPeer)
	p.LastActive = time.Now()

	// 发送 ICE candidate 到 Agent（通过 NATS）
	ice := WebRTCSignalingMessage{
		Type:      "ice-candidate",
		PeerID:    req.PeerID,
		DeviceID:  p.DeviceID,
		UserID:    p.UserID,
		Candidate: req.Candidate,
		SDPMid:    req.SDPMid,
		SDPMLine:  req.SDPMLine,
		Timestamp: time.Now().UnixMilli(),
	}

	if h.nc != nil {
		data, _ := json.Marshal(ice)
		subject := "webrtc.agent." + p.AgentID
		if err := h.nc.Publish(subject, data); err != nil {
			h.log.Error("Failed to send ICE candidate to agent", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to send ICE candidate"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"peer_id": req.PeerID,
		"status":  "received",
	})
}

// HandleGetPeerStatus 获取 Peer 状态
// GET /api/webrtc/peer/:peer_id
func (h *WebRTCHandler) HandleGetPeerStatus(c *gin.Context) {
	peerID := c.Param("peer_id")

	peer, ok := h.peers.Load(peerID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "peer not found"})
		return
	}

	p := peer.(*WebRTCPeer)

	c.JSON(http.StatusOK, gin.H{
		"peer_id":      p.PeerID,
		"device_id":    p.DeviceID,
		"agent_id":     p.AgentID,
		"created_at":   p.CreatedAt.Unix(),
		"last_active":  p.LastActive.Unix(),
	})
}

// HandleDisconnect 断开 Peer 连接
// DELETE /api/webrtc/peer/:peer_id
func (h *WebRTCHandler) HandleDisconnect(c *gin.Context) {
	peerID := c.Param("peer_id")

	peer, ok := h.peers.Load(peerID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "peer not found"})
		return
	}

	p := peer.(*WebRTCPeer)

	// 通知 Agent 断开连接
	if h.nc != nil {
		disconnect := WebRTCSignalingMessage{
			Type:      "disconnect",
			PeerID:    peerID,
			DeviceID:  p.DeviceID,
			Timestamp: time.Now().UnixMilli(),
		}
		data, _ := json.Marshal(disconnect)
		subject := "webrtc.agent." + p.AgentID
		h.nc.Publish(subject, data)
	}

	// 清理 peer
	h.peers.Delete(peerID)
	h.userPeers.Delete(p.UserID)

	// 从设备 peer 列表中移除
	if peers, ok := h.devicePeers.Load(p.DeviceID); ok {
		peerList := peers.([]string)
		newList := make([]string, 0)
		for _, pid := range peerList {
			if pid != peerID {
				newList = append(newList, pid)
			}
		}
		if len(newList) == 0 {
			h.devicePeers.Delete(p.DeviceID)
		} else {
			h.devicePeers.Store(p.DeviceID, newList)
		}
	}

	h.log.Info("WebRTC peer disconnected",
		zap.String("peer_id", peerID),
		zap.String("device_id", p.DeviceID),
	)

	c.JSON(http.StatusOK, gin.H{
		"peer_id": peerID,
		"status":  "disconnected",
	})
}

// GetStats 获取 WebRTC 统计信息
func (h *WebRTCHandler) GetStats() map[string]interface{} {
	peerCount := 0
	h.peers.Range(func(_, _ interface{}) bool {
		peerCount++
		return true
	})

	deviceCount := 0
	h.devicePeers.Range(func(_, _ interface{}) bool {
		deviceCount++
		return true
	})

	return map[string]interface{}{
		"total_peers":   peerCount,
		"active_devices": deviceCount,
	}
}

// generatePeerID 生成 Peer ID
func generatePeerID() string {
	return "peer_" + time.Now().Format("20060102150405") + randomString(8)
}
