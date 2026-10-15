package utils

import (
	"testing"
)

func TestEnv(t *testing.T) {
	// Test fallback
	if got := Env("NON_EXISTENT_VAR_123", "fallback"); got != "fallback" {
		t.Errorf("Env() = %q, want %q", got, "fallback")
	}

	// We can't easily set env vars in a way that doesn't affect other tests,
	// but for a simple utility, this is sufficient.
}

func TestSecret(t *testing.T) {
	s1 := Secret()
	s2 := Secret()

	if len(s1) == 0 {
		t.Error("Secret() returned empty string")
	}
	if s1 == s2 {
		t.Error("Secret() returned identical secrets")
	}
}

func TestToken(t *testing.T) {
	t.Run("NewToken", func(t *testing.T) {
		token := NewToken()
		if !ValidToken(token) {
			t.Errorf("NewToken() generated invalid token: %q", token)
		}
	})

	t.Run("ValidToken", func(t *testing.T) {
		tests := []struct {
			token    string
			expected bool
		}{
			{"1234567890abcdef", true},
			{"abc", false},
			{"zzzzzzzzzzzzzzzz", false},
			{"", false},
		}

		for _, tt := range tests {
			if got := ValidToken(tt.token); got != tt.expected {
				t.Errorf("ValidToken(%q) = %v, want %v", tt.token, got, tt.expected)
			}
		}
	})
}

func TestSealer(t *testing.T) {
	secret := []byte("test-secret")
	sealer := NewSealer(secret)

	val := "linux-1"
	sealed := sealer.Seal(val)

	if sealed == val {
		t.Error("Seal() returned unsealed value")
	}

	unsealed, ok := sealer.Unseal(sealed)
	if !ok {
		t.Errorf("Unseal() failed to unseal valid value: %q", sealed)
	}
	if unsealed != val {
		t.Errorf("Unseal() = %q, want %q", unsealed, val)
	}

	t.Run("TamperDetection", func(t *testing.T) {
		tampered := sealed + "a"
		if _, ok := sealer.Unseal(tampered); ok {
			t.Error("Unseal() accepted tampered value")
		}
	})

	t.Run("InvalidFormat", func(t *testing.T) {
		if _, ok := sealer.Unseal("no-dot-here"); ok {
			t.Error("Unseal() accepted value without separator")
		}
	})
}
