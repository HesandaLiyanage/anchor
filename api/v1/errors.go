package v1

// ErrorResponse is the stable wire error envelope returned by the Anchor HTTP API.
type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
