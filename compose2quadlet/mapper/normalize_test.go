package mapper

import "testing"

// MAP-23: registry-qualified names and unresolved variables are untouched.
func TestNormalizeImage(t *testing.T) {
	tests := []struct{ in, want string }{
		{"nginx:latest", "docker.io/library/nginx:latest"},
		{"myorg/api:1", "docker.io/myorg/api:1"},
		{"localhost/foo:1", "localhost/foo:1"},
		{"my.registry.example:5000/app", "my.registry.example:5000/app"},
		{"docker.io/library/nginx", "docker.io/library/nginx"},
		{"FROM ${BASE}", "FROM ${BASE}"},
		{"$BASE", "$BASE"},
	}
	for _, tt := range tests {
		if got := normalizeImage(tt.in); got != tt.want {
			t.Errorf("normalizeImage(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
