// Package exitcode maps dbguardian errors to process exit codes.
package exitcode

import "errors"

const (
	OK       = 0
	Rejected = 1
	Usage    = 2
	Failed   = 3
)

// RejectedError means dbguardian refused what was asked: a query, a role or an authentication.
type RejectedError struct{ Reason error }

func (e RejectedError) Error() string { return "rejected: " + e.Reason.Error() }
func (e RejectedError) Unwrap() error { return e.Reason }

// FailedError is a Keychain, connection or database failure, not a mistake in the command.
type FailedError struct{ Err error }

func (e FailedError) Error() string { return e.Err.Error() }
func (e FailedError) Unwrap() error { return e.Err }

// Of returns the exit code for err. Any other error is a usage error.
func Of(err error) int {
	switch {
	case err == nil:
		return OK
	case isType[RejectedError](err):
		return Rejected
	case isType[FailedError](err):
		return Failed
	}
	return Usage
}

func isType[T error](err error) bool {
	_, ok := errors.AsType[T](err)
	return ok
}
