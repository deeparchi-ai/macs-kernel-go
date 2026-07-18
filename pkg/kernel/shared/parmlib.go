package shared

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// PARMLIB is a YAML-backed parameter library.
// It maps z/OS PARMLIB members into a directory of .yaml files.
type PARMLIB struct {
	path string
}

// NewPARMLIB creates a PARMLIB loader rooted at path.
func NewPARMLIB(path string) *PARMLIB {
	return &PARMLIB{path: path}
}

// Path returns the PARMLIB directory path.
func (p *PARMLIB) Path() string {
	return p.path
}

// Load reads a member file and unmarshals it into dest.
// Member names are case-insensitive.
func (p *PARMLIB) Load(member string, dest interface{}) error {
	member = strings.ToUpper(strings.TrimSpace(member))
	if member == "" {
		return fmt.Errorf("parmlib: empty member name")
	}

	// Case-insensitive lookup: first try exact upper, then scan directory.
	candidate := filepath.Join(p.path, member+".yaml")
	if _, err := os.Stat(candidate); err != nil {
		entries, err := os.ReadDir(p.path)
		if err != nil {
			return fmt.Errorf("parmlib: cannot read %q: %w", p.path, err)
		}
		found := false
		for _, e := range entries {
			if strings.EqualFold(strings.TrimSuffix(e.Name(), ".yaml"), member) {
				candidate = filepath.Join(p.path, e.Name())
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("parmlib: member %q not found", member)
		}
	}

	data, err := os.ReadFile(candidate)
	if err != nil {
		return fmt.Errorf("parmlib: cannot read member %q: %w", member, err)
	}

	if err := yaml.Unmarshal(data, dest); err != nil {
		return fmt.Errorf("parmlib: invalid YAML in member %q: %w", member, err)
	}
	return nil
}

// List returns all member names without the .yaml suffix.
func (p *PARMLIB) List() ([]string, error) {
	entries, err := os.ReadDir(p.path)
	if err != nil {
		return nil, fmt.Errorf("parmlib: cannot read %q: %w", p.path, err)
	}
	var members []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(strings.ToLower(name), ".yaml") {
			members = append(members, strings.TrimSuffix(name, ".yaml"))
		}
	}
	return members, nil
}
