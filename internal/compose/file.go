package compose

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// File is the in-memory representation of a wpm-compose.yml.
type File struct {
	Name     string             `yaml:"name"`
	Version  string             `yaml:"version"`
	Services map[string]Service `yaml:"services"`

	// Dir is the directory that contains the compose file.
	// Relative paths in working_dir are resolved against it.
	Dir string `yaml:"-"`
}

type Service struct {
	Command    string   `yaml:"command"`
	Args       []string `yaml:"args"`
	WorkingDir string   `yaml:"working_dir"`
	Env        EnvVars  `yaml:"environment"`
}

// EnvVars supports both list (- KEY=VALUE) and map (KEY: VALUE) formats.
type EnvVars map[string]string

func (e *EnvVars) UnmarshalYAML(value *yaml.Node) error {
	*e = make(EnvVars)
	switch value.Kind {
	case yaml.MappingNode:
		var m map[string]string
		if err := value.Decode(&m); err != nil {
			return err
		}
		for k, v := range m {
			(*e)[k] = v
		}
	case yaml.SequenceNode:
		var list []string
		if err := value.Decode(&list); err != nil {
			return err
		}
		for _, item := range list {
			parts := strings.SplitN(item, "=", 2)
			if len(parts) == 2 {
				(*e)[parts[0]] = parts[1]
			} else {
				(*e)[parts[0]] = ""
			}
		}
	default:
		return fmt.Errorf("environment must be a list or map")
	}
	return nil
}

// Load reads and parses a compose file.
func Load(path string) (*File, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var f File
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(f.Services) == 0 {
		return nil, fmt.Errorf("%s: no services defined", path)
	}
	f.Dir = filepath.Dir(abs)

	// Default project name = filename without extension.
	if f.Name == "" {
		base := filepath.Base(abs)
		f.Name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if strings.TrimSpace(f.Name) == "" {
		return nil, fmt.Errorf("%s: project name cannot be empty", path)
	}
	for name, svc := range f.Services {
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("%s: service name cannot be empty", path)
		}
		if strings.TrimSpace(svc.Command) == "" {
			return nil, fmt.Errorf("%s: service %q requires command", path, name)
		}
	}
	return &f, nil
}

// ProcName returns the wpm process name for a service.
// Format: <project>-<service>, e.g. "myproject-nacos".
func (f *File) ProcName(service string) string {
	return f.Name + "-" + service
}

// ResolveWorkingDir returns the absolute working directory for a service.
// Relative paths are resolved relative to the compose file's directory.
func (f *File) ResolveWorkingDir(svc Service) string {
	wd := svc.WorkingDir
	if wd == "" {
		return f.Dir
	}
	if filepath.IsAbs(wd) {
		return wd
	}
	return filepath.Join(f.Dir, wd)
}
