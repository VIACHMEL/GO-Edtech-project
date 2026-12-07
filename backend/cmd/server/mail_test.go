package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/mail"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type smtpFixture struct {
	mailer   *resetMailer
	messages chan string
	fail     atomic.Bool
}

// Local SMTP with a certificate trusted only by this test's mailer.
func testSMTP(t *testing.T, mode string) *smtpFixture {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots.AddCert(parsed)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	base, _ := url.Parse("https://school.example.invalid/reset-password/")
	f := &smtpFixture{messages: make(chan string, 8), mailer: &resetMailer{
		host: "127.0.0.1", address: listener.Addr().String(), from: &mail.Address{Address: "teacher@example.invalid"},
		baseURL: base, implicitTLS: mode == "tls",
		tlsConfig: &tls.Config{RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12},
	}}
	serverTLS := &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	var workers sync.WaitGroup
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(3 * time.Second))
				secure := mode == "tls"
				if secure {
					conn = tls.Server(conn, serverTLS)
				}
				reader := textproto.NewReader(bufio.NewReader(conn))
				writer := textproto.NewWriter(bufio.NewWriter(conn))
				writer.PrintfLine("220 localhost test SMTP")
				for {
					line, err := reader.ReadLine()
					if err != nil {
						return
					}
					switch {
					case strings.HasPrefix(line, "EHLO"):
						writer.PrintfLine("250-localhost")
						if mode == "starttls" && !secure {
							writer.PrintfLine("250 STARTTLS")
						} else {
							writer.PrintfLine("250 OK")
						}
					case line == "STARTTLS" && mode == "starttls" && !secure:
						writer.PrintfLine("220 Ready for TLS")
						conn = tls.Server(conn, serverTLS)
						reader = textproto.NewReader(bufio.NewReader(conn))
						writer = textproto.NewWriter(bufio.NewWriter(conn))
						secure = true
					case strings.HasPrefix(line, "MAIL FROM:"), strings.HasPrefix(line, "RCPT TO:"):
						writer.PrintfLine("250 OK")
					case line == "DATA":
						if f.fail.Load() || !secure {
							writer.PrintfLine("451 Delivery refused")
							continue
						}
						writer.PrintfLine("354 Send message")
						data, err := reader.ReadDotBytes()
						if err != nil {
							return
						}
						f.messages <- string(data)
						writer.PrintfLine("250 Accepted")
					case line == "QUIT":
						writer.PrintfLine("221 Bye")
						return
					default:
						writer.PrintfLine("500 Unsupported command")
					}
				}
			}()
		}
	}()
	t.Cleanup(func() { listener.Close(); <-closed; workers.Wait() })
	return f
}

func TestResetMailerRequiresEncryptedDelivery(t *testing.T) {
	for _, mode := range []string{"starttls", "tls", "plain"} {
		t.Run(mode, func(t *testing.T) {
			server := testSMTP(t, mode)
			err := server.mailer.send(context.Background(), "student@example.invalid", strings.Repeat("a", 64))
			if mode == "plain" {
				if err == nil || len(server.messages) != 0 {
					t.Fatal("unencrypted SMTP delivery was accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case message := <-server.messages:
				if !strings.Contains(message, "/reset-password/#token="+strings.Repeat("a", 64)) {
					t.Fatal("missing reset link")
				}
			default:
				t.Fatal("missing SMTP message")
			}
		})
	}
}
