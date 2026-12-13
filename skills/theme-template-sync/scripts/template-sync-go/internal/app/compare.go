package app

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"theme-template-sync/internal/syncengine"
	"theme-template-sync/internal/templatejson"
)

const compareHelp = `Usage: theme-template-sync compare --source-file FILE --target-file FILE
  [--mode template|section|field] [--section KEY] [--field custom_css]

Compare two local JSON or JSONC templates (up to 4 MiB each).
The default mode replaces the whole template in memory. Section and field
modes require --section. Field mode also requires --field custom_css.
Reports paths only. No Shopify calls, output files or executable plan.
`

func runCompare(args []string, stdout, stderr io.Writer, caller string) int {
	flags := flag.NewFlagSet("compare", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	values := make(map[string]string)
	for _, name := range []string{"source-file", "target-file", "mode", "section", "field"} {
		flags.Func(name, "", func(value string) error {
			if _, exists := values[name]; exists || value == "" {
				return errors.New("duplicate or empty argument")
			}
			values[name] = value
			return nil
		})
	}
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		if _, err := io.WriteString(stdout, compareHelp); err != nil {
			return 1
		}
		return 0
	}
	fail := func(message string) int {
		return renderFailure(stdout, stderr, 2, FailureUsage, message)
	}
	if err != nil || flags.NArg() != 0 || values["source-file"] == "" || values["target-file"] == "" {
		return fail("provide --source-file and --target-file once each with only the scope flags listed in compare --help")
	}
	scope := syncengine.Scope{
		Mode: syncengine.Mode(values["mode"]), SectionKey: values["section"], Field: values["field"],
	}
	if scope.Mode == "" {
		scope.Mode = syncengine.ModeTemplate
	}
	if scope.Validate() != nil {
		return fail("choose a valid scope from compare --help")
	}

	source, first, err := localTemplate(caller, values["source-file"])
	if err != nil {
		return fail("source: " + err.Error())
	}
	target, second, err := localTemplate(caller, values["target-file"])
	if err != nil {
		return fail("target: " + err.Error())
	}
	if os.SameFile(first, second) {
		return fail("choose two different template files")
	}
	planned, err := syncengine.Transform(source, target, scope)
	if err != nil {
		if scope.Mode == syncengine.ModeField {
			return fail("field mode requires the section and a custom_css string array in both templates")
		}
		return fail("check the source section and the resulting order length")
	}
	diff, err := syncengine.Compare(target, planned)
	if err != nil {
		return fail("cannot compare templates")
	}
	status := "DIFFERENCES"
	if diff.Empty() {
		status = "MATCH"
	}
	result := map[string]any{
		"command": "compare", "local_only": true, "status": status, "scope": scope,
		"added_paths": localPaths(diff.Added), "removed_paths": localPaths(diff.Removed),
		"changed_paths": localPaths(diff.Changed), "order_changed": diff.Order.Changed,
		"has_removal": diff.HasRemoval(),
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		_, _ = fmt.Fprintln(stderr, "writing comparison failed")
		return 1
	}
	return 0
}

func localPaths(changes []syncengine.Change) []string {
	paths := make([]string, len(changes))
	for i, change := range changes {
		paths[i] = change.Path
	}
	return paths
}

const maxLocalBytes = 4 << 20

var restrictedName = regexp.MustCompile(`(?i)(^|/)(\.env[^/]*|\.ssh|\.git|\.runtime)(/|$)|(^|[./_-])(credentials?|secrets?|private[-_]?key|cookies?|token)([./_-]|$)`)

func localTemplate(caller, name string) (templatejson.Document, os.FileInfo, error) {
	var empty templatejson.Document
	invalid := errors.New("choose a readable, non-sensitive regular .json or .jsonc file without a file symlink")
	path, err := resolveCallerPath(caller, name, true)
	ext := strings.ToLower(filepath.Ext(path))
	if err != nil || (ext != ".json" && ext != ".jsonc") || restrictedName.MatchString(filepath.ToSlash(path)) {
		return empty, nil, invalid
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return empty, nil, invalid
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || restrictedName.MatchString(filepath.ToSlash(resolved)) {
		return empty, nil, invalid
	}
	file, err := os.Open(resolved)
	if err != nil {
		return empty, nil, invalid
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return empty, nil, invalid
	}
	data, err := io.ReadAll(io.LimitReader(file, maxLocalBytes+1))
	if err != nil {
		return empty, nil, invalid
	}
	if len(data) > maxLocalBytes {
		return empty, nil, errors.New("template exceeds 4 MiB")
	}
	if !utf8.Valid(data) {
		return empty, nil, errors.New("template must be UTF-8")
	}
	doc, err := parseAndValidateTemplate(data, "local")
	if err != nil {
		return empty, nil, errors.New("check template JSON syntax, duplicate keys, sections and order")
	}
	return doc, opened, nil
}
