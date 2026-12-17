package output

import (
	"encoding/json"
	"time"
)

const APIVersion = "1.0"

type Envelope struct {
	Version string      `json:"version"`
	Data    interface{} `json:"data"`
}

// Strings is a []string that serializes as [] instead of null when nil
// (INT-10), so consumers never have to handle null list fields.
type Strings []string

func (s Strings) MarshalJSON() ([]byte, error) {
	if s == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]string(s))
}

type ErrorEnvelope struct {
	Version string     `json:"version"`
	Error   *ErrorInfo `json:"error"`
}

type ErrorInfo struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// jsonList is implemented by named slice types whose nil value must
// serialize as [] instead of null (INT-10).
type jsonList interface {
	json.Marshaler
}

// Containers is a nil-safe list of ContainerJSON.
type Containers []ContainerJSON

func (s Containers) MarshalJSON() ([]byte, error) { return marshalList(s) }

// Projects is a nil-safe list of ProjectJSON.
type Projects []ProjectJSON

func (s Projects) MarshalJSON() ([]byte, error) { return marshalList(s) }

// Ports is a nil-safe list of PortJSON.
type Ports []PortJSON

func (s Ports) MarshalJSON() ([]byte, error) { return marshalList(s) }

// LogEntries is a nil-safe list of LogEntryJSON.
type LogEntries []LogEntryJSON

func (s LogEntries) MarshalJSON() ([]byte, error) { return marshalList(s) }

// Services is a nil-safe list of ServiceJSON.
type Services []ServiceJSON

func (s Services) MarshalJSON() ([]byte, error) { return marshalList(s) }

// Jobs is a nil-safe list of JobJSON.
type Jobs []JobJSON

func (s Jobs) MarshalJSON() ([]byte, error) { return marshalList(s) }

// Resources is a nil-safe list of ResourceJSON.
type Resources []ResourceJSON

func (s Resources) MarshalJSON() ([]byte, error) { return marshalList(s) }

// marshalList serializes a nil slice as [].
func marshalList[T any](s []T) ([]byte, error) {
	if s == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]T(s))
}

type ProjectListData struct {
	Projects Projects `json:"projects"`
}

type ProjectJSON struct {
	Name       string         `json:"name"`
	SourcePath string         `json:"source_path"`
	Files      int            `json:"files"`
	Status     string         `json:"status"`
	Services   string         `json:"services"`
	Jobs       string         `json:"jobs,omitempty"`
	Resources  *ResourcesJSON `json:"resources,omitempty"`
}

type ResourcesJSON struct {
	Containers []string `json:"containers"`
	Networks   []string `json:"networks"`
	Volumes    []string `json:"volumes"`
	Images     []string `json:"images"`
	Builds     []string `json:"builds"`
	Secrets    []string `json:"secrets,omitempty"`
	Timers     []string `json:"timers,omitempty"`
}

type PSData struct {
	Containers Containers `json:"containers"`
}

type ContainerJSON struct {
	Name         string     `json:"name"`
	Image        string     `json:"image"`
	Command      string     `json:"command"`
	Service      string     `json:"service"`
	Type         string     `json:"type"`
	State        string     `json:"state"`
	Status       string     `json:"status"`
	Ports        Ports      `json:"ports"`
	ExposedPorts []string   `json:"exposed_ports,omitempty"`
	Networks     []string   `json:"networks,omitempty"`
	Mounts       []string   `json:"mounts,omitempty"`
	CreatedAt    *time.Time `json:"created_at,omitempty"`
	ExitedAt     *time.Time `json:"exited_at,omitempty"`
	ExitCode     *int       `json:"exit_code,omitempty"`
	DBusActive   string     `json:"dbus_active,omitempty"`
	DBusSub      string     `json:"dbus_sub,omitempty"`
}

type PortJSON struct {
	Protocol      string `json:"protocol"`
	ContainerPort int    `json:"container_port"`
	HostIP        string `json:"host_ip"`
	HostPort      int    `json:"host_port"`
}

type ViewData struct {
	Project    string    `json:"project"`
	SourcePath string    `json:"source_path"`
	Status     string    `json:"status"`
	Services   Services  `json:"services"`
	Jobs       Jobs      `json:"jobs,omitempty"`
	Resources  Resources `json:"resources"`
}

type ServiceJSON struct {
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Image    string   `json:"image"`
	Networks []string `json:"networks"`
	Volumes  []string `json:"volumes"`
}

type JobJSON struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Image    string `json:"image"`
	Schedule string `json:"schedule,omitempty"`
	Manual   bool   `json:"manual"`
	LastRun  string `json:"last_run,omitempty"`
}

type ResourceJSON struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Info string `json:"info,omitempty"`
}

type UnitFileJSON struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
}

type LifecycleData struct {
	Action  string  `json:"action"`
	Project string  `json:"project"`
	Units   Strings `json:"units"`
	Success bool    `json:"success"`
}

type DownData struct {
	Project         string  `json:"project"`
	RemovedFiles    Strings `json:"removed_files"`
	RemovedNetworks Strings `json:"removed_networks"`
	RemovedVolumes  Strings `json:"removed_volumes,omitempty"`
	Success         bool    `json:"success"`
}

type UpData struct {
	Project      string  `json:"project"`
	SourcePath   string  `json:"source_path"`
	FilesWritten Strings `json:"files_written"`
	FilesRemoved Strings `json:"files_removed,omitempty"`
	UnitsStarted Strings `json:"units_started"`
	Success      bool    `json:"success"`
}

type LogsData struct {
	Project string     `json:"project"`
	Entries LogEntries `json:"entries"`
}

type LogEntryJSON struct {
	Timestamp string `json:"timestamp"`
	Unit      string `json:"unit"`
	Priority  int    `json:"priority"`
	Message   string `json:"message"`
}

type DryRunData struct {
	Project      string        `json:"project"`
	TargetDir    string        `json:"target_dir"`
	PullStrategy string        `json:"pull_strategy"`
	Images       []DryRunImage `json:"images,omitempty"`
	Builds       []DryRunBuild `json:"builds,omitempty"`
	Files        []DryRunFile  `json:"files,omitempty"`
	HasChanges   bool          `json:"has_changes"`
}

type DryRunImage struct {
	Name   string `json:"name"`
	Ref    string `json:"ref"`
	Action string `json:"action"`
}

type DryRunBuild struct {
	Name     string `json:"name"`
	ImageTag string `json:"image_tag"`
}

type DryRunFile struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Status     string `json:"status"`
	Diff       string `json:"diff"`
	NewContent string `json:"new_content,omitempty"`
}

type PullData struct {
	Project      string  `json:"project"`
	ImagesPulled Strings `json:"images_pulled"`
	Success      bool    `json:"success"`
}

type RunData struct {
	Project string `json:"project"`
	Job     string `json:"job"`
	Action  string `json:"action"`
	DryRun  bool   `json:"dry_run,omitempty"`
	Success bool   `json:"success"`
}
