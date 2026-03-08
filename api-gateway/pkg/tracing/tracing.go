// Package tracing 分布式追踪配置
// 使用 OpenTelemetry 进行分布式追踪
package tracing

import (
	"context"
	"fmt"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// Config 追踪配置
type Config struct {
	ServiceName    string
	ServiceVersion string
	OTLPEndpoint   string // OpenTelemetry Collector 地址
	Enabled        bool
	SampleRate     float64 // 采样率 0-1
}

// LoadConfig 从环境变量加载配置
func LoadConfig(serviceName string) *Config {
	return &Config{
		ServiceName:    serviceName,
		ServiceVersion: getEnv("SERVICE_VERSION", "1.0.0"),
		OTLPEndpoint:   getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4317"),
		Enabled:        getEnv("TRACING_ENABLED", "false") == "true",
		SampleRate:     1.0, // 默认 100% 采样
	}
}

// Tracer 追踪器
type Tracer struct {
	tracer    trace.Tracer
	provider  *sdktrace.TracerProvider
	exporter  *otlptrace.Exporter
	logger    *zap.Logger
	enabled   bool
}

// NewTracer 创建追踪器
func NewTracer(cfg *Config, logger *zap.Logger) (*Tracer, error) {
	if !cfg.Enabled {
		logger.Info("Tracing disabled")
		return &Tracer{enabled: false, logger: logger}, nil
	}

	// 创建 OTLP exporter
	exporter, err := otlptrace.New(
		context.Background(),
		otlptracegrpc.NewClient(
			otlptracegrpc.WithEndpoint(cfg.OTLPEndpoint),
			otlptracegrpc.WithInsecure(),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create OTLP exporter: %w", err)
	}

	// 创建资源
	res, err := resource.New(
		context.Background(),
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			semconv.ServiceVersion(cfg.ServiceVersion),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// 创建 TracerProvider
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.TraceIDRatioBased(cfg.SampleRate)),
	)

	// 设置全局 TracerProvider
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	tracer := provider.Tracer(cfg.ServiceName)

	logger.Info("Tracing enabled",
		zap.String("service", cfg.ServiceName),
		zap.String("endpoint", cfg.OTLPEndpoint),
	)

	return &Tracer{
		tracer:   tracer,
		provider: provider,
		exporter: exporter,
		logger:   logger,
		enabled:  true,
	}, nil
}

// StartSpan 开始一个 Span
func (t *Tracer) StartSpan(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	if !t.enabled {
		return ctx, trace.SpanFromContext(ctx)
	}
	return t.tracer.Start(ctx, name, opts...)
}

// Shutdown 关闭追踪器
func (t *Tracer) Shutdown(ctx context.Context) error {
	if !t.enabled {
		return nil
	}

	if err := t.provider.Shutdown(ctx); err != nil {
		t.logger.Error("Failed to shutdown tracer provider", zap.Error(err))
		return err
	}

	t.logger.Info("Tracer shutdown complete")
	return nil
}

// IsEnabled 检查是否启用
func (t *Tracer) IsEnabled() bool {
	return t.enabled
}

// GetTracer 获取原生 Tracer
func (t *Tracer) GetTracer() trace.Tracer {
	return t.tracer
}

// ==================== 辅助函数 ====================

// SpanFromContext 从 Context 获取 Span
func SpanFromContext(ctx context.Context) trace.Span {
	return trace.SpanFromContext(ctx)
}

// AddEventToSpan 向 Span 添加事件
func AddEventToSpan(ctx context.Context, name string, attrs ...trace.EventOption) {
	span := trace.SpanFromContext(ctx)
	if span.IsRecording() {
		span.AddEvent(name, attrs...)
	}
}

// SetSpanError 设置 Span 错误
func SetSpanError(ctx context.Context, err error) {
	span := trace.SpanFromContext(ctx)
	if span.IsRecording() {
		span.RecordError(err)
	}
}

// SetSpanAttributes 设置 Span 属性
func SetSpanAttributes(ctx context.Context, attrs ...attribute.KeyValue) {
	span := trace.SpanFromContext(ctx)
	if span.IsRecording() {
		span.SetAttributes(attrs...)
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
