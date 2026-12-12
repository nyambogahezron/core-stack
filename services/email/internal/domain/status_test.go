package domain

import (
	"errors"
	"testing"
)

func TestEmailStatusTransitions(t *testing.T) {
	tests := []struct {
		from  EmailStatus
		to    EmailStatus
		allow bool
	}{
		{EmailStatusDraft, EmailStatusQueued, true},
		{EmailStatusDraft, EmailStatusCancelled, true},
		{EmailStatusQueued, EmailStatusProcessing, true},
		{EmailStatusQueued, EmailStatusCancelled, true},
		{EmailStatusProcessing, EmailStatusSent, true},
		{EmailStatusProcessing, EmailStatusFailed, true},
		{EmailStatusProcessing, EmailStatusRetryScheduled, true},
		{EmailStatusSent, EmailStatusDelivered, true},
		{EmailStatusSent, EmailStatusFailed, true},
		{EmailStatusRetryScheduled, EmailStatusProcessing, true},
		{EmailStatusRetryScheduled, EmailStatusCancelled, true},
		{EmailStatusQueued, EmailStatusDelivered, false},
		{EmailStatusSent, EmailStatusCancelled, false},
		{EmailStatusDelivered, EmailStatusFailed, false},
		{EmailStatusFailed, EmailStatusQueued, false},
		{EmailStatusCancelled, EmailStatusProcessing, false},
	}

	for _, test := range tests {
		email := Email{Status: test.from}
		err := email.TransitionTo(test.to)
		if test.allow {
			if err != nil {
				t.Errorf("%s -> %s returned %v", test.from, test.to, err)
			}
			if email.Status != test.to {
				t.Errorf("%s -> %s left status %s", test.from, test.to, email.Status)
			}
		} else {
			if !errors.Is(err, ErrInvalidEmailStatus) {
				t.Errorf("%s -> %s error = %v, want ErrInvalidEmailStatus", test.from, test.to, err)
			}
			if email.Status != test.from {
				t.Errorf("rejected %s -> %s mutated status to %s", test.from, test.to, email.Status)
			}
		}
	}
}
