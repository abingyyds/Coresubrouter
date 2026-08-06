package common

import (
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

const (
	smtpConnectTimeout   = 15 * time.Second
	smtpOperationTimeout = 45 * time.Second
)

type SMTPConfig struct {
	Server     string
	Port       int
	SSLEnabled bool
	Account    string
	From       string
	Token      string
	FromName   string
}

func (config SMTPConfig) normalized() SMTPConfig {
	config.Server = strings.TrimSpace(config.Server)
	config.Account = strings.TrimSpace(config.Account)
	config.From = strings.TrimSpace(config.From)
	config.Token = strings.TrimSpace(config.Token)
	config.FromName = strings.TrimSpace(config.FromName)
	if config.Port == 0 {
		config.Port = 587
	}
	if config.From == "" {
		config.From = config.Account
	}
	return config
}

func (config SMTPConfig) Validate() error {
	config = config.normalized()
	if config.Server == "" {
		return fmt.Errorf("SMTP 服务器未配置")
	}
	if config.Port < 1 || config.Port > 65535 {
		return fmt.Errorf("SMTP 端口必须在 1-65535 之间")
	}
	if config.Account == "" {
		return fmt.Errorf("SMTP 账户未配置")
	}
	if _, err := mail.ParseAddress(config.From); err != nil {
		return fmt.Errorf("SMTP 发件邮箱格式不正确")
	}
	return nil
}

func (config SMTPConfig) ValidateAuthenticated() error {
	if err := config.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(config.Token) == "" {
		return fmt.Errorf("SMTP 访问凭证未配置")
	}
	return nil
}

func DefaultSMTPConfig() SMTPConfig {
	return SMTPConfig{
		Server:     SMTPServer,
		Port:       SMTPPort,
		SSLEnabled: SMTPSSLEnabled,
		Account:    SMTPAccount,
		From:       SMTPFrom,
		Token:      SMTPToken,
		FromName:   SystemName,
	}
}

func generateMessageID(from string) (string, error) {
	split := strings.Split(from, "@")
	if len(split) < 2 {
		return "", fmt.Errorf("invalid SMTP account")
	}
	domain := split[len(split)-1]
	return fmt.Sprintf("<%d.%s@%s>", time.Now().UnixNano(), GetRandomString(12), domain), nil
}

func SendEmail(subject string, receiver string, content string) error {
	return SendEmailWithConfig(subject, receiver, content, DefaultSMTPConfig())
}

func SendEmailWithConfig(subject string, receiver string, content string, config SMTPConfig) error {
	config = config.normalized()
	if err := config.Validate(); err != nil {
		return err
	}
	fromAddress, _ := mail.ParseAddress(config.From)
	config.From = fromAddress.Address
	recipients, err := parseSMTPRecipients(receiver)
	if err != nil {
		return err
	}
	id, err2 := generateMessageID(config.From)
	if err2 != nil {
		return err2
	}
	fromName := config.FromName
	if fromName == "" {
		fromName = SystemName
	}
	encodedFromName := fmt.Sprintf("=?UTF-8?B?%s?=", base64.StdEncoding.EncodeToString([]byte(fromName)))
	encodedSubject := fmt.Sprintf("=?UTF-8?B?%s?=", base64.StdEncoding.EncodeToString([]byte(subject)))
	message := []byte(fmt.Sprintf("To: %s\r\n"+
		"From: %s <%s>\r\n"+
		"Subject: %s\r\n"+
		"Date: %s\r\n"+
		"Message-ID: %s\r\n"+ // 添加 Message-ID 头
		"Content-Type: text/html; charset=UTF-8\r\n\r\n%s\r\n",
		strings.Join(recipients, ", "), encodedFromName, config.From, encodedSubject, time.Now().Format(time.RFC1123Z), id, content))
	auth := smtp.PlainAuth("", config.Account, config.Token, config.Server)
	if isOutlookServer(config.Account) || containsString(EmailLoginAuthServerList, config.Server) {
		auth = LoginAuth(config.Account, config.Token)
	}
	addr := fmt.Sprintf("%s:%d", config.Server, config.Port)
	err = sendSMTPMessage(addr, config, auth, recipients, message)
	if err != nil {
		SysError(fmt.Sprintf("failed to send email to %s: %v", MaskEmail(recipients[0]), err))
	}
	return err
}

func parseSMTPRecipients(receiver string) ([]string, error) {
	parts := strings.Split(receiver, ";")
	recipients := make([]string, 0, len(parts))
	for _, part := range parts {
		parsed, err := mail.ParseAddress(strings.TrimSpace(part))
		if err != nil || parsed.Address == "" {
			return nil, fmt.Errorf("invalid email recipient")
		}
		recipients = append(recipients, parsed.Address)
	}
	if len(recipients) == 0 {
		return nil, fmt.Errorf("email recipient is empty")
	}
	return recipients, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func sendSMTPMessage(addr string, config SMTPConfig, auth smtp.Auth, recipients []string, message []byte) error {
	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: config.Server,
	}
	dialer := &net.Dialer{Timeout: smtpConnectTimeout}
	implicitTLS := config.Port == 465 || config.SSLEnabled

	var conn net.Conn
	var err error
	if implicitTLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(smtpOperationTimeout)); err != nil {
		return err
	}

	client, err := smtp.NewClient(conn, config.Server)
	if err != nil {
		return err
	}
	defer client.Close()
	if !implicitTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsConfig); err != nil {
				return err
			}
		}
	}
	if err := client.Auth(auth); err != nil {
		return err
	}
	if err := client.Mail(config.From); err != nil {
		return err
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}
