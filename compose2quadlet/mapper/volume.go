package mapper

import (
	"fmt"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

func Volumes(volumes types.Volumes, cfg *c2qtypes.Config) []c2qtypes.QuadletUnit {
	var units []c2qtypes.QuadletUnit
	for _, name := range sortedKeys(volumes) {
		vc := volumes[name]
		if vc.External {
			continue
		}
		var dirs []c2qtypes.Directive
		if vc.Driver != "" && vc.Driver != "local" {
			if cfg.PodmanVersion.AtLeast(4, 7) {
				dirs = append(dirs, c2qtypes.Directive{Key: "Driver", Values: []string{vc.Driver}})
			} else {
				cfg.Warn(c2qtypes.Warning{
					Level:   c2qtypes.WarningSkipped,
					Service: name,
					Field:   "volumes." + name + ".driver",
					Message: "requires podman >= 4.7.0",
					Since:   "4.7.0",
				})
			}
		}
		if len(vc.DriverOpts) > 0 {
			if cfg.PodmanVersion.AtLeast(6, 0) {
				// NFS-style driver_opts map to the dedicated [Volume]
				// directives; everything else is a generic option.
				for _, k := range sortedKeys(vc.DriverOpts) {
					switch k {
					case "type":
						dirs = append(dirs, c2qtypes.Directive{Key: "Type", Values: []string{vc.DriverOpts[k]}})
					case "device":
						dirs = append(dirs, c2qtypes.Directive{Key: "Device", Values: []string{vc.DriverOpts[k]}})
					case "o":
						dirs = append(dirs, c2qtypes.Directive{Key: "Options", Values: []string{vc.DriverOpts[k]}})
					default:
						dirs = append(dirs, c2qtypes.Directive{Key: "Options", Values: []string{k + "=" + vc.DriverOpts[k]}})
					}
				}
			} else {
				cfg.Warn(c2qtypes.Warning{
					Level:   c2qtypes.WarningSkipped,
					Service: name,
					Field:   "volumes." + name + ".driver_opts",
					Message: "requires podman >= 6.0.0",
					Since:   "6.0.0",
				})
			}
		}
		if vc.Name != "" {
			if cfg.PodmanVersion.AtLeast(4, 7) {
				dirs = append(dirs, c2qtypes.Directive{Key: "VolumeName", Values: []string{vc.Name}})
			} else {
				cfg.Warn(c2qtypes.Warning{
					Level:   c2qtypes.WarningSkipped,
					Service: name,
					Field:   "volumes." + name + ".name",
					Message: "requires podman >= 4.7.0",
					Since:   "4.7.0",
				})
			}
		}
		for _, k := range sortedKeys(vc.Labels) {
			dirs = append(dirs, c2qtypes.Directive{Key: "Label", Values: []string{fmt.Sprintf("%s=%s", k, vc.Labels[k])}})
		}

		dirs = MergeDirectives(dirs, ExtractVolumeExtensions(name, vc, cfg))

		units = append(units, c2qtypes.QuadletUnit{
			Type:     c2qtypes.UnitVolume,
			Name:     name,
			Sections: []c2qtypes.Section{{Name: c2qtypes.SectionVolume, Directives: dirs}},
		})
	}
	return units
}
