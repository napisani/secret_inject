package source

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/napisani/secret_inject/internal/secret"
)

func hasEnvVar(env []string, key string, value string) bool {
	target := fmt.Sprintf("%s=%s", key, value)
	return slices.Contains(env, target)
}

func TestLoadAllReturnsErrorForUnknownSource(t *testing.T) {
	cfg := map[string]json.RawMessage{
		"unknown": json.RawMessage(`{}`),
	}

	if _, err := loadAll(cfg, nil, commands{}); err == nil {
		t.Fatalf("expected error for unknown source")
	}
}

func TestLoadAllRespectsSequence(t *testing.T) {
	sequence := []string{"onepassword", "doppler"}
	cfg := map[string]json.RawMessage{
		"doppler":     json.RawMessage(`{"project":"proj","env":"dev"}`),
		"onepassword": json.RawMessage(`{"secrets":{"API_KEY":"op://vault/item/password"}}`),
		"bitwarden":   json.RawMessage(`{"secrets":{"DB_PASSWORD":"123"}}`),
	}

	cmds := commands{look: func(string) (string, error) {
		return "/usr/bin/mock", nil
	}}

	sources, err := loadAll(cfg, sequence, cmds)
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}

	if len(sources) != 3 {
		t.Fatalf("expected 3 sources, got %d", len(sources))
	}

	if _, ok := sources[0].(*OnePassword); !ok {
		t.Fatalf("expected OnePassword first, got %T", sources[0])
	}
	if _, ok := sources[1].(*Doppler); !ok {
		t.Fatalf("expected Doppler second, got %T", sources[1])
	}
	if _, ok := sources[2].(*Bitwarden); !ok {
		t.Fatalf("expected Bitwarden third, got %T", sources[2])
	}
}

func TestOnePasswordSourceFetchesSecrets(t *testing.T) {
	cfg := map[string]json.RawMessage{
		"onepassword": json.RawMessage(`{"secrets":{"API_KEY":"op://vault/item/password","USERNAME":"op://vault/item/username"}}`),
	}

	cmds := commands{run: func(name string, env []string, args ...string) ([]byte, error) {
		if name != "op" {
			return nil, fmt.Errorf("unexpected binary %s", name)
		}
		if !hasEnvVar(env, "OP_SERVICE_ACCOUNT_TOKEN", "token") {
			return nil, fmt.Errorf("missing expected env var")
		}
		if len(args) != 2 || args[0] != "read" {
			return nil, fmt.Errorf("unexpected args %v", args)
		}

		switch args[1] {
		case "op://vault/item/password":
			return []byte("secret-value\n"), nil
		case "op://vault/item/username":
			return []byte("user\n"), nil
		default:
			return nil, fmt.Errorf("unexpected reference %s", args[1])
		}
	}, look: func(string) (string, error) {
		return "/usr/bin/op", nil
	}}

	sources, err := loadAll(cfg, nil, cmds)
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}

	if len(sources) != 1 {
		t.Fatalf("expected 1 source, got %d", len(sources))
	}

	opSource, ok := sources[0].(*OnePassword)
	if !ok {
		t.Fatalf("expected OnePassword source, got %T", sources[0])
	}

	previous := secret.New()
	previous.Entries["OP_SERVICE_ACCOUNT_TOKEN"] = "token"

	secrets, err := opSource.GetAllSecrets(previous)
	if err != nil {
		t.Fatalf("GetAllSecrets failed: %v", err)
	}

	want := map[string]string{
		"API_KEY":  "secret-value",
		"USERNAME": "user",
	}

	if len(secrets.Entries) != len(want) {
		t.Fatalf("unexpected secrets count: got %d want %d", len(secrets.Entries), len(want))
	}

	for key, value := range want {
		if got := secrets.Entries[key]; got != value {
			t.Errorf("secret %s: got %q want %q", key, got, value)
		}
	}
}

func TestOnePasswordInitMissingCLI(t *testing.T) {
	cfg := map[string]json.RawMessage{
		"onepassword": json.RawMessage(`{"secrets":{"API_KEY":"op://vault/item/password"}}`),
	}

	cmds := commands{look: func(string) (string, error) {
		return "", errors.New("not found")
	}}

	if _, err := loadAll(cfg, nil, cmds); err == nil {
		t.Fatalf("expected error when op CLI missing")
	}
}

func TestBitwardenSourceFetchesByIDAndKey(t *testing.T) {
	cfg := map[string]json.RawMessage{
		"bitwarden": json.RawMessage(`{"secrets":{"DB_PASSWORD":"123","API_TOKEN":{"key":"api-token","project_id":"proj-1"}}}`),
	}

	cmds := commands{run: func(name string, env []string, args ...string) ([]byte, error) {
		if name != "bws" {
			return nil, fmt.Errorf("unexpected binary %s", name)
		}
		if !hasEnvVar(env, "BWS_ACCESS_TOKEN", "token") {
			return nil, fmt.Errorf("missing expected env var")
		}

		if len(args) >= 2 && args[0] == "secret" && args[1] == "get" {
			return []byte(`{"id":"123","key":"DB_PASSWORD","value":"pass"}`), nil
		}

		if len(args) >= 2 && args[0] == "secret" && args[1] == "list" {
			return []byte(`[{"id":"abc","key":"api-token","value":"token"}]`), nil
		}

		return nil, fmt.Errorf("unexpected args %v", args)
	}, look: func(string) (string, error) {
		return "/usr/bin/bws", nil
	}}

	sources, err := loadAll(cfg, nil, cmds)
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}

	if len(sources) != 1 {
		t.Fatalf("expected 1 source, got %d", len(sources))
	}

	bwSource, ok := sources[0].(*Bitwarden)
	if !ok {
		t.Fatalf("expected Bitwarden source, got %T", sources[0])
	}

	previous := secret.New()
	previous.Entries["BWS_ACCESS_TOKEN"] = "token"

	secrets, err := bwSource.GetAllSecrets(previous)
	if err != nil {
		t.Fatalf("GetAllSecrets failed: %v", err)
	}

	expected := map[string]string{
		"DB_PASSWORD": "pass",
		"API_TOKEN":   "token",
	}

	if len(secrets.Entries) != len(expected) {
		t.Fatalf("unexpected secrets count: got %d want %d", len(secrets.Entries), len(expected))
	}

	for key, value := range expected {
		if got := secrets.Entries[key]; got != value {
			t.Errorf("secret %s: got %q want %q", key, got, value)
		}
	}
}

func TestBitwardenInitValidations(t *testing.T) {
	cmds := commands{look: func(string) (string, error) { return "/usr/bin/bws", nil }}

	cases := []map[string]json.RawMessage{
		{"bitwarden": json.RawMessage(`{"secrets":{}}`)},
		{"bitwarden": json.RawMessage(`{"secrets":{"MISSING":{}}}`)},
	}

	for _, cfg := range cases {
		if _, err := loadAll(cfg, nil, cmds); err == nil {
			t.Fatalf("expected validation error for cfg %v", cfg)
		}
	}
}

func TestSourcesDisableWhenLookupFails(t *testing.T) {
	cfg := map[string]json.RawMessage{}

	sources, err := loadAll(cfg, nil, commands{})
	if err != nil {
		t.Fatalf("LoadAll unexpected error: %v", err)
	}

	if len(sources) != 0 {
		t.Fatalf("expected no sources, got %d", len(sources))
	}

	// Directly instantiate to ensure IsEnabled reflects lookup failure
	cmds := commands{look: func(string) (string, error) { return "", errors.New("missing") }}

	bw := NewBitwarden()
	bw.commands = cmds
	if err := bw.Init(nil); err != nil {
		t.Fatalf("Init should ignore missing config: %v", err)
	}

	if bw.IsEnabled() {
		t.Fatalf("expected bitwarden to be disabled when no config")
	}

	op := NewOnePassword()
	op.commands = cmds
	if err := op.Init(nil); err != nil {
		t.Fatalf("Init should ignore missing config: %v", err)
	}

	if op.IsEnabled() {
		t.Fatalf("expected onepassword to be disabled when no config")
	}
}

func TestLoadAllRejectsMalformedSourceEntries(t *testing.T) {
	cmds := commands{look: func(string) (string, error) { return "/usr/bin/mock", nil }}

	cases := map[string]string{
		"non-object source":     `{"doppler": "proj"}`,
		"boolean source":        `{"onepassword": true}`,
		"wrong field type":      `{"doppler": {"project": 5, "env": "dev"}}`,
		"non-string reference":  `{"onepassword": {"secrets": {"API_KEY": 7}}}`,
		"non-object bitwarden":  `{"bitwarden": {"secrets": {"DB": 7}}}`,
		"empty bitwarden id":    `{"bitwarden": {"secrets": {"DB": " "}}}`,
		"bitwarden without key": `{"bitwarden": {"secrets": {"DB": {"project_id": "p"}}}}`,
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			var cfg map[string]json.RawMessage
			if err := json.Unmarshal([]byte(doc), &cfg); err != nil {
				t.Fatalf("bad test document: %v", err)
			}
			if _, err := loadAll(cfg, nil, cmds); err == nil {
				t.Fatalf("expected an error for %s", doc)
			}
		})
	}
}

func TestLoadAllSkipsNullSourceEntries(t *testing.T) {
	var cfg map[string]json.RawMessage
	if err := json.Unmarshal([]byte(`{"doppler": null}`), &cfg); err != nil {
		t.Fatalf("bad test document: %v", err)
	}

	sources, err := loadAll(cfg, nil, commands{})
	if err != nil {
		t.Fatalf("LoadAll unexpected error: %v", err)
	}
	if len(sources) != 0 {
		t.Fatalf("expected a null source to stay disabled, got %d sources", len(sources))
	}
}

func TestBitwardenEmptyBareIDNamesTheVariable(t *testing.T) {
	cmds := commands{look: func(string) (string, error) { return "/usr/bin/bws", nil }}

	bw := NewBitwarden()
	bw.commands = cmds
	err := bw.Init(json.RawMessage(`{"secrets": {"DB_PASSWORD": ""}}`))
	var empty *emptySecretIDError
	if !errors.As(err, &empty) || empty.envVar != "DB_PASSWORD" {
		t.Fatalf("unexpected error: %v", err)
	}
}
