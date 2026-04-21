package auth

import (
	"testing"
	"time"
	"github.com/google/uuid"
)
func TestMakeAndValidateJWT(t *testing.T) {
	userID := uuid.New()
	secret := "testsecret"

	// Token válido
	token, err := MakeJWT(userID, secret, time.Hour)
	if err != nil {
		t.Fatalf("Could not create JWT: %v", err)
	}
	parsedID, err := ValidateJWT(token, secret)
	if err != nil {
		t.Fatalf("Could not validate JWT: %v", err)
	}
	if parsedID != userID {
		t.Errorf("Expected %v, got %v", userID, parsedID)
	}

	// Token expirado
	expiredToken, err := MakeJWT(userID, secret, -time.Hour)
	if err != nil {
		t.Fatalf("Could not create expired JWT: %v", err)
	}
	_, err = ValidateJWT(expiredToken, secret)
	if err == nil {
		t.Error("Expected error for expired token, got nil")
	}

	// Secret incorrecto
	_, err = ValidateJWT(token, "wrongsecret")
	if err == nil {
		t.Error("Expected error for wrong secret, got nil")
	}
}