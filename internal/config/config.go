package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config reúne as configurações da instalação, todas vindas de variáveis de
// ambiente com o prefixo BATATA_.
type Config struct {
	Port         string
	DataDir      string
	BaseURL      string
	SessionTTL   time.Duration
	SecureCookie bool

	// E-mail é opcional; serve para recuperar a senha e para a confirmação em duas
	// etapas.
	SMTPHost     string
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
}

// Load lê o ambiente aplicando valores padrão que funcionam sem configuração
// nenhuma, para que `docker compose up -d` baste.
func Load() Config {
	cfg := Config{
		Port:       env("BATATA_PORT", "8080"),
		DataDir:    env("BATATA_DATA_DIR", "./data"),
		BaseURL:    strings.TrimSuffix(env("BATATA_URL", ""), "/"),
		SessionTTL: envDuration("BATATA_SESSION_TTL", 7*24*time.Hour),

		SMTPHost:     env("BATATA_SMTP_HOST", ""),
		SMTPUser:     env("BATATA_SMTP_USER", ""),
		SMTPPassword: os.Getenv("BATATA_SMTP_PASSWORD"),
		SMTPFrom:     env("BATATA_SMTP_FROM", ""),
	}
	// Cookies só recebem a marca Secure quando o site é servido por HTTPS,
	// senão o login quebraria em instalações locais via http://.
	cfg.SecureCookie = envBool("BATATA_SECURE_COOKIE", strings.HasPrefix(cfg.BaseURL, "https://"))
	return cfg
}

// DatabasePath é o arquivo SQLite dentro do diretório de dados.
func (c Config) DatabasePath() string {
	return filepath.Join(c.DataDir, "batata.db")
}

// AttachmentsDir guarda os anexos de execuções e bugs.
func (c Config) AttachmentsDir() string {
	return filepath.Join(c.DataDir, "attachments")
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}
