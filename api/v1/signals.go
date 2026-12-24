package v1

import "encoding/json"

// DeliverSignalRequest is the wire payload for POST /v1/runs/{id}/signals/{name}.
type DeliverSignalRequest struct {
	Payload json.RawMessage `json:"payload"`
}
