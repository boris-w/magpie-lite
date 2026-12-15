package gateway

import (
	"net/http"
)

// codexResetSaid is in what a ChatGPT account's reply says once
// codexDropped has read it as that 503 to a request this large: what the
// accounts loop tells it by, through its own error shape, to ask again
// without resting anybody.
const codexResetSaid = "This usually passes, so magpie asked again without resting the account."

// codexReset says a failure is a large request's reset codexDropped read:
// no account's fault, and asked again.
func codexReset(status int, body []byte) bool {
	return status == http.StatusServiceUnavailable && bodyHas(body, codexResetSaid)
}
