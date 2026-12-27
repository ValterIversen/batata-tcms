package mail

import (
	"bufio"
	"encoding/base64"
	"io"
	"net"
	"net/mail"
	"strings"
	"testing"
)

// TestSend fala com um servidor SMTP de mentira e confere a mensagem entregue.
func TestSend(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	delivered := make(chan string, 1)
	greeting := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		reply := func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }

		reply("220 pronto")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO"):
				greeting <- strings.TrimSpace(line)
				reply("250 ok")
			case strings.HasPrefix(line, "DATA"):
				reply("354 pode mandar")
				var data strings.Builder
				for {
					line, err := reader.ReadString('\n')
					if err != nil || line == ".\r\n" {
						break
					}
					data.WriteString(line)
				}
				delivered <- data.String()
				reply("250 ok")
			case strings.HasPrefix(line, "QUIT"):
				reply("221 tchau")
				return
			default:
				reply("250 ok")
			}
		}
	}()

	sender, err := New(listener.Addr().String(), "", "", "Batata TCMS <tcms@exemplo.com>")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	body := "Olá, João.\n" + strings.Repeat("linha comprida ", 20)
	if err := sender.Send("joao@exemplo.com", "Recuperação de senha", body); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if got := <-greeting; got != "EHLO exemplo.com" {
		t.Errorf("apresentação inesperada: %q", got)
	}
	message, err := mail.ReadMessage(strings.NewReader(<-delivered))
	if err != nil {
		t.Fatalf("mensagem inválida: %v", err)
	}
	if got := message.Header.Get("To"); got != "<joao@exemplo.com>" {
		t.Errorf("destinatário inesperado: %q", got)
	}
	if got := message.Header.Get("Message-Id"); !strings.HasSuffix(got, "@exemplo.com>") {
		t.Errorf("identificador inesperado: %q", got)
	}
	decoded, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, message.Body))
	if err != nil || string(decoded) != body {
		t.Errorf("corpo inesperado (%v): %q", err, decoded)
	}
}

func TestNewRejectsBadConfig(t *testing.T) {
	if _, err := New("smtp.exemplo.com", "apikey", "x", ""); err == nil {
		t.Error("sem remetente válido, deveria falhar na subida")
	}
	if _, err := New("smtp.exemplo.com", "tcms@exemplo.com", "x", ""); err != nil {
		t.Errorf("o usuário serve de remetente: %v", err)
	}
}
