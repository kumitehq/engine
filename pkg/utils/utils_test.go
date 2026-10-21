package utils

import (
	"testing"
)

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
