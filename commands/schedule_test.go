package commands

import (
	"errors"
	"testing"
)

func TestRequireEncryptedProductionBackups(t *testing.T) {
	if err := RequireEncryptedProductionBackups("production", ""); !errors.Is(err, ErrUnencryptedProductionBackups) {
		t.Fatalf("expected ErrUnencryptedProductionBackups, got %v", err)
	}
	if err := RequireEncryptedProductionBackups("production", "   "); !errors.Is(err, ErrUnencryptedProductionBackups) {
		t.Fatalf("expected ErrUnencryptedProductionBackups for whitespace, got %v", err)
	}
	if err := RequireEncryptedProductionBackups("production", "strong-secret"); err != nil {
		t.Fatalf("unexpected error for configured password: %v", err)
	}
	if err := RequireEncryptedProductionBackups("local", ""); err != nil {
		t.Fatalf("unexpected error for non-production env: %v", err)
	}
}
