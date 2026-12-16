package output

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestSetJSONMode(t *testing.T) {
	orig := JSONMode
	defer func() { JSONMode = orig }()

	SetJSONMode(true)
	if !IsJSONMode() {
		t.Error("expected JSONMode to be true")
	}
	SetJSONMode(false)
	if IsJSONMode() {
		t.Error("expected JSONMode to be false")
	}
}

func TestPrintJSON(t *testing.T) {
	orig := JSONMode
	defer func() { JSONMode = orig }()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	data := &ProjectListData{
		Projects: []ProjectJSON{
			{
				Name:       "test-project",
				SourcePath: "/path/to/compose.yaml",
				Files:      3,
			},
		},
	}

	err := PrintJSON(data)
	if err != nil {
		t.Fatalf("PrintJSON failed: %v", err)
	}

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	var result Envelope
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("failed to parse JSON output: %v", err)
	}

	if result.Version != APIVersion {
		t.Errorf("expected version %s, got %s", APIVersion, result.Version)
	}
}

func TestPrintError(t *testing.T) {
	orig := JSONMode
	defer func() { JSONMode = orig }()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	err := PrintError("TEST_ERROR", "test message")
	if err != nil {
		t.Fatalf("PrintError failed: %v", err)
	}

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	var result ErrorEnvelope
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("failed to parse JSON output: %v", err)
	}

	if result.Version != APIVersion {
		t.Errorf("expected version %s, got %s", APIVersion, result.Version)
	}
	if result.Error.Code != "TEST_ERROR" {
		t.Errorf("expected error code TEST_ERROR, got %s", result.Error.Code)
	}
	if result.Error.Message != "test message" {
		t.Errorf("expected error message 'test message', got %s", result.Error.Message)
	}
}

func ptrTime(t time.Time) *time.Time {
	return &t
}

func TestFormatPS(t *testing.T) {
	orig := JSONMode
	defer func() { JSONMode = orig }()
	SetJSONMode(true)

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	containers := []ContainerJSON{
		{
			Name:      "test-container",
			Image:     "nginx:latest",
			State:     "running",
			CreatedAt: ptrTime(time.Now()),
		},
	}

	err := PrintJSON(&PSData{Containers: containers})
	if err != nil {
		t.Fatalf("PrintJSON failed: %v", err)
	}

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	var result Envelope
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatalf("failed to parse JSON output: %v", err)
	}

	if result.Version != APIVersion {
		t.Errorf("expected version %s, got %s", APIVersion, result.Version)
	}
}

func TestFormatPS_NotJSONMode(t *testing.T) {
	orig := JSONMode
	defer func() { JSONMode = orig }()
	SetJSONMode(false)

	err := PrintJSON(&PSData{Containers: []ContainerJSON{}})
	if err != nil {
		t.Errorf("PrintJSON should succeed regardless of mode, got: %v", err)
	}
}
