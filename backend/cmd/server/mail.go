package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type resetMailer struct {
	host, address, username, password string
	from                              *mail.Address
	baseURL                           *url.URL
	implicitTLS                       bool
	tlsConfig                         *tls.Config
}

func loadResetMailer() *resetMailer {
	if !strings.EqualFold(os.Getenv("PASSWORD_RECOVERY_ENABLED"), "true") {
		return nil
	}
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	if host == "" {
		return nil
	}
	port := os.Getenv("SMTP_PORT")
	if port == "" {
		port = "587"
	}
	number, portErr := strconv.Atoi(port)
	from, fromErr := mail.ParseAddress(os.Getenv("SMTP_FROM"))
	base, urlErr := url.Parse(os.Getenv("PASSWORD_RESET_BASE_URL"))
	username, password := os.Getenv("SMTP_USERNAME"), os.Getenv("SMTP_PASSWORD")
	if portErr != nil || number < 1 || number > 65535 || fromErr != nil || urlErr != nil ||
		strings.ContainsAny(host, "\r\n") || ((username == "") != (password == "")) {
		log.Print("Восстановление по email отключено: проверьте настройки SMTP и адрес страницы восстановления")
		return nil
	}
	local := base.Hostname() == "localhost" || net.ParseIP(base.Hostname()).IsLoopback()
	secureURL := base.Scheme == "https" || (base.Scheme == "http" && local)
	if !secureURL || base.Hostname() == "" || base.User != nil || base.Fragment != "" {
		log.Print("Восстановление по email отключено: проверьте настройки SMTP и адрес страницы восстановления")
		return nil
	}
	return &resetMailer{
		host: host, address: net.JoinHostPort(host, port), from: from, baseURL: base,
		username: username, password: password, implicitTLS: port == "465",
		tlsConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
	}
}

func (m *resetMailer) send(ctx context.Context, email, token string) error {
	connection, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", m.address)
	if err != nil {
		return err
	}
	defer connection.Close()
	connection.SetDeadline(time.Now().Add(15 * time.Second))
	if m.implicitTLS {
		secured := tls.Client(connection, m.tlsConfig)
		if err := secured.HandshakeContext(ctx); err != nil {
			return err
		}
		connection = secured
	}
	client, err := smtp.NewClient(connection, m.host)
	if err != nil {
		return err
	}
	defer client.Close()
	if !m.implicitTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("SMTP требует STARTTLS")
		}
		if err := client.StartTLS(m.tlsConfig); err != nil {
			return err
		}
	}
	if m.username != "" {
		if err := client.Auth(smtp.PlainAuth("", m.username, m.password, m.host)); err != nil {
			return err
		}
	}
	if err := client.Mail(m.from.Address); err != nil {
		return err
	}
	if err := client.Rcpt(email); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	link := *m.baseURL
	link.Fragment = "token=" + token
	message := "From: " + m.from.String() + "\r\nTo: " + email + "\r\n" +
		"Subject: " + mime.BEncoding.Encode("UTF-8", "GO EdTech — восстановление пароля") + "\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" +
		"Для восстановления пароля откройте ссылку:\r\n" + link.String() + "\r\n\r\n" +
		"Ссылка действует 30 минут. Если вы не запрашивали восстановление, проигнорируйте письмо.\r\n"
	if _, err := writer.Write([]byte(message)); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	// После принятия DATA письмо отправлено; ошибка QUIT не отменяет доставку.
	_ = client.Quit()
	return nil
}
