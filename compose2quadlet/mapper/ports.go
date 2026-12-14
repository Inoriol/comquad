package mapper

import (
	"net"
	"strconv"
	"strings"

	c2qtypes "github.com/Inoriol/comquad/compose2quadlet/internal/types"
	"github.com/compose-spec/compose-go/v2/types"
)

// formatPort renders a compose port for Quadlet's PublishPort= (MAP-15/16):
//   - the protocol is always preserved (53/udp must not become plain TCP)
//   - IPv6 host IPs are bracketed ([::1]:8081:81)
//   - a host IP without a published port yields ip::target (not the
//     ambiguous ip:target)
func formatPort(p types.ServicePortConfig) string {
	var b strings.Builder
	if p.HostIP != "" {
		b.WriteString(formatHostIP(p.HostIP))
		b.WriteString(":")
		if p.Published != "" {
			b.WriteString(p.Published)
		}
		b.WriteString(":")
	} else if p.Published != "" {
		b.WriteString(p.Published)
		b.WriteString(":")
	}
	b.WriteString(strconv.FormatUint(uint64(p.Target), 10))
	if p.Protocol != "" && p.Protocol != "tcp" {
		b.WriteByte('/')
		b.WriteString(p.Protocol)
	}
	return b.String()
}

// FormatPortWithConfig renders a port and warns about unsupported
// app_protocol mappings.
func FormatPortWithConfig(p types.ServicePortConfig, serviceName string, cfg *c2qtypes.Config) string {
	if p.AppProtocol != "" {
		cfg.Warn(c2qtypes.Warning{
			Level:   c2qtypes.WarningSkipped,
			Service: serviceName,
			Field:   "ports.app_protocol",
			Message: "app_protocol has no Quadlet equivalent",
		})
	}
	return formatPort(p)
}

// formatHostIP brackets IPv6 addresses for PublishPort=.
func formatHostIP(ip string) string {
	if strings.Contains(ip, ":") && net.ParseIP(ip) != nil {
		return "[" + ip + "]"
	}
	return ip
}
