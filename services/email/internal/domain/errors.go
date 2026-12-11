package domain

import "errors"

var (
	ErrNotFound            = errors.New("record not found")
	ErrConflict            = errors.New("record conflict")
	ErrInvalidData         = errors.New("invalid persistence data")
	ErrInvalidArgument     = errors.New("invalid repository argument")
	ErrPersistence         = errors.New("persistence failure")
	ErrTransactionRequired = errors.New("operation requires a transaction")
)
