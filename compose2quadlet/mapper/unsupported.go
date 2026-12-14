package mapper

import (
	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

// warnUnsupportedFields emits warnings for compose keys the mapper cannot
// map, so nothing is silently dropped (MAP-26). Called from Container().
func warnUnsupportedFields(svc types.ServiceConfig, cfg *c2qtypes.Config) {
	switch svc.Ipc {
	case "", "host", "none", "private", "shareable":
	default:
		warnUnsupported(cfg, svc.Name, "ipc", "ipc mode "+svc.Ipc)
	}
	switch {
	case svc.Pid == "", svc.Pid == "host", stringsHasPrefix(svc.Pid, "container:"):
	default:
		warnUnsupported(cfg, svc.Name, "pid", "pid mode "+svc.Pid)
	}
	if stringsHasPrefix(svc.NetworkMode, "container:") {
		warnUnsupported(cfg, svc.Name, "network_mode", "network_mode: container:<name> joins another container's network stack and has no systemd-managed equivalent")
	}
	if svc.UseAPISocket {
		warnUnsupported(cfg, svc.Name, "use_api_socket", "use_api_socket")
	}
	if svc.Provider != nil {
		warnUnsupported(cfg, svc.Name, "provider", "provider services are not managed by comquad")
	}
	if len(svc.Models) > 0 {
		warnUnsupported(cfg, svc.Name, "models", "models")
	}
	if svc.PreStart != nil {
		warnUnsupported(cfg, svc.Name, "pre_start", "lifecycle hook")
	}
	if svc.PostStart != nil {
		warnUnsupported(cfg, svc.Name, "post_start", "lifecycle hook")
	}
	if svc.PreStop != nil {
		warnUnsupported(cfg, svc.Name, "pre_stop", "lifecycle hook")
	}
	for _, e := range svc.EnvFiles {
		// env_file.required: false cannot be distinguished from the unset
		// default (OptOut is a plain bool), so only format: raw warns.
		if e.Format == "raw" {
			warnUnsupported(cfg, svc.Name, "env_file.format", "env_file format raw")
		}
	}
	for name, net := range svc.Networks {
		if net == nil {
			continue
		}
		if net.InterfaceName != "" {
			warnUnsupported(cfg, svc.Name, "networks."+name+".interface_name", "interface_name")
		}
		if len(net.LinkLocalIPs) > 0 {
			warnUnsupported(cfg, svc.Name, "networks."+name+".link_local_ips", "link_local_ips")
		}
		if net.GatewayPriority != 0 {
			warnUnsupported(cfg, svc.Name, "networks."+name+".gw_priority", "gw_priority")
		}
	}
	if svc.Build != nil {
		b := svc.Build
		if len(b.CacheFrom) > 0 {
			warnUnsupported(cfg, svc.Name, "build.cache_from", "cache_from")
		}
		if len(b.SSH) > 0 {
			warnUnsupported(cfg, svc.Name, "build.ssh", "ssh")
		}
		if len(b.AdditionalContexts) > 0 {
			warnUnsupported(cfg, svc.Name, "build.additional_contexts", "additional_contexts")
		}
		if b.Pull {
			warnUnsupported(cfg, svc.Name, "build.pull", "build.pull")
		}
	}
}

func warnUnsupported(cfg *c2qtypes.Config, service, field, what string) {
	cfg.Warn(c2qtypes.Warning{
		Level:   c2qtypes.WarningSkipped,
		Service: service,
		Field:   field,
		Message: what + " is not supported and is ignored",
	})
}

func stringsHasPrefix(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		if s[i] != prefix[i] {
			return false
		}
	}
	return true
}
