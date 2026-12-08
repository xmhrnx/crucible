package manifest

import (
	"bytes"
	"errors"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"crucible/schema"
)

var (
	compiledOnce sync.Once
	compiled     *jsonschema.Schema
	compileErr   error
)

func manifestSchema() (*jsonschema.Schema, error) {
	compiledOnce.Do(func() {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema.Manifest))
		if err != nil {
			compileErr = err
			return
		}
		c := jsonschema.NewCompiler()
		const url = "manifest.schema.json"
		if compileErr = c.AddResource(url, doc); compileErr != nil {
			return
		}
		compiled, compileErr = c.Compile(url)
	})
	return compiled, compileErr
}

// ValidateSchema checks raw JSON against schema/manifest.schema.json and
// returns one issue per failing field, the most specific message for each.
func ValidateSchema(raw []byte) Issues {
	var issues Issues
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		issues.add(Error, "", "not valid JSON: %v", err)
		return issues
	}
	sch, err := manifestSchema()
	if err != nil {
		issues.add(Error, "", "internal: schema doesn't compile: %v", err)
		return issues
	}
	var verr *jsonschema.ValidationError
	if !errors.As(sch.Validate(inst), &verr) {
		return nil
	}
	seen := map[string]bool{}
	p := message.NewPrinter(language.English)
	var walk func(e *jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) == 0 {
			loc := pointer(e.InstanceLocation)
			// oneOf/anyOf branches produce several leaves; keep the first
			// per location to avoid a wall of alternatives.
			if !seen[loc] {
				seen[loc] = true
				issues.add(Error, loc, "%s", e.ErrorKind.LocalizedString(p))
			}
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(verr)
	return tidy(issues)
}

func pointer(parts []string) string {
	var b strings.Builder
	for _, s := range parts {
		b.WriteByte('/')
		b.WriteString(strings.NewReplacer("~", "~0", "/", "~1").Replace(s))
	}
	return b.String()
}

// tidy rewords the schema library's terse messages and drops the "wrong
// type" leaves of oneOf alternatives when a more specific issue exists
// below the same field.
func tidy(in Issues) Issues {
	var out Issues
	for _, i := range in {
		if strings.HasPrefix(i.Message, "got ") && strings.Contains(i.Message, ", want ") && len(in.At(i.Path)) > 1 {
			continue
		}
		if strings.HasPrefix(i.Message, "minLength: got 0") {
			i.Message = "can't be empty"
		}
		out = append(out, i)
	}
	return out
}
