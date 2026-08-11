package doublezero

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/charmbracelet/log"
	"github.com/sol-strategies/doublezero-version-sync/internal/config"
	"github.com/sol-strategies/doublezero-version-sync/internal/rpc"
)

func TestCheckValidatorIdentityWithVoteAccount(t *testing.T) {
	tests := []struct {
		name       string
		identity   string
		current    []rpc.VoteAccount
		delinquent []rpc.VoteAccount
		passive    string
		enable     bool
		wantErr    string
	}{
		{
			name:     "active sync blocked",
			identity: "active-node",
			current:  []rpc.VoteAccount{{VotePubkey: "configured-vote", NodePubkey: "active-node"}},
			wantErr:  "sync not allowed when validator is active",
		},
		{
			name:     "active sync enabled",
			identity: "active-node",
			current:  []rpc.VoteAccount{{VotePubkey: "configured-vote", NodePubkey: "active-node"}},
			enable:   true,
		},
		{
			name:       "delinquent active identity",
			identity:   "active-node",
			delinquent: []rpc.VoteAccount{{VotePubkey: "configured-vote", NodePubkey: "active-node"}},
			enable:     true,
		},
		{
			name:     "network inferred passive identity",
			identity: "passive-node",
			current:  []rpc.VoteAccount{{VotePubkey: "configured-vote", NodePubkey: "active-node"}},
		},
		{
			name:     "explicit passive identity",
			identity: "passive-node",
			current:  []rpc.VoteAccount{{VotePubkey: "configured-vote", NodePubkey: "active-node"}},
			passive:  "passive-node",
		},
		{
			name:     "other voting identity is unknown",
			identity: "other-active-node",
			current: []rpc.VoteAccount{
				{VotePubkey: "configured-vote", NodePubkey: "active-node"},
				{VotePubkey: "other-vote", NodePubkey: "other-active-node"},
			},
			wantErr: "neither the active identity",
		},
		{
			name:     "explicit passive mismatch is unknown",
			identity: "unexpected-node",
			current:  []rpc.VoteAccount{{VotePubkey: "configured-vote", NodePubkey: "active-node"}},
			passive:  "passive-node",
			wantErr:  "neither the active identity",
		},
		{
			name:     "resolved active matches explicit passive",
			identity: "active-node",
			current:  []rpc.VoteAccount{{VotePubkey: "configured-vote", NodePubkey: "active-node"}},
			passive:  "active-node",
			wantErr:  "matches the configured passive identity",
		},
		{
			name:     "configured vote account missing",
			identity: "passive-node",
			current:  []rpc.VoteAccount{{VotePubkey: "other-vote", NodePubkey: "other-node"}},
			wantErr:  "was not found",
		},
		{
			name:       "configured vote account duplicated",
			identity:   "passive-node",
			current:    []rpc.VoteAccount{{VotePubkey: "configured-vote", NodePubkey: "active-node"}},
			delinquent: []rpc.VoteAccount{{VotePubkey: "configured-vote", NodePubkey: "active-node"}},
			wantErr:    "appeared multiple times",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newRoleTestServer(t, tt.identity, rpc.VoteAccounts{Current: tt.current, Delinquent: tt.delinquent})
			defer server.Close()

			dz := DoubleZero{
				validatorConfig: config.Validator{
					RPCURL:               server.URL,
					EnabledWhenActive:    tt.enable,
					VoteAccountPublicKey: "configured-vote",
				},
				passiveIdentityPK:  tt.passive,
				validatorRPCClient: rpc.NewClient(server.URL),
			}
			err := dz.checkValidatorIdentity(log.New(io.Discard))
			if tt.wantErr == "" && err != nil {
				t.Fatalf("checkValidatorIdentity() error = %v", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("checkValidatorIdentity() error = %v, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestCheckValidatorIdentityWithStaticPublicKeys(t *testing.T) {
	server := newRoleTestServer(t, "passive-node", rpc.VoteAccounts{})
	defer server.Close()
	dz := DoubleZero{
		activeIdentityPK:   "active-node",
		passiveIdentityPK:  "passive-node",
		validatorRPCClient: rpc.NewClient(server.URL),
	}
	if err := dz.checkValidatorIdentity(log.New(io.Discard)); err != nil {
		t.Fatalf("checkValidatorIdentity() error = %v", err)
	}
}

func TestWarnLegacyIdentityKeyfiles(t *testing.T) {
	var output bytes.Buffer
	dz := DoubleZero{
		validatorConfig: config.Validator{Identities: config.Identities{
			ActiveKeyPairFile:  "active.json",
			PassiveKeyPairFile: "passive.json",
		}},
		logger: log.New(&output),
	}
	dz.warnLegacyIdentityKeyfiles()
	if got := output.String(); !strings.Contains(got, "validator.identities.active") || !strings.Contains(got, "validator.identities.passive") {
		t.Fatalf("legacy warnings missing from output: %s", got)
	}
}

func newRoleTestServer(t *testing.T, identity string, accounts rpc.VoteAccounts) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request rpc.JSONRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		response := rpc.JSONRPCResponse{JSONRPC: "2.0", ID: request.ID}
		switch request.Method {
		case "getIdentity":
			response.Result = map[string]interface{}{"identity": identity}
		case "getVoteAccounts":
			response.Result = accounts
		default:
			response.Error = &rpc.RPCError{Code: -32601, Message: "method not found"}
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
}
