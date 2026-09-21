package i18n

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

//go:embed locales/*.json
var localesFS embed.FS

// DefaultLocale é usado quando o idioma pedido não existe ou uma chave não foi
// traduzida.
const DefaultLocale = "pt-BR"

// Supported lista os idiomas da interface, na ordem em que aparecem nas telas.
var Supported = []string{"pt-BR", "en"}

// Bundle guarda as mensagens de todos os idiomas, carregadas do binário.
type Bundle struct {
	messages map[string]map[string]string
}

func Load() (*Bundle, error) {
	b := &Bundle{messages: map[string]map[string]string{}}

	for _, locale := range Supported {
		data, err := localesFS.ReadFile("locales/" + locale + ".json")
		if err != nil {
			return nil, fmt.Errorf("ler traduções de %s: %w", locale, err)
		}
		var messages map[string]string
		if err := json.Unmarshal(data, &messages); err != nil {
			return nil, fmt.Errorf("interpretar traduções de %s: %w", locale, err)
		}
		b.messages[locale] = messages
	}

	return b, nil
}

// Printer traduz mensagens em um idioma específico.
type Printer struct {
	bundle *Bundle
	locale string
}

func (b *Bundle) For(locale string) *Printer {
	if _, ok := b.messages[locale]; !ok {
		locale = DefaultLocale
	}
	return &Printer{bundle: b, locale: locale}
}

func (p *Printer) Locale() string { return p.locale }

// T traduz a chave. Sem tradução no idioma atual, cai para o padrão e, em
// último caso, devolve a própria chave — que fica visível na tela e denuncia o
// que falta traduzir.
func (p *Printer) T(key string, args ...any) string {
	msg, ok := p.bundle.messages[p.locale][key]
	if !ok {
		msg, ok = p.bundle.messages[DefaultLocale][key]
	}
	if !ok {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(msg, args...)
	}
	return msg
}

type ctxKey int

const ctxPrinter ctxKey = 0

func WithPrinter(ctx context.Context, p *Printer) context.Context {
	return context.WithValue(ctx, ctxPrinter, p)
}

// FromContext devolve o tradutor da requisição. Nunca retorna nil, para que os
// templates não precisem checar.
func (b *Bundle) FromContext(ctx context.Context) *Printer {
	if p, ok := ctx.Value(ctxPrinter).(*Printer); ok && p != nil {
		return p
	}
	return b.For(DefaultLocale)
}

// Resolve escolhe o idioma na ordem: preferência do usuário, padrão da
// organização e, por fim, o cabeçalho Accept-Language do navegador.
func Resolve(userLocale, orgLocale string, r *http.Request) string {
	for _, candidate := range []string{userLocale, orgLocale} {
		if supported(candidate) {
			return candidate
		}
	}
	for _, candidate := range parseAcceptLanguage(r.Header.Get("Accept-Language")) {
		if supported(candidate) {
			return candidate
		}
	}
	return DefaultLocale
}

func supported(locale string) bool {
	for _, s := range Supported {
		if s == locale {
			return true
		}
	}
	return false
}

// parseAcceptLanguage extrai as tags do cabeçalho na ordem em que aparecem,
// mapeando variantes como "pt" ou "pt-PT" para "pt-BR".
func parseAcceptLanguage(header string) []string {
	if header == "" {
		return nil
	}

	var tags []string
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
		if tag == "" {
			continue
		}
		switch {
		case strings.EqualFold(tag, "pt") || strings.HasPrefix(strings.ToLower(tag), "pt-"):
			tags = append(tags, "pt-BR")
		case strings.EqualFold(tag, "en") || strings.HasPrefix(strings.ToLower(tag), "en-"):
			tags = append(tags, "en")
		default:
			tags = append(tags, tag)
		}
	}
	return tags
}
