package accounts

import "errors"

var (
	ErrNotFound             = errors.New("accounts: not found")
	ErrInvalidInput         = errors.New("accounts: invalid input")
	ErrDuplicateEmail       = errors.New("accounts: email already registered")
	ErrDuplicateAuthSubject = errors.New("accounts: external identity already registered")
	ErrDuplicateSlug        = errors.New("accounts: organization slug already taken")
	ErrAlreadyMember        = errors.New("accounts: user is already a member")
	ErrNotMember            = errors.New("accounts: not a member of this organization")
	ErrLastOwner            = errors.New("accounts: organization must keep an owner")
	ErrNoOwner              = errors.New("accounts: organization has no owner")
	ErrOrgInactive          = errors.New("accounts: organization is not active")
)
