package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	apiv1 "github.com/HesandaLiyanage/anchor/api/v1"
)

// Client is the public HTTP client for the Anchor /v1 API.
type Client struct {
	baseURL     string
	bearerToken string
	http        *http.Client
}

// New constructs a Client targeting baseURL with the given request timeout.
func New(baseURL string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: timeout},
	}
}

// WithBearerToken configures an Authorization: Bearer <token> header for all /v1 requests.
func (c *Client) WithBearerToken(token string) *Client {
	c.bearerToken = token
	return c
}

func (c *Client) applyAuth(req *http.Request) {
	if c.bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearerToken)
	}
}

// Healthz checks whether the Anchor API server is reachable and healthy.
func (c *Client) Healthz(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz status %d", resp.StatusCode)
	}
	return nil
}

// CreateRun enqueues a new agent run via POST /v1/runs.
func (c *Client) CreateRun(ctx context.Context, payload apiv1.CreateRunRequest) (apiv1.RunView, error) {
	return c.CreateRunWithIdempotencyKey(ctx, "", payload)
}

// CreateRunWithIdempotencyKey enqueues a run with an optional Idempotency-Key header.
func (c *Client) CreateRunWithIdempotencyKey(ctx context.Context, idempotencyKey string, payload apiv1.CreateRunRequest) (apiv1.RunView, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return apiv1.RunView{}, fmt.Errorf("marshal create run request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/runs", bytes.NewReader(body))
	if err != nil {
		return apiv1.RunView{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	c.applyAuth(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return apiv1.RunView{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusCreated {
		return apiv1.RunView{}, decodeAPIError(resp)
	}

	var out apiv1.RunView
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return apiv1.RunView{}, fmt.Errorf("decode run view: %w", err)
	}
	return out, nil
}

// GetRun retrieves a run by ID via GET /v1/runs/{id}.
func (c *Client) GetRun(ctx context.Context, runID string) (apiv1.RunView, error) {
	endpoint := c.baseURL + "/v1/runs/" + url.PathEscape(runID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return apiv1.RunView{}, err
	}
	c.applyAuth(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return apiv1.RunView{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return apiv1.RunView{}, decodeAPIError(resp)
	}

	var out apiv1.RunView
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return apiv1.RunView{}, fmt.Errorf("decode run view: %w", err)
	}
	return out, nil
}

// ListJournal retrieves all ordered journal entries for a run via GET /v1/runs/{id}/journal.
func (c *Client) ListJournal(ctx context.Context, runID string) ([]apiv1.JournalEntryView, error) {
	resp, err := c.ListJournalPage(ctx, runID, 0, 0)
	if err != nil {
		return nil, err
	}
	return resp.Entries, nil
}

// ListJournalPage retrieves a paginated slice of journal entries.
func (c *Client) ListJournalPage(ctx context.Context, runID string, afterSeq, limit int) (apiv1.JournalListResponse, error) {
	endpoint := c.baseURL + "/v1/runs/" + url.PathEscape(runID) + "/journal"
	q := url.Values{}
	if afterSeq > 0 {
		q.Set("after_seq", fmt.Sprintf("%d", afterSeq))
	}
	if limit > 0 {
		q.Set("limit", fmt.Sprintf("%d", limit))
	}
	if encoded := q.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return apiv1.JournalListResponse{}, err
	}
	c.applyAuth(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return apiv1.JournalListResponse{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return apiv1.JournalListResponse{}, decodeAPIError(resp)
	}

	var out apiv1.JournalListResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return apiv1.JournalListResponse{}, fmt.Errorf("decode journal response: %w", err)
	}
	return out, nil
}

// DeliverSignal sends an external signal/approval via POST /v1/runs/{id}/signals/{name}.
func (c *Client) DeliverSignal(ctx context.Context, runID, signalName string, payload json.RawMessage) error {
	body, err := json.Marshal(apiv1.DeliverSignalRequest{Payload: payload})
	if err != nil {
		return fmt.Errorf("marshal signal request: %w", err)
	}

	endpoint := c.baseURL + "/v1/runs/" + url.PathEscape(runID) + "/signals/" + url.PathEscape(signalName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	c.applyAuth(req)

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		return decodeAPIError(resp)
	}
	return nil
}

func decodeAPIError(resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var apiErr apiv1.ErrorResponse
	if err := json.Unmarshal(raw, &apiErr); err == nil && apiErr.Message != "" {
		return fmt.Errorf("api error (%d %s): %s", resp.StatusCode, apiErr.Code, apiErr.Message)
	}
	return fmt.Errorf("api status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
}
