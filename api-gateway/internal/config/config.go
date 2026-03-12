// Package config 配置管理
package config

import (
	"os"
	"strconv"
	"time"
)

// Config 应用配置
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	JWT     JWTConfig
	Storage  StorageConfig
	NATS    NATSConfig
	Redis   RedisConfig
	Log     LogConfig
	Agent   AgentConfig
}

// ServerConfig 服务配置
type ServerConfig struct {
	Host         string
	Port         int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	URI      string
	Database string
	PoolSize int
}

// JWTConfig JWT 配置
type JWTConfig struct {
	Secret     string
	ExpireTime time.Duration
}

// StorageType 存储类型
type StorageType string

const (
	StorageTypeMinIO StorageType = "minio"
	StorageTypeCOS   StorageType = "cos"
	StorageTypeOSS   StorageType = "oss"
)

// StorageConfig 存储配置
type StorageConfig struct {
	Type StorageType
	// MinIO 配置
	MinIO MinIOConfig
	// 腾讯云 COS 配置
	COS COSConfig
	// 阿里云 OSS 配置
	OSS OSSConfig
}

// MinIOConfig MinIO 配置
type MinIOConfig struct {
	Endpoint        string // 内部端点 (用于 API Gateway 连接 MinIO)
	ExternalEndpoint string // 外部端点 (用于生成预签名 URL，Agent 需要访问)
	AccessKey       string
	SecretKey       string
	Bucket          string
	Secure          bool
}

// COSConfig 腾讯云 COS 配置
type COSConfig struct {
	SecretID  string
	SecretKey string
	Region    string
	Bucket    string
}

// OSSConfig 阿里云 OSS 配置
type OSSConfig struct {
	AccessKeyID     string
	AccessKeySecret string
	Region          string
	Bucket          string
}

// NATSConfig NATS 配置
type NATSConfig struct {
	URL string
}

// RedisConfig Redis 配置
type RedisConfig struct {
	URL string
}

// AgentConfig Agent 配置
type AgentConfig struct {
	DefaultAndroidImage string // 默认 Android 镜像
}

// LogConfig 日志配置
type LogConfig struct {
	Level  string
	Format string
}

// Load 加载配置
func Load() *Config {
	storageType := StorageType(getEnv("STORAGE_TYPE", "minio"))

	return &Config{
		Server: ServerConfig{
			Host:         getEnv("SERVER_HOST", "0.0.0.0"),
			Port:         getEnvInt("SERVER_PORT", 8080),
			ReadTimeout:  time.Duration(getEnvInt("SERVER_READ_TIMEOUT", 30)) * time.Second,
			WriteTimeout: time.Duration(getEnvInt("SERVER_WRITE_TIMEOUT", 30)) * time.Second,
			IdleTimeout:  time.Duration(getEnvInt("SERVER_IDLE_TIMEOUT", 120)) * time.Second,
		},
		Database: DatabaseConfig{
			// 兼容 MONGO_URI 和 MONGODB_URI 两种环境变量名
			URI:      getEnvMulti("MONGO_URI", "MONGODB_URI", "mongodb://localhost:27017/cloudphone"),
			Database: getEnvMulti("MONGO_DATABASE", "MONGODB_DATABASE", "cloudphone"),
			PoolSize: getEnvInt("MONGODB_POOL_SIZE", 100),
		},
		JWT: JWTConfig{
			Secret:     getEnv("JWT_SECRET", "your-jwt-secret-change-me"),
			ExpireTime: time.Duration(getEnvInt("JWT_EXPIRE_HOURS", 24)) * time.Hour,
		},
		Storage: StorageConfig{
			Type: storageType,
			MinIO: MinIOConfig{
				Endpoint:         getEnv("MINIO_ENDPOINT", "localhost:9000"),
				ExternalEndpoint: getEnv("MINIO_EXTERNAL_ENDPOINT", ""), // 外部访问端点，用于预签名 URL
				AccessKey:        getEnv("MINIO_ACCESS_KEY", "minioadmin"),
				SecretKey:        getEnv("MINIO_SECRET_KEY", "minioadmin"),
				Bucket:           getEnv("MINIO_BUCKET", "cloudphone-backups"),
				Secure:           getEnvBool("MINIO_USE_SSL", false),
			},
			COS: COSConfig{
				SecretID:  getEnv("COS_SECRET_ID", ""),
				SecretKey: getEnv("COS_SECRET_KEY", ""),
				Region:    getEnv("COS_REGION", "ap-guangzhou"),
				Bucket:    getEnv("COS_BUCKET", ""),
			},
			OSS: OSSConfig{
				AccessKeyID:     getEnv("OSS_ACCESS_KEY_ID", ""),
				AccessKeySecret: getEnv("OSS_ACCESS_KEY_SECRET", ""),
				Region:          getEnv("OSS_REGION", "oss-cn-hangzhou"),
				Bucket:          getEnv("OSS_BUCKET", ""),
			},
		},
		NATS: NATSConfig{
			URL: getEnv("NATS_URL", "nats://localhost:4222"),
		},
		Redis: RedisConfig{
			URL: getEnv("REDIS_URL", "redis://localhost:6379"),
		},
		Log: LogConfig{
			Level:  getEnv("LOG_LEVEL", "info"),
			Format: getEnv("LOG_FORMAT", "json"),
		},
		Agent: AgentConfig{
			DefaultAndroidImage: getEnv("DEFAULT_ANDROID_IMAGE", "redroid/redroid:12.0.0_64only-latest"),
		},
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvMulti 支持多个环境变量名，按顺序优先
func getEnvMulti(keys ...string) string {
	for i := 0; i < len(keys)-1; i++ {
		if value := os.Getenv(keys[i]); value != "" {
			return value
		}
	}
	return keys[len(keys)-1]
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolVal, err := strconv.ParseBool(value); err == nil {
			return boolVal
		}
	}
	return defaultValue
}
