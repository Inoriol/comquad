package pseudo

// Option configures the pseudo-quadlet generator.
type Option func(*config)

type config struct {
	podmanPath string
	shellPath  string
}

func defaultConfig() *config {
	return &config{
		podmanPath: "/usr/bin/podman",
		shellPath:  "/bin/sh",
	}
}

// WithPodmanPath sets the podman binary used in generated ExecStart/ExecStop
// lines (default /usr/bin/podman). Set it when podman is installed outside
// /usr/bin, e.g. NixOS or Homebrew layouts (C2Q-21).
func WithPodmanPath(path string) Option {
	return func(c *config) { c.podmanPath = path }
}

// WithShellPath sets the shell used when a secret driver source must be read
// through the process environment (default /bin/sh).
func WithShellPath(path string) Option {
	return func(c *config) { c.shellPath = path }
}
