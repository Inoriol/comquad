package deploy

import (
	"os"
	"strings"
	"sync"
)

var (
	selinuxOnce    sync.Once
	selinuxEnabled bool
	selinuxRead    bool
)

// resetSELinuxCache resets the cached SELinux detection (test hook; INT-17).
func resetSELinuxCache() {
	selinuxOnce = sync.Once{}
	selinuxEnabled = false
	selinuxRead = false
}

// IsSELinuxEnabled reports whether SELinux is active on the host, either in
// enforcing or permissive mode (INT-17). In permissive mode relabeling does
// not block operations, and volumes still need :Z/:z labels so that switching
// the system to enforcing later does not break them.
func IsSELinuxEnabled() bool {
	selinuxOnce.Do(func() {
		// The enforce file exists whenever SELinux is mounted and enabled;
		// its content is "1" for enforcing and "0" for permissive.
		if _, err := os.Stat("/sys/fs/selinux"); err != nil {
			return
		}
		data, err := os.ReadFile("/sys/fs/selinux/enforce")
		if err != nil {
			if os.IsNotExist(err) {
				// selinuxfs is mounted but exposes no enforce file (e.g. a
				// containerized view): SELinux is not usable in this context.
				return
			}
			// Present but unreadable: assume enabled.
			selinuxRead = true
			selinuxEnabled = true
			return
		}
		selinuxRead = true
		v := strings.TrimSpace(string(data))
		selinuxEnabled = v == "1" || v == "0"
	})
	return selinuxEnabled
}

// IsSELinuxAvailable reports whether SELinux is present on the host.
func IsSELinuxAvailable() bool {
	IsSELinuxEnabled()
	return selinuxRead
}
