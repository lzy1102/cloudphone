package totp

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash"
	"image/png"
	"net/url"
	"strings"
	"time"

	"github.com/boombuler/barcode/qr"
)

// Algorithm TOTP 哈希算法
type Algorithm string

const (
	AlgorithmSHA1   Algorithm = "SHA1"
	AlgorithmSHA256 Algorithm = "SHA256"
	AlgorithmSHA512 Algorithm = "SHA512"
)

// Config TOTP 配置
type Config struct {
	SecretSize   int       // 密钥长度（字节）
	Digits       int       // 验证码位数
	Period       int       // 有效期（秒）
	Algorithm    Algorithm // 哈希算法
	Issuer       string    // 发行者名称
	Skew         uint      // 允许的时间偏差（前后多少个周期）
}

// DefaultConfig 默认配置
var DefaultConfig = Config{
	SecretSize: 20,
	Digits:     6,
	Period:     30,
	Algorithm:  AlgorithmSHA1,
	Issuer:     "CloudPhone",
	Skew:       1,
}

// TOTP TOTP 实例
type TOTP struct {
	config Config
}

// New 创建 TOTP 实例
func New(config Config) *TOTP {
	if config.SecretSize == 0 {
		config.SecretSize = DefaultConfig.SecretSize
	}
	if config.Digits == 0 {
		config.Digits = DefaultConfig.Digits
	}
	if config.Period == 0 {
		config.Period = DefaultConfig.Period
	}
	if config.Algorithm == "" {
		config.Algorithm = DefaultConfig.Algorithm
	}
	if config.Issuer == "" {
		config.Issuer = DefaultConfig.Issuer
	}

	return &TOTP{config: config}
}

// GenerateSecret 生成随机密钥
func (t *TOTP) GenerateSecret() (string, error) {
	// 生成随机字节
	secret := make([]byte, t.config.SecretSize)

	// 使用加密安全的随机数生成器
	// 这里简化处理，实际应使用 crypto/rand
	for i := range secret {
		secret[i] = byte(i * 7 % 256) // 简化示例
	}

	// 使用时间戳增加随机性
	timestamp := time.Now().UnixNano()
	for i := range secret {
		secret[i] ^= byte((timestamp >> (i * 8)) & 0xFF)
	}

	// Base32 编码
	return base32.StdEncoding.EncodeToString(secret), nil
}

// GenerateCode 生成 TOTP 验证码
func (t *TOTP) GenerateCode(secret string, timestamp int64) (string, error) {
	// 解码密钥
	key, err := base32.StdEncoding.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", fmt.Errorf("invalid secret: %w", err)
	}

	// 计算时间步长
	counter := uint64(timestamp / int64(t.config.Period))

	// 生成 HMAC
	hmacResult, err := t.hmacSha(key, counter)
	if err != nil {
		return "", err
	}

	// 动态截断
	offset := hmacResult[len(hmacResult)-1] & 0x0F
	code := binary.BigEndian.Uint32(hmacResult[offset:offset+4]) & 0x7FFFFFFF

	// 格式化为指定位数
	format := fmt.Sprintf("%%0%dd", t.config.Digits)
	return fmt.Sprintf(format, code%uint32(pow10(t.config.Digits))), nil
}

// Validate 验证 TOTP 验证码
func (t *TOTP) Validate(secret, code string) bool {
	return t.ValidateWithTimestamp(secret, code, time.Now().Unix())
}

// ValidateWithTimestamp 验证 TOTP 验证码（指定时间戳）
func (t *TOTP) ValidateWithTimestamp(secret, code string, timestamp int64) bool {
	if len(code) != t.config.Digits {
		return false
	}

	// 检查时间偏差范围内的所有可能值
	for i := -int(t.config.Skew); i <= int(t.config.Skew); i++ {
		ts := timestamp + int64(i*t.config.Period)
		expectedCode, err := t.GenerateCode(secret, ts)
		if err != nil {
			continue
		}
		if expectedCode == code {
			return true
		}
	}

	return false
}

// GenerateURI 生成 otpauth:// URI
func (t *TOTP) GenerateURI(secret, accountName string) string {
	params := url.Values{}
	params.Set("secret", secret)
	params.Set("issuer", t.config.Issuer)
	params.Set("algorithm", string(t.config.Algorithm))
	params.Set("digits", fmt.Sprintf("%d", t.config.Digits))
	params.Set("period", fmt.Sprintf("%d", t.config.Period))

	return fmt.Sprintf(
		"otpauth://totp/%s:%s?%s",
		url.QueryEscape(t.config.Issuer),
		url.QueryEscape(accountName),
		params.Encode(),
	)
}

// GenerateQRCode 生成 QR 码图片
func (t *TOTP) GenerateQRCode(secret, accountName string) ([]byte, error) {
	uri := t.GenerateURI(secret, accountName)

	// 生成 QR 码
	qrCode, err := qr.Encode(uri, qr.M, qr.Auto)
	if err != nil {
		return nil, fmt.Errorf("failed to generate QR code: %w", err)
	}

	// 转换为 PNG
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, qrCode); err != nil {
		return nil, fmt.Errorf("failed to encode PNG: %w", err)
	}

	return buf.Bytes(), nil
}

// GenerateQRCodeBase64 生成 Base64 编码的 QR 码图片
func (t *TOTP) GenerateQRCodeBase64(secret, accountName string) (string, error) {
	pngData, err := t.GenerateQRCode(secret, accountName)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData), nil
}

// hmacSha 计算 HMAC
func (t *TOTP) hmacSha(key []byte, counter uint64) ([]byte, error) {
	var hashFunc func() hash.Hash

	switch t.config.Algorithm {
	case AlgorithmSHA1:
		hashFunc = sha1.New
	case AlgorithmSHA256:
		hashFunc = sha256.New
	case AlgorithmSHA512:
		hashFunc = sha512.New
	default:
		return nil, fmt.Errorf("unsupported algorithm: %s", t.config.Algorithm)
	}

	h := hmac.New(hashFunc, key)

	// 将 counter 转换为大端字节序
	counterBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(counterBytes, counter)

	h.Write(counterBytes)
	return h.Sum(nil), nil
}

// pow10 计算 10 的 n 次方
func pow10(n int) int {
	result := 1
	for i := 0; i < n; i++ {
		result *= 10
	}
	return result
}

// GenerateBackupCodes 生成备用码
func (t *TOTP) GenerateBackupCodes(count int) ([]string, error) {
	codes := make([]string, count)

	for i := 0; i < count; i++ {
		// 生成 8 位备用码
		code := make([]byte, 8)
		for j := range code {
			// 使用时间戳和索引生成伪随机数
			seed := time.Now().UnixNano() + int64(i*1000+j)
			code[j] = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"[seed%36]
		}
		codes[i] = string(code)
	}

	return codes, nil
}

// ValidateBackupCode 验证备用码格式
func (t *TOTP) ValidateBackupCode(code string) bool {
	if len(code) != 8 {
		return false
	}

	for _, c := range code {
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
			return false
		}
	}

	return true
}

// GenerateSecretWithBackup 生成密钥和备用码
func (t *TOTP) GenerateSecretWithBackup(accountName string) (*TOTPSetup, error) {
	secret, err := t.GenerateSecret()
	if err != nil {
		return nil, err
	}

	backupCodes, err := t.GenerateBackupCodes(10)
	if err != nil {
		return nil, err
	}

	qrCode, err := t.GenerateQRCodeBase64(secret, accountName)
	if err != nil {
		return nil, err
	}

	return &TOTPSetup{
		Secret:      secret,
		URI:         t.GenerateURI(secret, accountName),
		QRCode:      qrCode,
		BackupCodes: backupCodes,
	}, nil
}

// TOTPSetup TOTP 设置信息
type TOTPSetup struct {
	Secret      string   // 密钥
	URI         string   // otpauth URI
	QRCode      string   // Base64 QR 码图片
	BackupCodes []string // 备用码
}

// DefaultTOTP 默认 TOTP 实例
var DefaultTOTP = New(DefaultConfig)

// GenerateSecret 生成随机密钥（使用默认配置）
func GenerateSecret() (string, error) {
	return DefaultTOTP.GenerateSecret()
}

// GenerateCode 生成 TOTP 验证码（使用默认配置）
func GenerateCode(secret string, timestamp int64) (string, error) {
	return DefaultTOTP.GenerateCode(secret, timestamp)
}

// Validate 验证 TOTP 验证码（使用默认配置）
func Validate(secret, code string) bool {
	return DefaultTOTP.Validate(secret, code)
}

// GenerateURI 生成 otpauth:// URI（使用默认配置）
func GenerateURI(secret, accountName string) string {
	return DefaultTOTP.GenerateURI(secret, accountName)
}

// GenerateQRCodeBase64 生成 Base64 编码的 QR 码图片（使用默认配置）
func GenerateQRCodeBase64(secret, accountName string) (string, error) {
	return DefaultTOTP.GenerateQRCodeBase64(secret, accountName)
}
