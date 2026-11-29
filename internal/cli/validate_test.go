package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestValidateAcceptsAPreset(t *testing.T) {
	path := writePresetStack(t, "platform")

	stdout, _, err := executeTestCommand(t, nil, "--file", path, "validate")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "is valid: stack") || !strings.Contains(stdout, "postgres") {
		t.Fatalf("unexpected stdout: %s", stdout)
	}

	stdout, _, err = executeTestCommand(t, nil, "--file", path, "-o", "json", "validate")
	if err != nil {
		t.Fatal(err)
	}
	var got validateResult
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if !got.Valid || got.Stack == "" || !slices.Contains(got.Services, "postgres") {
		t.Fatalf("unexpected result: %#v", got)
	}
}

// A misspelled or invented service, such as valkey (the service is named redis), fails with exit code 2.
func TestValidateRejectsAnUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pyahu.yaml")
	data := []byte("apiVersion: cli.pyahu.io/v1alpha1\nkind: Stack\nmetadata:\n  name: demo\nservices:\n  valkey:\n    enabled: true\n")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, _, err := executeTestCommand(t, nil, "--file", path, "-o", "json", "validate")
	if err == nil {
		t.Fatal("expected an invalid stack")
	}
	if exitCode(err) != 2 {
		t.Fatalf("exit code = %d", exitCode(err))
	}
	if !strings.Contains(err.Error(), "services.redis") {
		t.Fatalf("expected the redis hint, got %v", err)
	}
	if hint := errorHint(err); hint != "" {
		t.Fatalf("the message already says what to do, got hint %q", hint)
	}
	var got validateResult
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if got.Valid || len(got.Errors) == 0 || !strings.Contains(strings.Join(got.Errors, " "), "valkey") {
		t.Fatalf("unexpected result: %#v", got)
	}
}

// Every rule of Stack.Validate comes back as its own entry.
func TestValidateListsEveryError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pyahu.yaml")
	data := []byte("apiVersion: cli.pyahu.io/v1\nkind: Stack\nmetadata:\n  name: Not_A_Label\n")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, _, err := executeTestCommand(t, nil, "--file", path, "-o", "json", "validate")
	if exitCode(err) != 2 {
		t.Fatalf("exit code = %d (%v)", exitCode(err), err)
	}
	var got validateResult
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if len(got.Errors) < 2 {
		t.Fatalf("expected the apiVersion and the name errors apart, got %#v", got.Errors)
	}
}
