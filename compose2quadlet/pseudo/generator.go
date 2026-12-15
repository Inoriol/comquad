package pseudo

import (
	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
)

// warningRecorder collects warnings raised while converting pseudo units.
type warningRecorder struct {
	warnings []c2qtypes.Warning
}

func (w *warningRecorder) warn(unit c2qtypes.QuadletUnit, key, message string) {
	w.warnings = append(w.warnings, c2qtypes.Warning{
		Level:   c2qtypes.WarningDegraded,
		Service: unit.Name,
		Field:   key,
		Message: message,
	})
}

// ConvertPseudoUnits converts .cq-* units to .service units. Directives the
// generator cannot map are reported as warnings by ConvertPseudoUnitsDetailed;
// this wrapper discards them for callers that do not surface warnings.
func ConvertPseudoUnits(units []c2qtypes.QuadletUnit, runtimeSecretsDir string) []c2qtypes.QuadletUnit {
	result, _ := ConvertPseudoUnitsDetailed(units, runtimeSecretsDir)
	return result
}

// ConvertPseudoUnitsDetailed converts .cq-* units to .service units and also
// returns warnings for every directive that could not be mapped, so nothing
// is silently dropped (C2Q-11).
func ConvertPseudoUnitsDetailed(units []c2qtypes.QuadletUnit, runtimeSecretsDir string, opts ...Option) ([]c2qtypes.QuadletUnit, []c2qtypes.Warning) {
	var result []c2qtypes.QuadletUnit
	rec := &warningRecorder{}
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}

	for _, u := range units {
		switch u.Type {
		case c2qtypes.UnitCQSecret:
			result = append(result, convertSecret(u, runtimeSecretsDir, rec, cfg))
		case c2qtypes.UnitCQImage:
			result = append(result, convertImage(u, rec, cfg))
		case c2qtypes.UnitCQBuild:
			result = append(result, convertBuild(u, rec, cfg))
		default:
			result = append(result, u)
		}
	}

	return result, rec.warnings
}
