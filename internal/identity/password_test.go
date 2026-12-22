package identity

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("Correct-Horse-1")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !strings.HasPrefix(hash, "argon2id$") {
		t.Fatalf("unexpected hash prefix: %s", hash)
	}
	if ok, err := VerifyPassword("Correct-Horse-1", hash); err != nil || !ok {
		t.Fatalf("expected verify ok, got ok=%v err=%v", ok, err)
	}
	if ok, _ := VerifyPassword("wrong-password", hash); ok {
		t.Fatalf("wrong password must not verify")
	}
	if _, err := VerifyPassword("x", "not-a-hash"); err == nil {
		t.Fatalf("malformed hash should error")
	}
}

func TestNormIdentityType(t *testing.T) {
	cases := map[string]string{
		"staff": "staff", "教师": "staff", "本科生": "undergrad", "研究生": "postgrad", "": "", "unknown": "",
	}
	for in, want := range cases {
		if got := normIdentityType(in); got != want {
			t.Errorf("normIdentityType(%q)=%q want %q", in, got, want)
		}
	}
}
