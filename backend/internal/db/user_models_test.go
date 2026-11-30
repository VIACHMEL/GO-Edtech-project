package db

import (
	"errors"
	"testing"
)

func TestNormalizeUserEmail(t *testing.T) {
	got, err := normalizeUserEmail("  STUDENT@Example.com ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "student@example.com" {
		t.Fatalf("got %q", got)
	}
}

func TestValidateNewUser(t *testing.T) {
	studentGrade := int16(11)
	input, err := validateNewUser(NewUser{
		Email: "STUDENT@example.com", PasswordHash: "hashed-not-real-password",
		Name: " Test ", Role: "student", Grade: &studentGrade,
	})
	if err != nil {
		t.Fatal(err)
	}
	if input.Email != "student@example.com" || input.Name != "Test" {
		t.Fatalf("normalization did not work: %+v", input)
	}
	_, err = validateNewUser(NewUser{Email: "teacher@example.com", PasswordHash: "hash", Name: "T", Role: "teacher", Grade: &studentGrade})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation, got %v", err)
	}
}

func TestNormalizeUsername(t *testing.T) {
	got, err := NormalizeUsername("  Alex.123  ")
	if err != nil || got != "alex.123" {
		t.Fatalf("normalized username = %q, error %v", got, err)
	}
	for _, value := range []string{"12", "a@example.org", "-start", "кириллица", "many many"} {
		if _, err := NormalizeUsername(value); !errors.Is(err, ErrValidation) {
			t.Errorf("username %q should fail validation", value)
		}
	}
}
