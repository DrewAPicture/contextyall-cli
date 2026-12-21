package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

func argsErr(cmd *cobra.Command, msg string) error {
	return &ExitError{Code: ExitUsage, Msg: msg, Usage: cmd.UseLine()}
}

func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return argsErr(cmd, fmt.Sprintf("%s takes no arguments", cmd.CommandPath()))
	}
	return nil
}

func rangeArgs(min, max int, what string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) < min {
			return argsErr(cmd, "missing "+what)
		}
		if max >= 0 && len(args) > max {
			return argsErr(cmd, fmt.Sprintf("too many arguments (got %d)", len(args)))
		}
		return nil
	}
}

func writeJSON(a *App, v any) error {
	enc := json.NewEncoder(a.Out)
	enc.SetEscapeHTML(false)
	if a.StdoutTTY {
		enc.SetIndent("", "  ")
	}
	a.wroteJSON = true
	return enc.Encode(v)
}

// checkKey applies the server's rules for entry keys, so mistakes are
// caught before a request.
func checkKey(key string) error {
	switch {
	case key == "":
		return usageErr("entry key is empty")
	case keyLen(key) > 255:
		return usageErr(fmt.Sprintf("entry key is %d characters; the limit is 255", keyLen(key)))
	case strings.ContainsFunc(key, func(r rune) bool { return r < 0x20 || r == 0x7f }):
		return usageErr(fmt.Sprintf("entry key %q contains a control character", key))
	case strings.HasSuffix(key, " "):
		return usageErr(fmt.Sprintf("entry key %q ends with a space", key))
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" {
			return usageErr(fmt.Sprintf("entry key %q has an empty segment (a leading, trailing or double slash)", key))
		}
		// The server would take these, but a proxy or URL library on the way
		// may resolve them, so the request could reach a different entry.
		if seg == "." || seg == ".." {
			return usageErr(fmt.Sprintf("entry key %q has a %q segment, which cyall can't send safely", key, seg))
		}
	}
	return nil
}

// keyLen counts a key as the server does: in UTF-16 code units.
func keyLen(key string) int { return len(utf16.Encode([]rune(key))) }

var extTypes = map[string]string{
	".json": "application/json",
	".md":   "text/markdown",
	".yaml": "application/yaml",
	".yml":  "application/yaml",
	".html": "text/html",
	".htm":  "text/html",
	".csv":  "text/csv",
	".txt":  "text/plain",
}

// typeForFile picks a content type from a file name's extension.
func typeForFile(name string) string {
	if t, ok := extTypes[strings.ToLower(filepath.Ext(name))]; ok {
		return t
	}
	return "text/plain"
}

// extForType picks a file extension for a content type, for edit's temp file.
func extForType(t string) string {
	switch {
	case t == "application/json" || strings.HasSuffix(t, "+json"):
		return ".json"
	case t == "text/markdown":
		return ".md"
	case t == "application/yaml" || t == "text/yaml":
		return ".yaml"
	case t == "text/html":
		return ".html"
	case t == "text/csv":
		return ".csv"
	}
	return ".txt"
}

// checkBody applies the server's body rules: UTF-8, and JSON types must parse.
func checkBody(body []byte, contentType, source string) error {
	if !utf8.Valid(body) {
		return usageErr(fmt.Sprintf("%s isn't valid UTF-8 text; entries can only hold UTF-8", source))
	}
	if isJSON(contentType) && !json.Valid(body) {
		var v any
		err := json.Unmarshal(body, &v)
		return usageErr(fmt.Sprintf("%s isn't valid JSON: %v", source, err))
	}
	return nil
}

func isJSON(t string) bool { return t == "application/json" || strings.HasSuffix(t, "+json") }

// prettyJSON indents JSON for a terminal. Numbers keep their exact text.
func prettyJSON(b []byte) []byte {
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		return b
	}
	return out.Bytes()
}
