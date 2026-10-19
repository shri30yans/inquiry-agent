package invites

import "errors"

var (
	ErrNotFound      = errors.New("invites: not found")
	ErrInvalidInput  = errors.New("invites: invalid input")
	ErrNotMember     = errors.New("invites: not a member of this organization")
	ErrAlreadyMember = errors.New("invites: user is already a member")
	ErrUserDisabled  = errors.New("invites: user is disabled")
	ErrOrgInactive   = errors.New("invites: organization is not selectable")
)
