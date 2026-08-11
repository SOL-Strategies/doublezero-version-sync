package rpc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientGetVoteAccounts(t *testing.T) {
	var request JSONRPCRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
		}
		json.NewEncoder(w).Encode(JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      1,
			Result: VoteAccounts{
				Current:    []VoteAccount{{VotePubkey: "current-vote", NodePubkey: "current-node"}},
				Delinquent: []VoteAccount{{VotePubkey: "delinquent-vote", NodePubkey: "delinquent-node"}},
			},
		})
	}))
	defer server.Close()

	accounts, err := NewClient(server.URL).GetVoteAccounts()
	if err != nil {
		t.Fatalf("GetVoteAccounts() error = %v", err)
	}
	if len(accounts.Current) != 1 || accounts.Current[0].NodePubkey != "current-node" {
		t.Fatalf("current accounts = %#v", accounts.Current)
	}
	if len(accounts.Delinquent) != 1 || accounts.Delinquent[0].NodePubkey != "delinquent-node" {
		t.Fatalf("delinquent accounts = %#v", accounts.Delinquent)
	}
	if request.Method != "getVoteAccounts" {
		t.Fatalf("method = %q, want getVoteAccounts", request.Method)
	}
	requestConfig, ok := request.Params[0].(map[string]interface{})
	if !ok || requestConfig["commitment"] != "finalized" || requestConfig["keepUnstakedDelinquents"] != true {
		t.Fatalf("request config = %#v", request.Params)
	}
}

func TestClientGetVoteAccountsRejectsMalformedAccount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      1,
			Result: map[string]interface{}{
				"current":    []interface{}{map[string]interface{}{"votePubkey": "vote-without-node"}},
				"delinquent": []interface{}{},
			},
		})
	}))
	defer server.Close()

	if _, err := NewClient(server.URL).GetVoteAccounts(); err == nil {
		t.Fatal("GetVoteAccounts() should reject an account without nodePubkey")
	}
}
