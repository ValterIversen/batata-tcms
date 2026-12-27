package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/valteriversen/batata-tcms/internal/api"
	"github.com/valteriversen/batata-tcms/internal/assets"
	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/config"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/i18n"
	"github.com/valteriversen/batata-tcms/internal/mail"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/store"
	"github.com/valteriversen/batata-tcms/internal/web"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

// version é preenchida no build, a partir da tag.
var version = "dev"

func main() {
	// Com argumentos, o binário vira ferramenta de linha de comando; sem nenhum,
	// sobe o servidor.
	if len(os.Args) > 1 {
		os.Exit(runCommand(os.Args[1:], os.Stdout, os.Stderr))
	}

	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	if err := run(log); err != nil {
		log.Error("encerrando por erro", "erro", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg := config.Load()

	db, err := store.Open(cfg.DatabasePath())
	if err != nil {
		return err
	}
	defer db.Close()

	st := store.New(db)

	attachments, err := files.New(cfg.AttachmentsDir())
	if err != nil {
		return err
	}

	svc := service.New(st).WithFiles(attachments)

	bundle, err := i18n.Load()
	if err != nil {
		return err
	}

	staticFS, err := assets.FS()
	if err != nil {
		return err
	}
	view.AssetVersion = assets.Version()

	// O cliente dos webhooks tem tempo limite próprio: um destino lento não
	// pode segurar a aplicação.
	svc = svc.WithWebhooks(&http.Client{Timeout: 15 * time.Second}, log).
		WithMessages(bundle, cfg.BaseURL)

	if cfg.SMTPHost != "" {
		mailer, err := mail.New(cfg.SMTPHost, cfg.SMTPUser, cfg.SMTPPassword, cfg.SMTPFrom)
		if err != nil {
			return err
		}
		svc = svc.WithMailer(mailer)
		if cfg.BaseURL == "" {
			log.Warn("SMTP configurado sem BATATA_URL: a recuperação de senha por e-mail fica desligada")
		}
	} else if inUse, err := st.TwoFactorInUse(context.Background()); err != nil {
		return err
	} else if inUse {
		log.Warn("sem BATATA_SMTP_HOST, a confirmação em duas etapas fica suspensa: só a senha é pedida")
	}

	sessions := auth.NewManager(st, cfg.SessionTTL, cfg.SecureCookie)
	server := web.NewServer(svc, bundle, sessions, staticFS, log, cfg).
		WithAPI(api.New(svc, log).Routes())

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		// Um vídeo de 25 MB em uma internet lenta leva alguns minutos.
		ReadTimeout:  5 * time.Minute,
		WriteTimeout: 5 * time.Minute,
		IdleTimeout:  2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go cleanupLoop(ctx, st, log)

	errs := make(chan error, 1)
	go func() {
		log.Info("batata tcms no ar",
			"versao", version,
			"porta", cfg.Port,
			"banco", cfg.DatabasePath(),
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		log.Info("encerrando o servidor")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	return httpServer.Shutdown(shutdownCtx)
}

// cleanupLoop remove sessões expiradas e tentativas de login antigas, para que
// as tabelas não cresçam sem limite.
func cleanupLoop(ctx context.Context, st *store.Store, log *slog.Logger) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	cleanup := func() {
		now := time.Now().UTC()
		if err := st.DeleteExpiredSessions(ctx, now); err != nil {
			log.Warn("falha ao limpar sessões", "erro", err)
		}
		if err := st.DeleteOldLoginAttempts(ctx, now.Add(-24*time.Hour)); err != nil {
			log.Warn("falha ao limpar tentativas de login", "erro", err)
		}
		if err := st.DeleteExpiredPasswordResets(ctx, now); err != nil {
			log.Warn("falha ao limpar pedidos de recuperação de senha", "erro", err)
		}
		// Uma hora cobre a validade do código e a contagem dos envios recentes.
		if err := st.DeleteOldLoginCodes(ctx, now.Add(-time.Hour)); err != nil {
			log.Warn("falha ao limpar códigos de entrada", "erro", err)
		}
	}

	cleanup()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cleanup()
		}
	}
}
