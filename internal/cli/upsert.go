package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/DrewAPicture/cyall-cli/internal/api"
	"github.com/spf13/cobra"
)

func newUpsertCmd(a *App) *cobra.Command {
	var match, value, onInsert, ifMatch string
	cmd := &cobra.Command{
		Use:   "upsert <key> [file] --match <field>",
		Short: "Add or update one item in a JSON array",
		Long: `Add one item to an entry that holds a JSON array, or update the item that's
already there, without reading or resending the rest.

The item is a JSON object from a file, from stdin (pass - or pipe it in), or
from --value. --match names the field that identifies it, such as email or id.
The first item in the array with the same value there gets the fields you
send, and keeps its others. If there's none, the item is added at the end. A
missing entry is created.

--on-insert gives fields to store only when the item is new, such as the date
it was added. Values are compared exactly, so Ada@example.com and
ada@example.com are different items.

Upserts sent at the same time are applied one after another, so no item is
lost. If two set the same field of the same item, the later one wins; use
--if-match to change only the version you've read.

The server must support upserts: ContextY'all 1.2.0 and older don't.`,
		Example: `  cyall upsert contacts --match email --value '{"email":"ada@example.com","name":"Ada"}'
  cyall upsert deploys deploy.json --match id
  cyall upsert contacts ada.json --match email --on-insert '{"added":"2026-01-15"}'
  jq -c '{id, status}' run.json | cyall upsert runs --match id`,
		Args:              rangeArgs(1, 2, "entry key"),
		ValidArgsFunction: completeKeys(a),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := args[0]
			if err := checkKey(key); err != nil {
				return err
			}
			if err := checkIfMatch(cmd); err != nil {
				return err
			}
			if match == "" {
				return argsErr(cmd, "missing --match: name the field that identifies an item, such as email or id")
			}
			var body []byte
			source := "stdin"
			switch {
			case cmd.Flags().Changed("value"):
				if len(args) == 2 {
					return argsErr(cmd, "give a file or --value, not both")
				}
				body, source = []byte(value), "--value"
			case len(args) == 2 && args[1] != "-":
				b, err := os.ReadFile(args[1])
				if err != nil {
					return &ExitError{Code: ExitUsage, Msg: err.Error()}
				}
				body, source = b, args[1]
			default:
				if len(args) < 2 && a.StdinTTY {
					return argsErr(cmd, "no item: give a file, --value, or pipe it in")
				}
				b, err := io.ReadAll(a.In)
				if err != nil {
					return err
				}
				body = b
			}
			item, err := checkObject(body, source)
			if err != nil {
				return err
			}
			if _, ok := item[match]; !ok {
				return usageErr(fmt.Sprintf("%s has no %q field, which --match names", source, match))
			}
			u := api.Upsert{Match: match, Set: body}
			if cmd.Flags().Changed("on-insert") {
				if _, err := checkObject([]byte(onInsert), "--on-insert"); err != nil {
					return err
				}
				u.SetOnInsert = json.RawMessage(onInsert)
			}
			c, _, err := a.client()
			if err != nil {
				return err
			}
			ctx, cancel := a.ctx()
			defer cancel()
			m, created, err := c.Upsert(ctx, key, u, ifMatch)
			if err != nil {
				return upsertErr(apiErr(err, key), key, match)
			}
			if a.jsonOut {
				return writeJSON(a, m)
			}
			switch {
			case created:
				a.infof("Created %s with 1 item (v%d)", key, m.Version)
			case m.Inserted:
				a.infof("Added an item to %s (v%d → v%d)", key, m.Version-1, m.Version)
			default:
				a.infof("Updated an item in %s (v%d → v%d)", key, m.Version-1, m.Version)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVarP(&match, "match", "m", "", "the field that identifies an item (required)")
	f.StringVar(&value, "value", "", "use this JSON object as the item")
	f.StringVar(&onInsert, "on-insert", "", "a JSON object of fields to store only if the item is new")
	f.StringVar(&ifMatch, "if-match", "", "only change the version with this ETag")
	return cmd
}

// checkObject checks that body is a JSON object the server will take, and
// returns its fields.
func checkObject(body []byte, source string) (map[string]json.RawMessage, error) {
	if err := checkBody(body, "application/json", source); err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, usageErr(source + " must be a JSON object, such as {\"id\": 1}")
	}
	return fields, nil
}

// upsertErr rewords the errors that mean something else for an upsert.
func upsertErr(err error, key, match string) error {
	var x *ExitError
	if !errors.As(err, &x) || x.API == nil {
		return err
	}
	switch x.API.Code {
	case "not_found":
		// An upsert creates a missing entry, so the entry isn't what's missing.
		x.Msg = "the server doesn't know this request: the key belongs to another project, or the server is too old for upserts (ContextY'all 1.2.0 or older)"
	case "not_an_array":
		x.Msg = key + " isn't a JSON array: upsert needs a list stored with a JSON content type"
	case "invalid_upsert":
		x.Msg = fmt.Sprintf("the server refused the item: %q must be a non-empty string or a whole number (send ids of 16 digits or more as strings)", match)
	case "entry_too_large":
		x.Msg = key + " would be larger than the server allows"
	}
	return err
}
