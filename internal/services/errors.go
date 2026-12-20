package services

import "errors"

var (
	ErrEmailTaken         = errors.New("email already registered")
	// ErrPasswordTooLong: bcrypt reads only the first 72 bytes of a password.
	ErrPasswordTooLong    = errors.New("password must be at most 72 bytes")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrStorageExceeded    = errors.New("storage quota exceeded")
	ErrInvalidChecksum    = errors.New("checksum must be 64 hex characters (SHA-256)")
	// ErrUploadNotVerified means confirm found no uploaded bytes, or bytes
	// whose size or SHA-256 doesn't match the request.
	ErrUploadNotVerified = errors.New("upload missing or does not match its checksum")
	ErrInvalidCursor      = errors.New("invalid cursor")
	// ErrUnavailable means a dependency is down and the request can be retried.
	ErrUnavailable = errors.New("service temporarily unavailable, try again")
	// ErrEmailNotVerified means Google doesn't vouch for the profile's address.
	ErrEmailNotVerified = errors.New("google has not verified this email address")
	// ErrPasswordAccount means the address belongs to an account with a
	// password, which a Google login must not take over.
	ErrPasswordAccount = errors.New("this email uses a password, sign in with it instead")
)
