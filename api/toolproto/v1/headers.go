package toolproto

// Wire headers exchanged between Anchor's tool adapter and external tool servers.
const (
	HeaderIdempotencyKey = "Idempotency-Key"
	HeaderFencingToken   = "X-Anchor-Fencing-Token"
	HeaderRunID          = "X-Anchor-Run-ID"
	HeaderStepName       = "X-Anchor-Step-Name"
	HeaderToolMode       = "X-Anchor-Tool-Mode"
)
