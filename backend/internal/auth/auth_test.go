package auth

import "testing"

func TestHashPasswordVerify(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword("correct horse battery staple", hash) {
		t.Fatal("se esperaba que la contraseña correcta verificara")
	}
	if VerifyPassword("wrong password", hash) {
		t.Fatal("la contraseña incorrecta no debería verificar")
	}
}

func TestVerifyPasswordMalformed(t *testing.T) {
	if VerifyPassword("x", "not-a-hash") {
		t.Fatal("un hash malformado no debería verificar")
	}
}

func TestNewCSRFTokenIsRandom(t *testing.T) {
	a, err := NewCSRFToken()
	if err != nil {
		t.Fatalf("NewCSRFToken: %v", err)
	}
	b, err := NewCSRFToken()
	if err != nil {
		t.Fatalf("NewCSRFToken: %v", err)
	}
	if a == b {
		t.Fatal("los tokens CSRF no deberían ser deterministas")
	}
	if len(a) < 32 {
		t.Fatalf("token CSRF demasiado corto: %d", len(a))
	}
}
