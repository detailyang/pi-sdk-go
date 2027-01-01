// SPDX-License-Identifier: MIT

package oppi

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Pi-in-Go/PiG/internal/orderedjson"
)

// rename is one argument name that models trained on other harnesses send, and the name the tool takes.
type rename struct{ from, to string }

var (
	pathNames  = []rename{{"file_path", "path"}, {"filePath", "path"}, {"filename", "path"}, {"file", "path"}, {"absolute_path", "path"}}
	bashNames  = []rename{{"cmd", "command"}, {"script", "command"}, {"timeout_seconds", "timeout"}, {"timeoutSeconds", "timeout"}, {"timeout_sec", "timeout"}}
	readNames  = append(slices.Clone(pathNames), rename{"start_line", "offset"}, rename{"line", "offset"}, rename{"lines", "limit"}, rename{"max_lines", "limit"})
	writeNames = append(slices.Clone(pathNames), rename{"contents", "content"}, rename{"text", "content"}, rename{"data", "content"})
	editNames  = []rename{{"old_string", "oldText"}, {"new_string", "newText"}, {"old_str", "oldText"}, {"new_str", "newText"}, {"old", "oldText"}, {"new", "newText"}}
)

// parameter is an argument of a tool, as the error for a missing one lists it.
type parameter struct {
	name, kind string
	required   bool
}

// renameArguments gives the members of the object raw the names the tool takes. Anything but an object is left to the validator.
func renameArguments(raw json.RawMessage, names []rename) json.RawMessage {
	args, err := orderedjson.Parse(raw)
	if err != nil {
		return raw
	}
	changed := false
	for _, name := range names {
		value, ok := args.Get(name.from)
		if !ok {
			continue
		}
		if _, taken := args.Get(name.to); !taken {
			args.Set(name.to, value)
		}
		args.Delete(name.from)
		changed = true
	}
	if !changed {
		return raw
	}
	out, err := args.MarshalJSON()
	if err != nil {
		return raw
	}
	return out
}

// requireArguments names every parameter when a required one is missing; the validator names only the missing one.
func requireArguments(tool string, raw json.RawMessage, parameters []parameter) (json.RawMessage, error) {
	var given map[string]json.RawMessage
	if json.Unmarshal(raw, &given) != nil || given == nil {
		return raw, nil
	}
	var missing, unknown, takes []string
	for _, p := range parameters {
		need := "optional"
		if p.required {
			need = "required"
			if _, ok := given[p.name]; !ok {
				missing = append(missing, strconv.Quote(p.name))
			}
		}
		takes = append(takes, fmt.Sprintf("%s (%s, %s)", p.name, p.kind, need))
	}
	if len(missing) == 0 {
		return raw, nil
	}
	for name := range given {
		if !slices.ContainsFunc(parameters, func(p parameter) bool { return p.name == name }) {
			unknown = append(unknown, strconv.Quote(name))
		}
	}
	message := fmt.Sprintf("%s: missing required argument %s.", tool, strings.Join(missing, ", "))
	if len(unknown) > 0 {
		slices.Sort(unknown)
		message += fmt.Sprintf(" Unknown argument %s.", strings.Join(unknown, ", "))
	}
	return nil, fmt.Errorf("%s %s takes: %s.", message, tool, strings.Join(takes, ", "))
}

func prepareBash(raw json.RawMessage) (json.RawMessage, error) {
	raw = renameArguments(raw, bashNames)
	if args, err := orderedjson.Parse(raw); err == nil {
		value, _ := args.Get("timeout")
		var text string
		if json.Unmarshal(value, &text) == nil && text != "" {
			if seconds, err := strconv.ParseFloat(text, 64); err == nil && json.Valid([]byte(text)) && seconds > 0 {
				args.Set("timeout", json.RawMessage(text))
				if out, err := args.MarshalJSON(); err == nil {
					raw = out
				}
			}
		}
	}
	return requireArguments("bash", raw, []parameter{{"command", "string", true}, {"timeout", "seconds", false}})
}

func prepareRead(raw json.RawMessage) (json.RawMessage, error) {
	return requireArguments("read", renameArguments(raw, readNames), []parameter{{"path", "string", true}, {"offset", "first line, 1-based", false}, {"limit", "number of lines", false}})
}

func prepareWrite(raw json.RawMessage) (json.RawMessage, error) {
	return requireArguments("write", renameArguments(raw, writeNames), []parameter{{"path", "string", true}, {"content", "string", true}})
}

// prepareEdit renames the arguments of the call and of each edit, then lets base accept the forms Pi accepts.
func prepareEdit(raw json.RawMessage, base func(json.RawMessage) (json.RawMessage, error)) (json.RawMessage, error) {
	raw = renameArguments(renameArguments(raw, pathNames), editNames)
	if args, err := orderedjson.Parse(raw); err == nil {
		value, _ := args.Get("edits")
		var edits []json.RawMessage
		if orderedjson.IsObject(value) {
			args.Set("edits", renameArguments(value, editNames))
		} else if json.Unmarshal(value, &edits) == nil && edits != nil {
			for i, edit := range edits {
				edits[i] = renameArguments(edit, editNames)
			}
			if list, err := json.Marshal(edits); err == nil {
				args.Set("edits", list)
			}
		}
		if out, err := args.MarshalJSON(); err == nil {
			raw = out
		}
	}
	raw, err := base(raw)
	if err != nil {
		return nil, err
	}
	return requireArguments("edit", raw, []parameter{{"path", "string", true}, {"edits", "list of {oldText, newText}", true}})
}
