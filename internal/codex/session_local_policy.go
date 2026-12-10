package codex

import "errors"

var (
	ErrLocalSessionsDisabled         = errors.New("Local sessions are not allowed on this device.")
	ErrLocalSessionPolicyUnavailable = errors.New("Could not verify Codex local-session policy. Try again.")
)

// LocalSessionPolicyError returns a fixed, displayable no-write error, if any.
func LocalSessionPolicyError(err error) error {
	for _, known := range [...]error{ErrLocalSessionsDisabled, ErrLocalSessionPolicyUnavailable} {
		if errors.Is(err, known) {
			return known
		}
	}
	return nil
}
