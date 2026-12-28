package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/valteriversen/batata-tcms/internal/config"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/mail"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/store"
)

const usage = `Batata TCMS

Uso:
  batata                           Sobe o servidor
  batata reset-password            Lista as contas desta instalação
  batata reset-password <e-mail>   Gera uma senha temporária para a conta
  batata backup <arquivo>          Salva o banco e os anexos em um .tar.gz ("-" para a saída padrão)
  batata test-email <e-mail>       Envia uma mensagem de teste com o SMTP configurado
  batata version                   Mostra a versão

O banco usado é o de BATATA_DATA_DIR (padrão: ./data).
`

// runCommand executa um subcomando e devolve o código de saída do processo.
func runCommand(args []string, stdout, stderr io.Writer) int {
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, version)
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	case "reset-password":
		if len(args) > 2 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		email := ""
		if len(args) == 2 {
			email = args[1]
		}
		if err := resetPassword(context.Background(), config.Load(), email, stdout); err != nil {
			fmt.Fprintln(stderr, "erro:", err)
			return 1
		}
		return 0
	case "backup":
		if len(args) != 2 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		if err := backup(context.Background(), config.Load(), args[1], stdout); err != nil {
			fmt.Fprintln(stderr, "erro:", err)
			return 1
		}
		return 0
	case "test-email":
		if len(args) != 2 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		if err := testEmail(config.Load(), args[1]); err != nil {
			fmt.Fprintln(stderr, "erro:", err)
			return 1
		}
		fmt.Fprintf(stdout, "Mensagem enviada para %s. Confira se chegou, inclusive no spam.\n", args[1])
		return 0
	default:
		fmt.Fprintf(stderr, "comando desconhecido: %s\n\n%s", args[0], usage)
		return 2
	}
}

// resetPassword recupera o acesso de uma conta. Sem e-mail, lista as contas, já
// que quem perdeu a senha às vezes também não lembra com qual e-mail entrava.
func resetPassword(ctx context.Context, cfg config.Config, email string, out io.Writer) error {
	if err := requireDatabase(cfg); err != nil {
		return err
	}

	db, err := store.Open(cfg.DatabasePath())
	if err != nil {
		return err
	}
	defer db.Close()
	st := store.New(db)

	if email == "" {
		return listAccounts(ctx, st, out)
	}

	user, temp, err := service.New(st).RecoverAccess(ctx, email)
	if errors.Is(err, domain.ErrNotFound) {
		return fmt.Errorf("nenhuma conta com o e-mail %s; rode \"batata reset-password\" para ver a lista", email)
	}
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "Conta:            %s (%s)\n", user.Name, user.Email)
	fmt.Fprintf(out, "Senha temporária: %s\n", temp)
	fmt.Fprintln(out, "A troca é obrigatória no próximo login.")
	if !user.Active {
		fmt.Fprintln(out, "Atenção: a conta está desativada. O Root precisa reativá-la em Usuários.")
	}

	org, err := st.GetOrganization(ctx)
	if err != nil {
		return err
	}
	if cfg.SMTPHost != "" && (user.TwoFactor || org.RequireTwoFactor) {
		fmt.Fprintln(out, "Depois da senha, o sistema pede o código enviado por e-mail. Se a pessoa não")
		fmt.Fprintln(out, "recebe mais nesse endereço, suba o sistema sem BATATA_SMTP_HOST para trocá-lo:")
		fmt.Fprintln(out, "enquanto isso, só a senha é pedida.")
	}
	return nil
}

// testEmail envia uma mensagem com o SMTP do ambiente. Assim o erro do servidor
// aparece na hora de configurar, e não quando alguém espera pelo código.
func testEmail(cfg config.Config, to string) error {
	if cfg.SMTPHost == "" {
		return errors.New("o envio de e-mails está desligado; configure BATATA_SMTP_HOST")
	}
	mailer, err := mail.New(cfg.SMTPHost, cfg.SMTPUser, cfg.SMTPPassword, cfg.SMTPFrom)
	if err != nil {
		return err
	}
	return mailer.Send(to, "Teste do Batata TCMS", "O envio de e-mails do Batata TCMS está funcionando.\n")
}

func listAccounts(ctx context.Context, st *store.Store, out io.Writer) error {
	users, err := st.ListUsers(ctx)
	if err != nil {
		return err
	}
	if len(users) == 0 {
		fmt.Fprintln(out, "Nenhuma conta ainda: abra o sistema no navegador para fazer a configuração inicial.")
		return nil
	}

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "E-MAIL\tNOME\tTIPO")
	for _, u := range users {
		kind := "Usuário"
		if u.IsRoot {
			kind = "Root"
		}
		if !u.Active {
			kind += " (desativado)"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", u.Email, u.Name, kind)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintln(out, "\nPara redefinir: batata reset-password <e-mail>")
	return nil
}

// requireDatabase falha quando o banco não existe. Abrir criaria um novo, e
// isso só esconderia um BATATA_DATA_DIR errado.
func requireDatabase(cfg config.Config) error {
	_, err := os.Stat(cfg.DatabasePath())
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("nenhum banco em %s; confira BATATA_DATA_DIR", cfg.DatabasePath())
	}
	return err
}

// backup salva uma cópia dos dados com o servidor no ar. O destino "-" serve
// para tirar o arquivo de dentro do container.
func backup(ctx context.Context, cfg config.Config, target string, stdout io.Writer) error {
	if err := requireDatabase(cfg); err != nil {
		return err
	}
	if target == "-" {
		return store.Backup(ctx, cfg.DatabasePath(), cfg.AttachmentsDir(), stdout)
	}

	// O arquivo guarda senhas cifradas e dados do time: só o dono lê. O_EXCL
	// evita sobrescrever um backup anterior.
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	err = store.Backup(ctx, cfg.DatabasePath(), cfg.AttachmentsDir(), file)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(target)
		return err
	}
	fmt.Fprintln(stdout, "Backup salvo em", target)
	return nil
}
