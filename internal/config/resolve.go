package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/zalando/go-keyring"
)

// KeyringService is the credential store's service name for cyall keys.
const KeyringService = "cyall"

var (
	// cyall_<16-character public id>_<43 base58 characters>: keys issued by
	// the admin API (server 1.1.0 and later).
	keyFormat = regexp.MustCompile(`^cyall_([A-Za-z0-9]{16})_[1-9A-HJ-NP-Za-km-z]{43}$`)
	// cyall_<43 base64url characters>: keys from before public ids. They
	// still work on every server.
	legacyKeyFormat = regexp.MustCompile(`^cyall_[A-Za-z0-9_-]{43}$`)
)

// ValidKey reports whether s looks like a ContextY'all API key, in either
// the current or the legacy format.
func ValidKey(s string) bool { return keyFormat.MatchString(s) || legacyKeyFormat.MatchString(s) }

// PublicID returns the public id a current-format key carries, or "".
func PublicID(s string) string {
	if m := keyFormat.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// KeyPrefix is the part of a key that's safe to show. For a current-format
// key that's "cyall_" and its public id, which the admin API also lists; for
// a legacy key, its first 12 characters. Anything that isn't a valid key
// (a mistyped CYALL_KEY, say) is never shown at all, since it might be a
// short secret of some other kind.
func KeyPrefix(s string) string {
	if id := PublicID(s); id != "" {
		return "cyall_" + id + "_…"
	}
	if legacyKeyFormat.MatchString(s) {
		return s[:12] + "…"
	}
	return "(not a valid key)"
}

// HasKeyText reports whether s contains the start of an API key.
func HasKeyText(s string) bool { return strings.Contains(strings.ToLower(s), "cyall_") }

var (
	// longRun matches cyall_ and at least as many characters as a whole key
	// has, in either format. It's longer than anything KeyPrefix returns.
	longRun = regexp.MustCompile(`cyall_[A-Za-z0-9_-]{43,}`)
	// currentKey finds a current-format key inside a longer run.
	currentKey = regexp.MustCompile(`cyall_[A-Za-z0-9]{16}_[1-9A-HJ-NP-Za-km-z]{43}`)
	// innerCapital is a capital letter in the middle of a word.
	innerCapital = regexp.MustCompile(`[a-z0-9][A-Z]`)
)

// RedactKeys hides any whole API key in s. Messages repeat what the user
// typed, and that can be a key given in the wrong place. They also name
// entries and files, such as the copy edit keeps, and those must stay
// readable. A current-format key is known by its shape. Anything else that
// long is taken for a key when its letters look random: at least three
// capitals in the middle of words, which about 1 random legacy key in 70,000
// lacks and names like cyall_cli_2026-12-23-PR-42-Release-notes don't have.
func RedactKeys(s string) string {
	return longRun.ReplaceAllStringFunc(s, func(m string) string {
		if currentKey.MatchString(m) || len(innerCapital.FindAllString(m, 3)) == 3 {
			return "cyall_…"
		}
		return m
	})
}

// ErrNoCredentialStore means the OS has no usable credential store.
var ErrNoCredentialStore = errors.New("no OS credential store is available")

// GetKey reads a profile's key from the OS credential store.
// Returns "" with no error when the profile has no key saved.
func GetKey(profile string) (string, error) {
	k, err := keyring.Get(KeyringService, profile)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNoCredentialStore, err)
	}
	return k, nil
}

// SetKey saves a profile's key in the OS credential store.
func SetKey(profile, key string) error {
	if err := keyring.Set(KeyringService, profile, key); err != nil {
		return fmt.Errorf("%w: %v", ErrNoCredentialStore, err)
	}
	return nil
}

// DeleteKey removes a profile's key. A key that isn't there is not an error.
func DeleteKey(profile string) error {
	err := keyring.Delete(KeyringService, profile)
	if err == nil || errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return fmt.Errorf("%w: %v", ErrNoCredentialStore, err)
}

// Overrides are the values given on the command line ("" = not given).
type Overrides struct {
	Profile string
	Host    string
	Project string
}

// Resolved is what a command runs with, and where each value came from.
type Resolved struct {
	Profile, ProfileFrom string
	Host, HostFrom       string
	Project, ProjectFrom string
	Key, KeyFrom         string
	// KeyNote, when set, says why no saved key was used (the host isn't
	// the profile's own, say), for "no API key" errors.
	KeyNote  string
	RepoFile *RepoFile
}

// Resolve picks the profile, host, project and key for a command. Each comes
// from the first of: flags, environment (CYALL_*), the nearest .cyall.toml
// (profile and project only), the profile in config.toml and its key in the
// credential store, then the current profile.
func Resolve(f *File, o Overrides, cwd string, needKey bool) (*Resolved, error) {
	r := &Resolved{}
	rf, err := FindRepoFile(cwd)
	if err != nil {
		return nil, err
	}
	r.RepoFile = rf

	pick := func(dst, from *string, vals ...[2]string) {
		for _, v := range vals {
			if v[0] != "" {
				*dst, *from = v[0], v[1]
				return
			}
		}
	}
	repoProfile, repoProject, repoSrc := "", "", ""
	if rf != nil {
		repoProfile, repoProject, repoSrc = rf.Profile, rf.Project, rf.Path
	}
	pick(&r.Profile, &r.ProfileFrom,
		[2]string{o.Profile, "--profile"},
		[2]string{os.Getenv("CYALL_PROFILE"), "CYALL_PROFILE"},
		[2]string{repoProfile, repoSrc},
		[2]string{f.Current, "current profile"},
	)
	var prof Profile
	var missingProfile error
	if r.Profile != "" {
		p, ok := f.Profiles[r.Profile]
		if !ok {
			missingProfile = fmt.Errorf("profile %q (from %s) doesn't exist; run cyall profile ls, or cyall login --profile %s", r.Profile, r.ProfileFrom, r.Profile)
			// A profile asked for by name must exist. One named by a
			// .cyall.toml is only a default: on a machine without it (CI,
			// say), the environment can supply everything instead.
			if r.ProfileFrom == "--profile" || r.ProfileFrom == "CYALL_PROFILE" {
				return nil, missingProfile
			}
			r.Profile, r.ProfileFrom = "", ""
		}
		prof = p
	}
	profSrc := ""
	if r.Profile != "" {
		profSrc = "profile " + r.Profile
	}
	pick(&r.Host, &r.HostFrom,
		[2]string{o.Host, "--host"},
		[2]string{os.Getenv("CYALL_HOST"), "CYALL_HOST"},
		[2]string{prof.Host, profSrc},
	)
	pick(&r.Project, &r.ProjectFrom,
		[2]string{o.Project, "--project"},
		[2]string{os.Getenv("CYALL_PROJECT"), "CYALL_PROJECT"},
		[2]string{repoProject, repoSrc},
		[2]string{prof.Project, profSrc},
	)
	if r.Host != "" {
		h, err := NormalizeHost(r.Host)
		if err != nil {
			return nil, err
		}
		r.Host = h
	}
	if r.Project != "" && !ValidProjectKey(r.Project) {
		return nil, fmt.Errorf("invalid project key %q (from %s)", r.Project, r.ProjectFrom)
	}

	if missingProfile != nil && (r.Host == "" || (needKey && strings.TrimSpace(os.Getenv("CYALL_KEY")) == "")) {
		return nil, missingProfile
	}

	if k := strings.TrimSpace(os.Getenv("CYALL_KEY")); k != "" {
		r.Key, r.KeyFrom = k, "CYALL_KEY"
	} else if r.Profile != "" && needKey && r.HostFrom != profSrc && !sameHost(r.Host, prof.Host) {
		// A profile's saved key goes only to the profile's own server, so
		// --host or CYALL_HOST pointed elsewhere can't collect it.
		r.KeyNote = fmt.Sprintf("profile %s's saved key is only sent to %s, not to %s (from %s); set CYALL_KEY to use another key there", r.Profile, prof.Host, r.Host, r.HostFrom)
	} else if r.Profile != "" && needKey {
		k, err := GetKey(r.Profile)
		if err != nil {
			return nil, fmt.Errorf("reading the key for profile %s: %w (set CYALL_KEY instead)", r.Profile, err)
		}
		if k != "" {
			r.Key, r.KeyFrom = k, "credential store"
		}
	}
	return r, nil
}

// sameHost compares two hosts after normalizing them. A host that doesn't
// normalize matches nothing.
func sameHost(a, b string) bool {
	na, err := NormalizeHost(a)
	if err != nil {
		return false
	}
	nb, err := NormalizeHost(b)
	if err != nil {
		return false
	}
	return strings.EqualFold(na, nb)
}
