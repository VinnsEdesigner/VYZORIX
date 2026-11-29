package webhook

import (
	"time"
)

// DefaultTimeout is the timeout every notification webhook client uses, so the three
// places that build one cannot disagree about it.
const DefaultTimeout = 10 * time.Second

// NewForConfig returns the client a deployment should use for outbound notification
// webhooks.
//
// It exists because the client was previously constructed in three separate places — the
// notification service, the alerting channel set, and the GraphQL path — and only one of
// them honoured the development opt-in. A second construction site is how a setting
// silently stops applying. Everything now asks this one function.
//
// It takes the flag rather than the whole config so a caller that holds a narrower config
// (the server's own) can use the same decision instead of building its own client.
//
// allowPrivate is only ever true outside production; the config guarantees that, so a
// production deployment always gets the guard that refuses http:// and private addresses.
func NewForConfig(allowPrivate bool) *Client {
	if allowPrivate {
		return NewDevClient(DefaultTimeout)
	}

	return NewClient(DefaultTimeout)
}
