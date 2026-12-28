// Package mail envia os e-mails do sistema por SMTP. É opcional: sem servidor
// configurado, tudo continua funcionando.
package mail

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

// timeout limita o envio inteiro, para um servidor travado não acumular
// conexões.
const timeout = 20 * time.Second

// Sender envia por um servidor SMTP.
type Sender struct {
	host     string
	port     string
	user     string
	password string
	from     *mail.Address
}

// New valida a configuração. O endereço é "servidor" ou "servidor:porta" (587
// quando a porta não vem), e o remetente, quando vazio, é o próprio usuário.
func New(address, user, password, from string) (*Sender, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		host, port = address, "587"
	}
	if host == "" {
		return nil, fmt.Errorf("servidor SMTP inválido: %q", address)
	}

	if from == "" {
		from = user
	}
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("remetente inválido %q: informe BATATA_SMTP_FROM", from)
	}

	return &Sender{host: host, port: port, user: user, password: password, from: sender}, nil
}

// Send entrega uma mensagem de texto simples.
func (s *Sender) Send(to, subject, body string) error {
	recipient, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("destinatário inválido: %w", err)
	}

	client, err := s.dial()
	if err != nil {
		return err
	}
	defer client.Close()

	if s.user != "" {
		// PlainAuth se recusa a mandar a senha por uma conexão sem criptografia.
		if err := client.Auth(smtp.PlainAuth("", s.user, s.password, s.host)); err != nil {
			return fmt.Errorf("autenticar no SMTP: %w", err)
		}
	}
	if err := client.Mail(s.from.Address); err != nil {
		return fmt.Errorf("remetente recusado: %w", err)
	}
	if err := client.Rcpt(recipient.Address); err != nil {
		return fmt.Errorf("destinatário recusado: %w", err)
	}

	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(message(s.from, recipient, subject, body, time.Now())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// dial conecta com TLS direto na porta 465 e com STARTTLS nas demais, quando o
// servidor oferece.
func (s *Sender) dial() (*smtp.Client, error) {
	address := net.JoinHostPort(s.host, s.port)
	tlsConfig := &tls.Config{ServerName: s.host}
	dialer := &net.Dialer{Timeout: timeout}

	var conn net.Conn
	var err error
	if s.port == "465" {
		conn, err = tls.DialWithDialer(dialer, "tcp", address, tlsConfig)
	} else {
		conn, err = dialer.Dial("tcp", address)
	}
	if err != nil {
		return nil, fmt.Errorf("conectar ao SMTP: %w", err)
	}
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		conn.Close()
		return nil, err
	}

	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("iniciar SMTP: %w", err)
	}
	// Sem isto, o cliente se apresenta como "localhost", que alguns servidores
	// recusam.
	if err := client.Hello(domainOf(s.from)); err != nil {
		client.Close()
		return nil, fmt.Errorf("iniciar SMTP: %w", err)
	}
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(tlsConfig); err != nil {
			client.Close()
			return nil, fmt.Errorf("iniciar TLS no SMTP: %w", err)
		}
	}
	return client, nil
}

func domainOf(address *mail.Address) string {
	return address.Address[strings.LastIndexByte(address.Address, '@')+1:]
}

// message monta a mensagem. O corpo vai em base64, o que preserva os acentos e
// evita linhas longas demais para o protocolo.
func message(from, to *mail.Address, subject, body string, now time.Time) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "From: %s\r\n", from)
	fmt.Fprintf(&buf, "To: %s\r\n", to)
	fmt.Fprintf(&buf, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&buf, "Date: %s\r\n", now.Format(time.RFC1123Z))
	// Sem identificador, a mensagem cai mais fácil no spam. O outro cabeçalho
	// evita respostas automáticas, como a de férias.
	fmt.Fprintf(&buf, "Message-ID: <%s@%s>\r\n", rand.Text(), domainOf(from))
	buf.WriteString("Auto-Submitted: auto-generated\r\n")
	buf.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")

	encoded := base64.StdEncoding.EncodeToString([]byte(body))
	for len(encoded) > 76 {
		buf.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	buf.WriteString(encoded + "\r\n")
	return buf.Bytes()
}
