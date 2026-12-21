// Package config loads and saves cyall's profiles, finds the per-repo
// .cyall.toml, and resolves which host, project and key a command uses.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Profile is a named host and project. Its key lives in the credential store.
type Profile struct {
	Host    string `toml:"host"`
	Project string `toml:"project"`
}

// File is config.toml.
type File struct {
	Current  string             `toml:"current,omitempty"`
	Profiles map[string]Profile `toml:"profiles,omitempty"`
}

// RepoFile is a .cyall.toml. It may only name a profile or a project:
// a committed file must never be able to point the CLI at another server.
type RepoFile struct {
	Profile string `toml:"profile,omitempty"`
	Project string `toml:"project,omitempty"`
	Path    string `toml:"-"`
}

// RepoFileName is the per-repository file's name.
const RepoFileName = ".cyall.toml"

var (
	profileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	projectKey  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
)

// ValidProfileName reports whether s can name a profile.
func ValidProfileName(s string) bool { return profileName.MatchString(s) }

// ValidProjectKey mirrors the server's PROJECT_KEY_PATTERN.
func ValidProjectKey(s string) bool { return projectKey.MatchString(s) }

// Dir is the folder holding config.toml: $XDG_CONFIG_HOME/cyall when set,
// else the OS config folder (os.UserConfigDir). CYALL_CONFIG_DIR overrides
// both, mainly for tests.
func Dir() (string, error) {
	if d := os.Getenv("CYALL_CONFIG_DIR"); d != "" {
		return d, nil
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "cyall"), nil
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "cyall"), nil
}

// Path is the full path of config.toml.
func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.toml"), nil
}

// Load reads config.toml. A missing file is an empty config.
func Load() (*File, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	f := &File{Profiles: map[string]Profile{}}
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	if err := toml.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	if f.Profiles == nil {
		f.Profiles = map[string]Profile{}
	}
	return f, nil
}

// Save writes config.toml atomically, readable by the user only.
func (f *File) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := toml.Marshal(f)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".config-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil && !isWindows() {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

// Names lists profile names, sorted.
func (f *File) Names() []string {
	out := make([]string, 0, len(f.Profiles))
	for n := range f.Profiles {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// FindRepoFile walks up from dir looking for .cyall.toml, stopping after the
// user's home folder (or the filesystem root). Returns nil when none is found.
func FindRepoFile(dir string) (*RepoFile, error) {
	home, _ := os.UserHomeDir()
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	for {
		p := filepath.Join(dir, RepoFileName)
		data, err := os.ReadFile(p)
		if err == nil {
			return parseRepoFile(p, data)
		}
		// A .cyall.toml we can't read, or a folder by that name, in some
		// ancestor (a shared folder, say) shouldn't break every command.
		if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) && !isDirErr(p) {
			return nil, err
		}
		parent := filepath.Dir(dir)
		if parent == dir || (home != "" && samePath(dir, home)) {
			return nil, nil
		}
		dir = parent
	}
}

func parseRepoFile(path string, data []byte) (*RepoFile, error) {
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for k := range raw {
		if k != "profile" && k != "project" {
			return nil, fmt.Errorf("%s: unknown setting %q (only profile and project are allowed)", path, k)
		}
	}
	rf := &RepoFile{Path: path}
	if err := toml.Unmarshal(data, rf); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if rf.Profile != "" && !ValidProfileName(rf.Profile) {
		return nil, fmt.Errorf("%s: invalid profile name %q", path, rf.Profile)
	}
	if rf.Project != "" && !ValidProjectKey(rf.Project) {
		return nil, fmt.Errorf("%s: invalid project key %q", path, rf.Project)
	}
	return rf, nil
}

func samePath(a, b string) bool {
	if isWindows() {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// NormalizeHost trims a host to scheme://host[:port][/path] with no trailing
// slash, adding https:// when no scheme is given.
func NormalizeHost(h string) (string, error) {
	h = strings.TrimSpace(h)
	if h == "" {
		return "", errors.New("host is empty")
	}
	if !strings.Contains(h, "://") {
		h = "https://" + h
	}
	if !strings.HasPrefix(h, "https://") && !strings.HasPrefix(h, "http://") {
		return "", fmt.Errorf("host %q must use http or https", h)
	}
	return strings.TrimRight(h, "/"), nil
}

func isDirErr(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
