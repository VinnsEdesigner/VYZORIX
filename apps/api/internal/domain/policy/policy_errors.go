package policy

import "errors"

// ErrValidation is returned when a policy key or value is refused.
var ErrValidation = errors.New("invalid policy")
