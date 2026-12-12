package domain

func (s EmailStatus) IsValid() bool {
	switch s {
	case EmailStatusDraft,
		EmailStatusQueued,
		EmailStatusProcessing,
		EmailStatusSent,
		EmailStatusDelivered,
		EmailStatusFailed,
		EmailStatusRetryScheduled,
		EmailStatusCancelled:
		return true
	default:
		return false
	}
}

func (email Email) CanTransitionTo(next EmailStatus) bool {
	switch email.Status {
	case EmailStatusDraft:
		return next == EmailStatusQueued || next == EmailStatusCancelled
	case EmailStatusQueued:
		return next == EmailStatusProcessing || next == EmailStatusCancelled
	case EmailStatusProcessing:
		return next == EmailStatusSent ||
			next == EmailStatusFailed ||
			next == EmailStatusRetryScheduled
	case EmailStatusSent:
		return next == EmailStatusDelivered || next == EmailStatusFailed
	case EmailStatusRetryScheduled:
		return next == EmailStatusProcessing || next == EmailStatusCancelled
	default:
		return false
	}
}

func (email *Email) TransitionTo(next EmailStatus) error {
	if email == nil || !email.CanTransitionTo(next) {
		return ErrInvalidEmailStatus
	}
	email.Status = next
	return nil
}
