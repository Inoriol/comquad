package output

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

// INT-10: ExitedAt must be omitted (not 0001-01-01) when there is no exit
// time, and ExitCode must survive exit code 0.
func TestContainerJSON_ExitedAtAndExitCode(t *testing.T) {
	exited := time.Unix(1700000100, 0).UTC()
	running := ContainerJSON{
		Name:  "running",
		State: "running",
		Ports: []PortJSON{},
	}
	exitedContainer := ContainerJSON{
		Name:     "exited",
		State:    "exited",
		ExitCode: intPtr(0),
		ExitedAt: &exited,
		Ports:    []PortJSON{},
	}

	runningJSON, err := json.Marshal(running)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(runningJSON, []byte("exited_at")) {
		t.Errorf("running container must omit exited_at: %s", runningJSON)
	}
	if bytes.Contains(runningJSON, []byte("exit_code")) {
		t.Errorf("running container must omit exit_code: %s", runningJSON)
	}

	exitedJSON, err := json.Marshal(exitedContainer)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(exitedJSON, []byte(`"exit_code":0`)) {
		t.Errorf("exit code 0 must be serialized: %s", exitedJSON)
	}
	if !bytes.Contains(exitedJSON, []byte("2023-11-14")) {
		t.Errorf("exited_at must be serialized: %s", exitedJSON)
	}
}

// INT-10: Success=false must be serialized, not dropped by omitempty.
func TestRunData_SuccessFalse(t *testing.T) {
	data := RunData{Project: "p", Job: "j", Action: "run", Success: false}
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(`"success":false`)) {
		t.Errorf("success=false must be serialized: %s", b)
	}
}

// INT-10: list fields must never serialize as null.
func TestListFieldsNeverNull(t *testing.T) {
	cases := []struct {
		name string
		data interface{}
		list string
	}{
		{"lifecycle units", LifecycleData{Action: "start", Project: "p"}, "units"},
		{"down removed_files", DownData{Project: "p"}, "removed_files"},
		{"down removed_networks", DownData{Project: "p"}, "removed_networks"},
		{"up files_written", UpData{Project: "p"}, "files_written"},
		{"up units_started", UpData{Project: "p"}, "units_started"},
		{"pull images", PullData{Project: "p"}, "images_pulled"},
		{"logs entries", LogsData{Project: "p"}, "entries"},
		{"ps containers", PSData{}, "containers"},
		{"view services", ViewData{Project: "p"}, "services"},
		{"view resources", ViewData{Project: "p"}, "resources"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, err := json.Marshal(c.data)
			if err != nil {
				t.Fatal(err)
			}
			var m map[string]interface{}
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
			if v, ok := m[c.list]; ok && v == nil {
				t.Errorf("%s serialized as null: %s", c.list, b)
			}
		})
	}
}

func intPtr(i int) *int { return &i }
