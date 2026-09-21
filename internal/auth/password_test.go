package auth

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("senha-secreta-123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	ok, err := VerifyPassword("senha-secreta-123", hash)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Fatal("a senha correta deveria ser aceita")
	}

	ok, err = VerifyPassword("senha-errada", hash)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if ok {
		t.Fatal("a senha errada não deveria ser aceita")
	}
}

func TestHashPasswordIsSalted(t *testing.T) {
	a, err := HashPassword("mesma-senha")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	b, err := HashPassword("mesma-senha")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if a == b {
		t.Fatal("hashes da mesma senha não podem ser iguais (salt aleatório)")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, encoded := range []string{"", "texto-qualquer", "$argon2id$v=19$m=1024$abc"} {
		if _, err := VerifyPassword("x", encoded); err == nil {
			t.Fatalf("hash inválido %q deveria retornar erro", encoded)
		}
	}
}

func TestGenerateTemporaryPassword(t *testing.T) {
	a, err := GenerateTemporaryPassword()
	if err != nil {
		t.Fatalf("GenerateTemporaryPassword: %v", err)
	}
	if len(a) != 12 {
		t.Fatalf("esperado 12 caracteres, obtido %d", len(a))
	}

	b, _ := GenerateTemporaryPassword()
	if a == b {
		t.Fatal("senhas temporárias não podem se repetir")
	}
}
