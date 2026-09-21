package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ValidationError lista os campos inválidos de um formulário. A chave é o nome
// do campo e o valor é a chave de tradução da mensagem.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for field, msg := range e.Fields {
		parts = append(parts, fmt.Sprintf("%s: %s", field, msg))
	}
	return "validação falhou — " + strings.Join(parts, ", ")
}

func (e *ValidationError) Add(field, msgKey string) {
	if e.Fields == nil {
		e.Fields = map[string]string{}
	}
	if _, exists := e.Fields[field]; !exists {
		e.Fields[field] = msgKey
	}
}

func (e *ValidationError) Any() bool { return len(e.Fields) > 0 }

// OrNil devolve nil quando não há erro, para poder ser retornado direto.
func (e *ValidationError) OrNil() error {
	if e.Any() {
		return e
	}
	return nil
}

var (
	ErrNotFound     = errors.New("registro não encontrado")
	ErrConflict     = errors.New("registro já existe")
	ErrUnauthorized = errors.New("não autenticado")
	ErrForbidden    = errors.New("sem permissão")
)

var (
	emailRe      = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	projectKeyRe = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)
	hexColorRe   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// MinPasswordLength é o tamanho mínimo aceito para uma senha.
const MinPasswordLength = 8

func ValidEmail(s string) bool { return emailRe.MatchString(strings.TrimSpace(s)) }

// ValidProjectKey aceita de 2 a 10 caracteres maiúsculos, começando por letra
// (ex.: APP, PORTAL2).
func ValidProjectKey(s string) bool { return projectKeyRe.MatchString(s) }

func ValidHexColor(s string) bool { return hexColorRe.MatchString(s) }

func ValidPassword(s string) bool { return utf8.RuneCountInString(s) >= MinPasswordLength }

// ValidLocale restringe aos idiomas suportados pela interface.
func ValidLocale(s string) bool { return s == "pt-BR" || s == "en" }

// ValidTheme aceita os temas da interface.
func ValidTheme(s string) bool { return s == "system" || s == "light" || s == "dark" }
