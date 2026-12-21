package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DrewAPicture/contextyall-cli/internal/api"
	"github.com/spf13/cobra"
)

func newEditCmd(a *App) *cobra.Command {
	var ctypeFlag string
	var force bool
	cmd := &cobra.Command{
		Use:   "edit <key>",
		Short: "Edit an entry in your editor",
		Long: `Open an entry in your editor and save it back when you close it.

The editor is $VISUAL, else $EDITOR, else notepad on Windows and vi elsewhere.
For editors that return at once, include their wait flag: EDITOR="code --wait".

edit only saves if nobody changed the entry while you were editing. If someone
did, nothing is overwritten: you can merge their version with yours, save
your copy to a file, or overwrite theirs. A key that doesn't exist yet starts
from an empty file and is created on save. Closing the editor without changes
saves nothing.`,
		Example: `  cyall edit roadmap
  cyall edit notes/new-idea --type text/markdown
  EDITOR="code --wait" cyall edit config`,
		Args:              rangeArgs(1, 1, "entry key"),
		ValidArgsFunction: completeKeys(a),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := args[0]
			if err := checkKey(key); err != nil {
				return err
			}
			if !a.Interactive() {
				return &ExitError{Code: ExitUsage, Msg: "edit needs a terminal; use cyall get and cyall put --if-match in scripts"}
			}
			c, _, err := a.client()
			if err != nil {
				return err
			}
			return a.edit(c, key, ctypeFlag, force)
		},
	}
	cmd.Flags().StringVarP(&ctypeFlag, "type", "t", "", "content type for a new entry (default: text/plain)")
	cmd.Flags().BoolVar(&force, "force", false, "save even if someone changed the entry meanwhile")
	return cmd
}

func (a *App) edit(c *api.Client, key, ctypeFlag string, force bool) error {
	ctx, cancel := a.ctx()
	e, err := c.Get(ctx, key)
	cancel()
	var ae *api.Error
	isNew := false
	switch {
	case err == nil:
	case errors.As(err, &ae) && ae.Status == 404 && ae.Code == "not_found":
		isNew = true
		ct := ctypeFlag
		if ct == "" {
			ct = "text/plain"
		}
		e = &api.Entry{Meta: api.Meta{Key: key, ContentType: ct}}
		a.infof("%s doesn't exist yet; it will be created when you save.", key)
	default:
		return apiErr(err, key)
	}
	typeChanged := false
	if ctypeFlag != "" && !isNew && ctypeFlag != e.ContentType {
		typeChanged = true
		a.infof("Changing %s's content type from %s to %s.", key, e.ContentType, ctypeFlag)
		e.ContentType = ctypeFlag
	}

	dir, err := os.MkdirTemp("", "cyall-edit-")
	if err != nil {
		return err
	}
	// Only safe characters, so the name stays inside dir on every OS.
	base := strings.Map(func(r rune) rune {
		if r < 0x80 && (r == '.' || r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return r
		}
		return '_'
	}, key)
	// Keys run to 255 characters; keep the name well inside NAME_MAX and
	// Windows' MAX_PATH. The end of the key is the most telling part.
	if len(base) > 80 {
		base = base[len(base)-80:]
	}
	path := filepath.Join(dir, base+extForType(e.ContentType))
	keepFile := false
	defer func() {
		if !keepFile {
			os.RemoveAll(dir)
		}
	}()
	if err := os.WriteFile(path, e.Body, 0o600); err != nil {
		return err
	}
	// keep leaves the user's copy in place and names it in the error.
	keep := func(err error) error {
		keepFile = true
		// Execute prints only an ExitError's Msg, so put the path there
		// rather than in a wrapper it would drop.
		var ee *ExitError
		if errors.As(err, &ee) {
			cp := *ee
			cp.Msg = fmt.Sprintf("%s (your copy is in %s)", ee.Msg, path)
			return &cp
		}
		return fmt.Errorf("%w (your copy is in %s)", err, path)
	}
	original := e.Body
	etag := e.ETag
	merging := false
	reopen := true

	for {
		if reopen {
			if err := a.RunEditor(path); err != nil {
				return keep(err)
			}
		}
		reopen = true
		body, err := os.ReadFile(path)
		if err != nil {
			return keep(err)
		}
		if bytes.Equal(body, original) && merging {
			keepFile = true
			return &ExitError{Code: ExitConflict, Msg: fmt.Sprintf("%s not saved; the merge is in %s", key, path)}
		}
		if bytes.Equal(body, original) && !isNew && !typeChanged {
			a.infof("No changes; %s not saved.", key)
			return nil
		}
		if isNew && len(body) == 0 {
			a.infof("Empty file; %s not created.", key)
			return nil
		}
		if err := checkBody(body, e.ContentType, "your edit"); err != nil {
			ans, perr := a.prompt(fmt.Sprintf("%s\n[e]dit again or [a]bort (keeps your copy)?", err.Error()), "e")
			if perr != nil {
				return keep(perr)
			}
			if strings.HasPrefix(strings.ToLower(ans), "e") {
				continue
			}
			keepFile = true
			return &ExitError{Code: ExitUsage, Msg: fmt.Sprintf("not saved; your copy is in %s", path)}
		}

		opts := api.PutOptions{IfMatch: etag, Create: isNew}
		if force {
			opts = api.PutOptions{}
		}
		ctx, cancel := a.ctx()
		m, created, err := c.Put(ctx, key, body, e.ContentType, opts)
		cancel()
		if err == nil {
			if created {
				a.infof("Created %s (v%d)", key, m.Version)
			} else {
				a.infof("Updated %s (v%d → v%d)", key, m.Version-1, m.Version)
			}
			if a.jsonOut {
				return writeJSON(a, m)
			}
			return nil
		}
		if !errors.As(err, &ae) || ae.Status != 412 {
			return keep(apiErr(err, key))
		}

		// Someone saved first. Fetch their version and let the user decide.
		ctx, cancel = a.ctx()
		theirs, gerr := c.Get(ctx, key)
		cancel()
		if gerr != nil && !(errors.As(gerr, &ae) && ae.Status == 404) {
			return keep(apiErr(gerr, key))
		}
		desc := "deleted it"
		if theirs != nil {
			desc = fmt.Sprintf("saved v%d", theirs.Version)
		}
		ans, perr := a.prompt(fmt.Sprintf("Someone %s while you were editing %s. Nothing was overwritten.\n[m]erge by hand, [s]ave your copy to a file, [o]verwrite theirs, or [a]bort?", desc, key), "m")
		if perr != nil {
			return keep(perr)
		}
		switch strings.ToLower(strings.TrimSpace(ans)) {
		case "o", "overwrite":
			// Save the copy as it is, without reopening the editor.
			force = true
			reopen = false
			continue
		case "s", "save":
			keepFile = true
			a.infof("Your copy is in %s", path)
			return &ExitError{Code: ExitConflict, Msg: fmt.Sprintf("%s not saved: it was changed by someone else", key)}
		case "a", "abort":
			keepFile = true
			return &ExitError{Code: ExitConflict, Msg: fmt.Sprintf("%s not saved; your copy is in %s", key, path)}
		default: // merge
			var theirBody []byte
			label := "deleted"
			if theirs != nil {
				theirBody = theirs.Body
				label = fmt.Sprintf("theirs (v%d)", theirs.Version)
				etag = theirs.ETag
				isNew = false
			} else {
				etag = ""
				isNew = true
			}
			merged := conflictMarkers(body, theirBody, label)
			// Write the merge beside the copy, then replace it, so a failed
			// write can't truncate the user's edits.
			tmp := path + ".merge"
			if err := os.WriteFile(tmp, merged, 0o600); err != nil {
				os.Remove(tmp)
				return keep(err)
			}
			if err := os.Rename(tmp, path); err != nil {
				os.Remove(tmp)
				return keep(err)
			}
			original = merged
			merging = true
			a.infof("Reopening with both versions. Keep what you want, remove the markers, save and close.")
		}
	}
}

func conflictMarkers(yours, theirs []byte, theirLabel string) []byte {
	var b bytes.Buffer
	nl := func(x []byte) {
		b.Write(x)
		if len(x) > 0 && x[len(x)-1] != '\n' {
			b.WriteByte('\n')
		}
	}
	b.WriteString("<<<<<<< yours\n")
	nl(yours)
	b.WriteString("=======\n")
	nl(theirs)
	b.WriteString(">>>>>>> " + theirLabel + "\n")
	return b.Bytes()
}
