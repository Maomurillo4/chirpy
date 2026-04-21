package main

import (
	"testing"

	"github.com/Maomurillo4/chirpy/internal/auth"
)

func TestHash(t *testing.T) {
	passw, err := auth.HashPassword("mirai19")
	if err != nil {
		t.Fatal("Cannot hash password", err)
	}
	result, err := auth.CheckPasswordHash("mirai19", passw)
	if err != nil {
		t.Error("Password should match but didn't")
	}
	if !result {
		t.Error("Expected true but got false")
	}
}