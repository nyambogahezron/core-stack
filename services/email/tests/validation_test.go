package tests

import (
	"testing"
	"time"

	"github.com/nyambogahezron/core-stack/services/email/internal/validation"
)

func TestValidationHelpersRejectUnsafeAddressesAndTrailingJSON(t *testing.T) {
	if validation.Address("Display Name <person@example.test>") {
		t.Fatal("address parser accepted a display-name form instead of a bare mailbox")
	}
	if !validation.Address("person@example.test") {
		t.Fatal("address parser rejected a valid bare mailbox")
	}
	if _, err := validation.CanonicalJSON([]byte(`{"a":1} {"b":2}`), false); err == nil {
		t.Fatal("canonical JSON accepted a trailing value")
	}
	got, err := validation.CanonicalJSON([]byte(`{"b":2,"a":1}`), false)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"a":1,"b":2}` {
		t.Fatalf("canonical JSON = %s", got)
	}
}

func TestValidateListEmailFilters(t *testing.T) {
	validFrom := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
	validTo := validFrom.Add(time.Hour)
	recipient := "person@example.test"
	if err := validation.ValidateListEmailFilters(&validFrom, &validTo, &recipient, 10, 0, 100); err != nil {
		t.Fatalf("valid filters rejected: %v", err)
	}
	if err := validation.ValidateListEmailFilters(&validTo, &validFrom, nil, 10, 0, 100); err == nil {
		t.Fatal("reversed date range was accepted")
	}
	if err := validation.ValidateListEmailFilters(nil, nil, nil, 101, 0, 100); err == nil {
		t.Fatal("limit above maximum was accepted")
	}
}

func TestValidateTemplateRequestRejectsInvalidInput(t *testing.T) {
	if err := validation.ValidateTemplateRequest(" welcome ", nil); err == nil {
		t.Fatal("untrimmed template key was accepted")
	}
	if err := validation.ValidateTemplateRequest("welcome", map[string]any{"invalid": make(chan int)}); err == nil {
		t.Fatal("non-JSON template variable was accepted")
	}
}
