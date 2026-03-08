package email

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"html/template"
	"log"
	"net/smtp"
	"strings"
	"time"
)

// Config 邮件服务配置
type Config struct {
	Host         string // SMTP 服务器地址
	Port         int    // SMTP 端口
	Username     string // 用户名
	Password     string // 密码
	From         string // 发件人地址
	FromName     string // 发件人名称
	UseTLS       bool   // 是否使用 TLS
	SkipVerify   bool   // 是否跳过证书验证
	TemplatesDir string // 模板目录
}

// Service 邮件服务
type Service struct {
	config Config
	auth   smtp.Auth
	client *smtp.Client
}

// Email 邮件内容
type Email struct {
	To      []string
	Subject string
	Body    string
	IsHTML  bool
}

// NewService 创建邮件服务
func NewService(config Config) *Service {
	var auth smtp.Auth
	if config.Username != "" {
		auth = smtp.PlainAuth("", config.Username, config.Password, config.Host)
	}

	return &Service{
		config: config,
		auth:   auth,
	}
}

// Send 发送邮件
func (s *Service) Send(email Email) error {
	if len(email.To) == 0 {
		return fmt.Errorf("no recipients specified")
	}

	// 构建邮件头
	headers := make(map[string]string)
	headers["From"] = s.formatAddress(s.config.From, s.config.FromName)
	headers["To"] = strings.Join(email.To, ", ")
	headers["Subject"] = email.Subject
	headers["Date"] = time.Now().Format(time.RFC1123Z)
	headers["MIME-Version"] = "1.0"

	if email.IsHTML {
		headers["Content-Type"] = "text/html; charset=UTF-8"
	} else {
		headers["Content-Type"] = "text/plain; charset=UTF-8"
	}

	// 构建邮件内容
	var msg bytes.Buffer
	for k, v := range headers {
		msg.WriteString(fmt.Sprintf("%s: %s\r\n", k, v))
	}
	msg.WriteString("\r\n")
	msg.WriteString(email.Body)

	// 发送邮件
	addr := fmt.Sprintf("%s:%d", s.config.Host, s.config.Port)

	if s.config.UseTLS {
		return s.sendWithTLS(addr, email.To, msg.Bytes())
	}

	return smtp.SendMail(addr, s.auth, s.config.From, email.To, msg.Bytes())
}

// sendWithTLS 使用 TLS 发送邮件
func (s *Service) sendWithTLS(addr string, to []string, msg []byte) error {
	// TLS 配置
	tlsConfig := &tls.Config{
		InsecureSkipVerify: s.config.SkipVerify,
		ServerName:         s.config.Host,
	}

	// 连接服务器
	conn, err := tls.Dial("tcp", addr, tlsConfig)
	if err != nil {
		return fmt.Errorf("failed to connect: %w", err)
	}

	// 创建 SMTP 客户端
	client, err := smtp.NewClient(conn, s.config.Host)
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}
	defer client.Close()

	// 认证
	if s.auth != nil {
		if err := client.Auth(s.auth); err != nil {
			return fmt.Errorf("authentication failed: %w", err)
		}
	}

	// 设置发件人
	if err := client.Mail(s.config.From); err != nil {
		return fmt.Errorf("failed to set sender: %w", err)
	}

	// 设置收件人
	for _, recipient := range to {
		if err := client.Rcpt(recipient); err != nil {
			return fmt.Errorf("failed to set recipient %s: %w", recipient, err)
		}
	}

	// 发送内容
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("failed to get data writer: %w", err)
	}

	_, err = writer.Write(msg)
	if err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("failed to close writer: %w", err)
	}

	return client.Quit()
}

// formatAddress 格式化邮件地址
func (s *Service) formatAddress(email, name string) string {
	if name == "" {
		return email
	}
	return fmt.Sprintf("%s <%s>", name, email)
}

// SendVerificationEmail 发送验证邮件
func (s *Service) SendVerificationEmail(to, username, verifyLink string) error {
	tmpl, err := template.New("verification").Parse(`
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <style>
        body { font-family: Arial, sans-serif; line-height: 1.6; color: #333; }
        .container { max-width: 600px; margin: 0 auto; padding: 20px; }
        .header { background: #4A90D9; color: white; padding: 20px; text-align: center; }
        .content { background: #f9f9f9; padding: 30px; border-radius: 5px; margin-top: 20px; }
        .button { display: inline-block; background: #4A90D9; color: white; padding: 12px 30px;
                  text-decoration: none; border-radius: 5px; margin: 20px 0; }
        .footer { text-align: center; color: #666; font-size: 12px; margin-top: 20px; }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>邮箱验证</h1>
        </div>
        <div class="content">
            <p>您好，{{.Username}}！</p>
            <p>感谢您注册云手机服务。请点击下方按钮验证您的邮箱地址：</p>
            <p style="text-align: center;">
                <a href="{{.VerifyLink}}" class="button">验证邮箱</a>
            </p>
            <p>或者复制以下链接到浏览器：</p>
            <p style="word-break: break-all; color: #4A90D9;">{{.VerifyLink}}</p>
            <p>此链接将在 24 小时后失效。</p>
            <p>如果您没有注册此账户，请忽略此邮件。</p>
        </div>
        <div class="footer">
            <p>© 2024 云手机服务. 保留所有权利。</p>
        </div>
    </div>
</body>
</html>
`)

	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}

	var body bytes.Buffer
	data := struct {
		Username   string
		VerifyLink string
	}{
		Username:   username,
		VerifyLink: verifyLink,
	}

	if err := tmpl.Execute(&body, data); err != nil {
		return fmt.Errorf("failed to execute template: %w", err)
	}

	return s.Send(Email{
		To:      []string{to},
		Subject: "验证您的邮箱 - 云手机服务",
		Body:    body.String(),
		IsHTML:  true,
	})
}

// SendPasswordResetEmail 发送密码重置邮件
func (s *Service) SendPasswordResetEmail(to, username, resetLink string) error {
	tmpl, err := template.New("password_reset").Parse(`
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <style>
        body { font-family: Arial, sans-serif; line-height: 1.6; color: #333; }
        .container { max-width: 600px; margin: 0 auto; padding: 20px; }
        .header { background: #E74C3C; color: white; padding: 20px; text-align: center; }
        .content { background: #f9f9f9; padding: 30px; border-radius: 5px; margin-top: 20px; }
        .button { display: inline-block; background: #E74C3C; color: white; padding: 12px 30px;
                  text-decoration: none; border-radius: 5px; margin: 20px 0; }
        .footer { text-align: center; color: #666; font-size: 12px; margin-top: 20px; }
        .warning { background: #FFF3CD; border-left: 4px solid #FFC107; padding: 15px; margin: 20px 0; }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>重置密码</h1>
        </div>
        <div class="content">
            <p>您好，{{.Username}}！</p>
            <p>我们收到了重置您账户密码的请求。请点击下方按钮设置新密码：</p>
            <p style="text-align: center;">
                <a href="{{.ResetLink}}" class="button">重置密码</a>
            </p>
            <p>或者复制以下链接到浏览器：</p>
            <p style="word-break: break-all; color: #E74C3C;">{{.ResetLink}}</p>
            <div class="warning">
                <strong>安全提示：</strong>
                <ul>
                    <li>此链接将在 1 小时后失效</li>
                    <li>如果您没有请求重置密码，请忽略此邮件</li>
                    <li>请勿将此链接分享给他人</li>
                </ul>
            </div>
        </div>
        <div class="footer">
            <p>© 2024 云手机服务. 保留所有权利。</p>
        </div>
    </div>
</body>
</html>
`)

	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}

	var body bytes.Buffer
	data := struct {
		Username  string
		ResetLink string
	}{
		Username:  username,
		ResetLink: resetLink,
	}

	if err := tmpl.Execute(&body, data); err != nil {
		return fmt.Errorf("failed to execute template: %w", err)
	}

	return s.Send(Email{
		To:      []string{to},
		Subject: "重置您的密码 - 云手机服务",
		Body:    body.String(),
		IsHTML:  true,
	})
}

// SendWelcomeEmail 发送欢迎邮件
func (s *Service) SendWelcomeEmail(to, username string) error {
	tmpl, err := template.New("welcome").Parse(`
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <style>
        body { font-family: Arial, sans-serif; line-height: 1.6; color: #333; }
        .container { max-width: 600px; margin: 0 auto; padding: 20px; }
        .header { background: linear-gradient(135deg, #4A90D9, #67B26F); color: white; padding: 30px; text-align: center; }
        .content { background: #f9f9f9; padding: 30px; border-radius: 5px; margin-top: 20px; }
        .features { display: flex; flex-wrap: wrap; gap: 20px; margin: 20px 0; }
        .feature { flex: 1; min-width: 150px; background: white; padding: 15px; border-radius: 5px; text-align: center; }
        .footer { text-align: center; color: #666; font-size: 12px; margin-top: 20px; }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>欢迎加入云手机！</h1>
        </div>
        <div class="content">
            <p>亲爱的 {{.Username}}，</p>
            <p>欢迎加入云手机服务！您现在可以享受以下功能：</p>
            <div class="features">
                <div class="feature">
                    <h3>📱 云端设备</h3>
                    <p>随时随地访问您的云端 Android 设备</p>
                </div>
                <div class="feature">
                    <h3>🔄 自动备份</h3>
                    <p>自动备份您的数据，永不丢失</p>
                </div>
                <div class="feature">
                    <h3>🤖 自动化脚本</h3>
                    <p>运行自动化任务，节省时间</p>
                </div>
            </div>
            <p>立即登录开始体验：</p>
            <p style="text-align: center;">
                <a href="{{.DashboardLink}}" style="display: inline-block; background: #4A90D9; color: white;
                   padding: 12px 30px; text-decoration: none; border-radius: 5px;">进入控制台</a>
            </p>
        </div>
        <div class="footer">
            <p>如有问题，请联系 support@cloudphone.com</p>
            <p>© 2024 云手机服务. 保留所有权利。</p>
        </div>
    </div>
</body>
</html>
`)

	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}

	var body bytes.Buffer
	data := struct {
		Username     string
		DashboardLink string
	}{
		Username:      username,
		DashboardLink: "https://cloud.example.com/dashboard",
	}

	if err := tmpl.Execute(&body, data); err != nil {
		return fmt.Errorf("failed to execute template: %w", err)
	}

	return s.Send(Email{
		To:      []string{to},
		Subject: "欢迎加入云手机服务！",
		Body:    body.String(),
		IsHTML:  true,
	})
}

// SendNotificationEmail 发送通知邮件
func (s *Service) SendNotificationEmail(to, subject, message string) error {
	return s.Send(Email{
		To:      []string{to},
		Subject: subject,
		Body:    message,
		IsHTML:  false,
	})
}

// MockService 模拟邮件服务（用于开发测试）
type MockService struct {
	Emails []Email
}

// NewMockService 创建模拟邮件服务
func NewMockService() *MockService {
	return &MockService{
		Emails: make([]Email, 0),
	}
}

// Send 模拟发送邮件
func (s *MockService) Send(email Email) error {
	s.Emails = append(s.Emails, email)
	log.Printf("Mock email sent to: %v, subject: %s", email.To, email.Subject)
	return nil
}

// SendVerificationEmail 模拟发送验证邮件
func (s *MockService) SendVerificationEmail(to, username, verifyLink string) error {
	return s.Send(Email{
		To:      []string{to},
		Subject: "验证您的邮箱 - 云手机服务",
		Body:    fmt.Sprintf("用户: %s, 验证链接: %s", username, verifyLink),
		IsHTML:  false,
	})
}

// SendPasswordResetEmail 模拟发送密码重置邮件
func (s *MockService) SendPasswordResetEmail(to, username, resetLink string) error {
	return s.Send(Email{
		To:      []string{to},
		Subject: "重置您的密码 - 云手机服务",
		Body:    fmt.Sprintf("用户: %s, 重置链接: %s", username, resetLink),
		IsHTML:  false,
	})
}

// SendWelcomeEmail 模拟发送欢迎邮件
func (s *MockService) SendWelcomeEmail(to, username string) error {
	return s.Send(Email{
		To:      []string{to},
		Subject: "欢迎加入云手机服务！",
		Body:    fmt.Sprintf("欢迎, %s!", username),
		IsHTML:  false,
	})
}

// SendNotificationEmail 模拟发送通知邮件
func (s *MockService) SendNotificationEmail(to, subject, message string) error {
	return s.Send(Email{
		To:      []string{to},
		Subject: subject,
		Body:    message,
		IsHTML:  false,
	})
}

// Clear 清除已发送的邮件
func (s *MockService) Clear() {
	s.Emails = make([]Email, 0)
}

// EmailService 邮件服务接口
type EmailService interface {
	Send(email Email) error
	SendVerificationEmail(to, username, verifyLink string) error
	SendPasswordResetEmail(to, username, resetLink string) error
	SendWelcomeEmail(to, username string) error
	SendNotificationEmail(to, subject, message string) error
}
