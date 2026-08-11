package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/charmbracelet/log"
)

// JSONRPCRequest represents a JSON-RPC request
type JSONRPCRequest struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      int           `json:"id"`
	Method  string        `json:"method"`
	Params  []interface{} `json:"params"`
}

// JSONRPCResponse represents a JSON-RPC response
type JSONRPCResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      int         `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
}

// RPCError represents an RPC error
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// VoteAccount contains the vote-account to validator-identity association.
type VoteAccount struct {
	VotePubkey string `json:"votePubkey"`
	NodePubkey string `json:"nodePubkey"`
}

// VoteAccounts contains current and delinquent vote accounts.
type VoteAccounts struct {
	Current    []VoteAccount `json:"current"`
	Delinquent []VoteAccount `json:"delinquent"`
}

// Client represents an RPC client for communicating with the validator
type Client struct {
	url    string
	client *http.Client
	logger *log.Logger
}

// NewClient creates a new RPC client
func NewClient(url string) *Client {
	return &Client{
		url: url,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: log.WithPrefix("rpc"),
	}
}

// makeRPCCall makes a JSON-RPC call to the validator
func (c *Client) makeRPCCall(ctx context.Context, method string, params []interface{}) (*JSONRPCResponse, error) {
	req := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  method,
		Params:  params,
	}

	reqBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.url, bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request failed with status: %d", resp.StatusCode)
	}

	var rpcResp JSONRPCResponse
	if err := json.NewDecoder(resp.Body).Decode(&rpcResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if rpcResp.Error != nil {
		return nil, fmt.Errorf("RPC error: %s", rpcResp.Error.Message)
	}

	return &rpcResp, nil
}

// getIdentity gets the validator's identity public key
func (c *Client) getIdentity(ctx context.Context) (string, error) {
	resp, err := c.makeRPCCall(ctx, "getIdentity", []interface{}{})
	if err != nil {
		return "", fmt.Errorf("failed to get identity: %w", err)
	}

	// Extract the value from the result
	result, ok := resp.Result.(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("invalid response format")
	}

	c.logger.Debug("identity response", "result", resp.Result)

	identity, ok := result["identity"].(string)
	if !ok {
		return "", fmt.Errorf("invalid identity format")
	}

	return identity, nil
}

// getVoteAccounts gets current and delinquent vote accounts used for identity discovery.
func (c *Client) getVoteAccounts(ctx context.Context) (*VoteAccounts, error) {
	resp, err := c.makeRPCCall(ctx, "getVoteAccounts", []interface{}{
		map[string]interface{}{
			"commitment":              "finalized",
			"keepUnstakedDelinquents": true,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get vote accounts: %w", err)
	}

	encoded, err := json.Marshal(resp.Result)
	if err != nil {
		return nil, fmt.Errorf("failed to encode vote accounts response: %w", err)
	}

	var accounts VoteAccounts
	if err := json.Unmarshal(encoded, &accounts); err != nil {
		return nil, fmt.Errorf("invalid vote accounts response: %w", err)
	}
	for _, account := range append(accounts.Current, accounts.Delinquent...) {
		if account.VotePubkey == "" || account.NodePubkey == "" {
			return nil, fmt.Errorf("invalid vote account: votePubkey and nodePubkey are required")
		}
	}

	return &accounts, nil
}

// GetIdentity gets the validator's identity public key (public method)
func (c *Client) GetIdentity() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return c.getIdentity(ctx)
}

// GetVoteAccounts gets current and delinquent vote accounts.
func (c *Client) GetVoteAccounts() (*VoteAccounts, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return c.getVoteAccounts(ctx)
}
