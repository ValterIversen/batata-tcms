package i18n

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// TestLocalesHaveSameKeys evita que uma tradução fique faltando ao adicionar
// uma chave nova em apenas um idioma.
func TestLocalesHaveSameKeys(t *testing.T) {
	keys := map[string]map[string]bool{}

	for _, locale := range Supported {
		data, err := localesFS.ReadFile("locales/" + locale + ".json")
		if err != nil {
			t.Fatalf("ler %s: %v", locale, err)
		}
		var messages map[string]string
		if err := json.Unmarshal(data, &messages); err != nil {
			t.Fatalf("interpretar %s: %v", locale, err)
		}
		keys[locale] = map[string]bool{}
		for key := range messages {
			keys[locale][key] = true
		}
	}

	base := Supported[0]
	for _, locale := range Supported[1:] {
		for key := range keys[base] {
			if !keys[locale][key] {
				t.Errorf("chave %q existe em %s mas falta em %s", key, base, locale)
			}
		}
		for key := range keys[locale] {
			if !keys[base][key] {
				t.Errorf("chave %q existe em %s mas falta em %s", key, locale, base)
			}
		}
	}
}

func TestTranslateFallsBackToKey(t *testing.T) {
	bundle, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	p := bundle.For("pt-BR")
	if got := p.T("login.submit"); got != "Entrar" {
		t.Errorf("esperado \"Entrar\", obtido %q", got)
	}
	if got := p.T("chave.inexistente"); got != "chave.inexistente" {
		t.Errorf("chave sem tradução deveria voltar como está, obtido %q", got)
	}
	if got := p.T("dashboard.welcome", "Valter"); got != "Olá, Valter" {
		t.Errorf("esperado \"Olá, Valter\", obtido %q", got)
	}
}

func TestUnknownLocaleFallsBackToDefault(t *testing.T) {
	bundle, _ := Load()
	if got := bundle.For("fr").Locale(); got != DefaultLocale {
		t.Errorf("esperado %q, obtido %q", DefaultLocale, got)
	}
}

func TestResolvePrefersUserOverOrgAndHeader(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Language", "en-US,en;q=0.9")

	if got := Resolve("en", "pt-BR", r); got != "en" {
		t.Errorf("a preferência do usuário deveria vencer, obtido %q", got)
	}
	if got := Resolve("", "en", r); got != "en" {
		t.Errorf("o padrão da organização deveria valer, obtido %q", got)
	}
	if got := Resolve("", "", r); got != "en" {
		t.Errorf("o cabeçalho do navegador deveria valer, obtido %q", got)
	}

	br := httptest.NewRequest("GET", "/", nil)
	br.Header.Set("Accept-Language", "pt-PT,pt;q=0.9")
	if got := Resolve("", "", br); got != "pt-BR" {
		t.Errorf("variantes de português caem em pt-BR, obtido %q", got)
	}

	none := httptest.NewRequest("GET", "/", nil)
	if got := Resolve("", "", none); got != DefaultLocale {
		t.Errorf("sem informação, usa o padrão, obtido %q", got)
	}
}
