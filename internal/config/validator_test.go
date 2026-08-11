package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gagliardetto/solana-go"
)

func TestValidatorValidateIdentitySources(t *testing.T) {
	active := solana.NewWallet().PublicKey().String()
	passive := solana.NewWallet().PublicKey().String()

	tests := []struct {
		name    string
		mutate  func(*Validator)
		wantErr bool
	}{
		{"role checks disabled", func(*Validator) {}, false},
		{"vote account", func(v *Validator) { v.RPCURL, v.VoteAccountPublicKey = "http://localhost:8899", active }, false},
		{"static public keys", func(v *Validator) {
			v.RPCURL = "http://localhost:8899"
			v.Identities.ActivePublicKey, v.Identities.PassivePublicKey = active, passive
		}, false},
		{"legacy paths", func(v *Validator) {
			v.RPCURL = "http://localhost:8899"
			v.Identities.ActiveKeyPairFile, v.Identities.PassiveKeyPairFile = "active.json", "passive.json"
		}, false},
		{"missing active source", func(v *Validator) { v.RPCURL = "http://localhost:8899" }, true},
		{"conflicting active sources", func(v *Validator) {
			v.RPCURL, v.VoteAccountPublicKey, v.Identities.ActivePublicKey = "http://localhost:8899", active, active
		}, true},
		{"conflicting passive sources", func(v *Validator) {
			v.RPCURL, v.Identities.ActivePublicKey = "http://localhost:8899", active
			v.Identities.PassivePublicKey, v.Identities.PassiveKeyPairFile = passive, "passive.json"
		}, true},
		{"invalid public key", func(v *Validator) {
			v.RPCURL, v.Identities.ActivePublicKey = "http://localhost:8899", "invalid"
		}, true},
		{"identical identities", func(v *Validator) {
			v.RPCURL, v.Identities.ActivePublicKey, v.Identities.PassivePublicKey = "http://localhost:8899", active, active
		}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var validator Validator
			tt.mutate(&validator)
			err := validator.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %t", err, tt.wantErr)
			}
		})
	}
}

func TestConfigInitializeDoesNotLoadKeypairsForPublicSources(t *testing.T) {
	for _, validator := range []Validator{
		{RPCURL: "http://localhost:8899", VoteAccountPublicKey: solana.NewWallet().PublicKey().String()},
		{RPCURL: "http://localhost:8899", Identities: Identities{ActivePublicKey: solana.NewWallet().PublicKey().String()}},
	} {
		cfg := Config{
			Log:       Log{Level: "info", Format: "text"},
			Validator: validator,
			Cluster:   Cluster{Name: "mainnet-beta"},
		}
		if err := cfg.Initialize(); err != nil {
			t.Fatalf("Initialize() error = %v", err)
		}
		if cfg.Validator.Identities.ActiveKeyPair != nil || cfg.Validator.Identities.PassiveKeyPair != nil {
			t.Fatal("public identity sources must not load keypairs")
		}
	}
}

func TestConfigInitializeLoadsRelativeLegacyKeypairs(t *testing.T) {
	tempDir := t.TempDir()
	active := solana.NewWallet()
	passive := solana.NewWallet()
	writeTestKeypair(t, filepath.Join(tempDir, "active.json"), active.PrivateKey)
	writeTestKeypair(t, filepath.Join(tempDir, "passive.json"), passive.PrivateKey)

	configPath := filepath.Join(tempDir, "config.yml")
	contents := `log:
  level: info
  format: text
validator:
  rpc_url: http://localhost:8899
  identities:
    active: active.json
    passive: passive.json
cluster:
  name: mainnet-beta
`
	if err := os.WriteFile(configPath, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := NewFromConfigFile(configPath)
	if err != nil {
		t.Fatalf("NewFromConfigFile() error = %v", err)
	}
	if got := cfg.Validator.Identities.ActiveIdentityPublicKey(); got != active.PublicKey().String() {
		t.Fatalf("active identity = %s, want %s", got, active.PublicKey())
	}
	if got := cfg.Validator.Identities.PassiveIdentityPublicKey(); got != passive.PublicKey().String() {
		t.Fatalf("passive identity = %s, want %s", got, passive.PublicKey())
	}
}

func writeTestKeypair(t *testing.T, path string, privateKey solana.PrivateKey) {
	t.Helper()
	encoded, err := json.Marshal([]byte(privateKey))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
}
