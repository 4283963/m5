package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sync"
	"time"
)

type RPCClient struct {
	endpoints    []string
	currentIdx   int
	mu           sync.RWMutex
	httpClient   *http.Client
	maxRetries   int
	baseDelay    time.Duration
	maxDelay     time.Duration
	failCount    map[string]int
	failThreshold int
	coolDownTime time.Duration
}

type RPCRequest struct {
	JSONRPC string        `json:"jsonrpc"`
	Method  string        `json:"method"`
	Params  []interface{} `json:"params"`
	ID      int           `json:"id"`
}

type RPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error,omitempty"`
	ID      int             `json:"id"`
}

type RPCError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

type GraphQLRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables,omitempty"`
}

type GraphQLResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []GraphQLError  `json:"errors,omitempty"`
}

type GraphQLError struct {
	Message   string        `json:"message"`
	Locations []GraphQLLocation `json:"locations,omitempty"`
}

type GraphQLLocation struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

func NewRPCClient(endpoints []string) *RPCClient {
	if len(endpoints) == 0 {
		endpoints = []string{
			"https://eth.llamarpc.com",
			"https://ethereum-rpc.publicnode.com",
			"https://rpc.ankr.com/eth",
		}
	}

	return &RPCClient{
		endpoints:     endpoints,
		currentIdx:    0,
		httpClient:    &http.Client{Timeout: 15 * time.Second},
		maxRetries:    5,
		baseDelay:     500 * time.Millisecond,
		maxDelay:      30 * time.Second,
		failCount:     make(map[string]int),
		failThreshold: 3,
		coolDownTime:  60 * time.Second,
	}
}

func (c *RPCClient) CallRPC(ctx context.Context, method string, params []interface{}) (json.RawMessage, error) {
	var lastErr error

	for attempt := 0; attempt < c.maxRetries; attempt++ {
		endpoint := c.getCurrentEndpoint()

		if c.isEndpointCoolingDown(endpoint) {
			c.rotateEndpoint()
			continue
		}

		reqBody := RPCRequest{
			JSONRPC: "2.0",
			Method:  method,
			Params:  params,
			ID:      1,
		}

		result, err := c.doPost(ctx, endpoint, reqBody)
		if err == nil {
			c.resetEndpointFailures(endpoint)
			return result, nil
		}

		lastErr = err
		c.recordEndpointFailure(endpoint)

		if isRateLimitError(err) {
			c.rotateEndpoint()
			delay := c.getBackoffDelay(attempt)
			time.Sleep(delay)
			continue
		}

		if isRetryableError(err) {
			delay := c.getBackoffDelay(attempt)
			time.Sleep(delay)
			continue
		}

		return nil, fmt.Errorf("RPC call failed: %w", err)
	}

	c.rotateEndpoint()
	return nil, fmt.Errorf("RPC call failed after %d retries: %w", c.maxRetries, lastErr)
}

func (c *RPCClient) CallGraphQL(ctx context.Context, endpoint string, query string, variables map[string]interface{}) (json.RawMessage, error) {
	var lastErr error

	for attempt := 0; attempt < c.maxRetries; attempt++ {
		reqBody := GraphQLRequest{
			Query:     query,
			Variables: variables,
		}

		result, err := c.doGraphQLPost(ctx, endpoint, reqBody)
		if err == nil {
			return result, nil
		}

		lastErr = err

		if isRateLimitError(err) {
			delay := c.getBackoffDelay(attempt)
			time.Sleep(delay)
			continue
		}

		if isRetryableError(err) {
			delay := c.getBackoffDelay(attempt)
			time.Sleep(delay)
			continue
		}

		return nil, fmt.Errorf("GraphQL call failed: %w", err)
	}

	return nil, fmt.Errorf("GraphQL call failed after %d retries: %w", c.maxRetries, lastErr)
}

func (c *RPCClient) doPost(ctx context.Context, endpoint string, reqBody interface{}) (json.RawMessage, error) {
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &RateLimitError{
			Endpoint: endpoint,
			Message:  "HTTP 429 Too Many Requests",
		}
	}

	if resp.StatusCode >= 500 {
		return nil, fmt.Errorf("server error: HTTP %d", resp.StatusCode)
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var rpcResp RPCResponse
	if err := json.Unmarshal(respBody, &rpcResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if rpcResp.Error != nil {
		return nil, fmt.Errorf("RPC error (code %d): %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}

	if rpcResp.Result == nil || len(rpcResp.Result) == 0 {
		return nil, fmt.Errorf("empty result from RPC response")
	}

	return rpcResp.Result, nil
}

func (c *RPCClient) doGraphQLPost(ctx context.Context, endpoint string, reqBody interface{}) (json.RawMessage, error) {
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &RateLimitError{
			Endpoint: endpoint,
			Message:  "HTTP 429 Too Many Requests",
		}
	}

	if resp.StatusCode >= 500 {
		return nil, fmt.Errorf("server error: HTTP %d", resp.StatusCode)
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var gqlResp GraphQLResponse
	if err := json.Unmarshal(respBody, &gqlResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if len(gqlResp.Errors) > 0 {
		errMsgs := make([]string, 0)
		for _, e := range gqlResp.Errors {
			errMsgs = append(errMsgs, e.Message)
		}
		return nil, fmt.Errorf("GraphQL errors: %v", errMsgs)
	}

	if gqlResp.Data == nil || len(gqlResp.Data) == 0 {
		return nil, fmt.Errorf("empty data in GraphQL response")
	}

	return gqlResp.Data, nil
}

func (c *RPCClient) getCurrentEndpoint() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.endpoints[c.currentIdx]
}

func (c *RPCClient) rotateEndpoint() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.currentIdx = (c.currentIdx + 1) % len(c.endpoints)
}

func (c *RPCClient) recordEndpointFailure(endpoint string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failCount[endpoint]++
}

func (c *RPCClient) resetEndpointFailures(endpoint string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failCount[endpoint] = 0
}

func (c *RPCClient) isEndpointCoolingDown(endpoint string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	failures, exists := c.failCount[endpoint]
	if !exists {
		return false
	}
	return failures >= c.failThreshold
}

func (c *RPCClient) getBackoffDelay(attempt int) time.Duration {
	backoff := float64(c.baseDelay) * math.Pow(2, float64(attempt))
	if backoff > float64(c.maxDelay) {
		backoff = float64(c.maxDelay)
	}
	return time.Duration(backoff)
}

type RateLimitError struct {
	Endpoint string
	Message  string
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("rate limited by %s: %s", e.Endpoint, e.Message)
}

func isRateLimitError(err error) bool {
	_, ok := err.(*RateLimitError)
	return ok
}

func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	if isRateLimitError(err) {
		return true
	}
	errStr := err.Error()
	retryableKeywords := []string{
		"connection refused",
		"connection reset",
		"timeout",
		"temporary",
		"server error",
		"502",
		"503",
		"504",
		"too many requests",
		"rate limit",
	}
	for _, keyword := range retryableKeywords {
		if containsIgnoreCase(errStr, keyword) {
			return true
		}
	}
	return false
}

func containsIgnoreCase(s, substr string) bool {
	s = toLower(s)
	substr = toLower(substr)
	return len(s) >= len(substr) && searchSubstring(s, substr)
}

func toLower(s string) string {
	b := make([]byte, len(s))
	for i := range s {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	return string(b)
}

func searchSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
