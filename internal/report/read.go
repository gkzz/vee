package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strconv"
	"unicode/utf8"
)

// ReadJSON checks one saved JSON report before exposing it to Text.
// Keep names case-sensitive and distinguish missing fields from explicit nulls.
func ReadJSON(data []byte) (Report, error) {
	if !utf8.Valid(data) || !json.Valid(data) {
		return Report{}, errors.New("expected one UTF-8 JSON document")
	}
	if !validSurrogates(data) {
		return Report{}, errors.New("unpaired UTF-16 surrogate escape")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var r Report
	first, err := d.Token()
	if err != nil {
		return Report{}, err
	}
	err = object(d, first, fields{
		"schemaVersion": func(v json.Token) error {
			switch v {
			case json.Number("1"):
				r.SchemaVersion = 1
			case json.Number("2"):
				r.SchemaVersion = 2
			case json.Number("3"):
				r.SchemaVersion = 3
			case json.Number("4"):
				r.SchemaVersion = 4
			default:
				return errors.New("expected schema version 1, 2, 3 or 4")
			}
			return nil
		},
		"complete":    boolField(&r.Complete),
		"changes":     array(d, &r.Changes, readChange),
		"diagnostics": array(d, &r.Diagnostics, readDiagnostic),
	})
	if err != nil {
		return Report{}, err
	}
	if r.Complete != (len(r.Diagnostics) == 0) {
		return Report{}, errors.New("complete conflicts with diagnostics")
	}
	switch r.SchemaVersion {
	case 2:
		err = r.readMiseLock(data)
	case 3:
		err = r.readMisePairs(data, false)
	case 4:
		err = r.readMisePairs(data, true)
	}
	if err != nil {
		return Report{}, err
	}
	return r, nil
}

// Call after json.Valid, which checks escape lengths and hex digits.
// encoding/json would replace lone surrogates with U+FFFD, merging distinct paths.
func validSurrogates(data []byte) bool {
	for {
		i := bytes.IndexByte(data, '\\')
		if i < 0 {
			return true
		}
		data = data[i+1:]
		if data[0] != 'u' {
			data = data[1:] // Skip the escaped character, including a literal backslash.
			continue
		}
		n, _ := strconv.ParseUint(string(data[1:5]), 16, 16)
		data = data[5:]
		if n < 0xd800 || n > 0xdfff {
			continue
		}
		if n > 0xdbff || len(data) < 6 || data[0] != '\\' || data[1] != 'u' {
			return false
		}
		low, _ := strconv.ParseUint(string(data[2:6]), 16, 16)
		if low < 0xdc00 || low > 0xdfff {
			return false
		}
		data = data[6:]
	}
}

func readDiagnostic(d *json.Decoder, first json.Token, issue *Diagnostic) error {
	return object(d, first, fields{
		"packageFile": textField(&issue.PackageFile),
		"code":        textField(&issue.Code),
		"message":     textField(&issue.Message),
	})
}

func readChange(d *json.Decoder, first json.Token, c *Change) error {
	err := object(d, first, fields{
		"manager":     textField(&c.Manager),
		"packageFile": textField(&c.PackageFile),
		"depName":     textField(&c.DepName),
		"changeType":  textField(&c.ChangeType),
		"before":      declaration(d, &c.Before),
		"after":       declaration(d, &c.After),
		"versionChange": func(v json.Token) error {
			if v == nil {
				return nil
			}
			c.VersionChange = new(VersionChange)
			return textField(c.VersionChange)(v)
		},
	})
	if err != nil {
		return err
	}
	for _, side := range []*Declaration{c.Before, c.After} {
		if side != nil && !declarationTypes[DeclarationType{c.Manager, side.DepType}] {
			return errors.New("invalid manager or declaration type")
		}
		if side != nil && side.DepType == "minimum" && c.DepName != "mise" {
			return errors.New("invalid mise minimum name")
		}
	}
	if c.Manager == "mise" && c.Before != nil && c.After != nil && c.Before.DepType != c.After.DepType {
		return errors.New("inconsistent mise declaration types")
	}
	switch c.ChangeType {
	case ChangeAdded:
		if c.Before == nil && c.After != nil && c.VersionChange == nil {
			return nil
		}
	case ChangeRemoved:
		if c.Before != nil && c.After == nil && c.VersionChange == nil {
			return nil
		}
	case ChangeModified:
		if c.Before == nil || c.After == nil || c.VersionChange == nil {
			break
		}
		// Type-only changes display only one value. Never hide a different value
		// behind an unchanged label or recompute the order of two versions.
		switch *c.VersionChange {
		case VersionUnchanged:
			if c.Before.Value == c.After.Value && c.Before.DepType != c.After.DepType {
				return nil
			}
		case VersionUpgrade, VersionDowngrade, VersionEqualPrecedence, VersionUnknown:
			if c.Before.Value != c.After.Value {
				return nil
			}
		}
	}
	return errors.New("inconsistent changeType, declarations or versionChange")
}

// DeclarationType identifies a manager and declaration type in JSON v1.
type DeclarationType struct {
	Manager, DepType string
}

var declarationTypes = map[DeclarationType]bool{
	{"gomod", "require"}:       true,
	{"gomod", "indirect"}:      true,
	{"npm", "dependencies"}:    true,
	{"npm", "devDependencies"}: true,
	{"mise", "minimum"}:        true,
	{"mise", "tools"}:          true,
}

// DeclarationTypes lists the pairs accepted by ReadJSON in unspecified order.
func DeclarationTypes() iter.Seq[DeclarationType] {
	return maps.Keys(declarationTypes)
}

func declaration(d *json.Decoder, side **Declaration) field {
	return func(first json.Token) error {
		if first == nil {
			return nil
		}
		var decl Declaration
		*side = &decl
		return object(d, first, fields{"depType": textField(&decl.DepType), "value": textField(&decl.Value)})
	}
}

type field func(json.Token) error
type fields map[string]field

func boolField(dest *bool) field {
	return func(v json.Token) error {
		b, ok := v.(bool)
		if !ok {
			return errors.New("expected boolean")
		}
		*dest = b
		return nil
	}
}

func textField[T ~string](dest *T) field {
	return func(v json.Token) error {
		s, ok := v.(string)
		if !ok {
			return errors.New("expected string")
		}
		*dest = T(s)
		return nil
	}
}

func array[T any](d *json.Decoder, dest *[]T, read func(*json.Decoder, json.Token, *T) error) field {
	return func(first json.Token) error {
		if first != json.Delim('[') {
			return errors.New("expected array")
		}
		*dest = []T{}
		for d.More() {
			v, err := d.Token()
			if err != nil {
				return err
			}
			var item T
			if err := read(d, v, &item); err != nil {
				return fmt.Errorf("item %d: %w", len(*dest), err)
			}
			*dest = append(*dest, item)
		}
		_, err := d.Token()
		return err
	}
}

// Each field is required. Also visit unknown values so duplicate keys
// cannot pass unnoticed inside an extension object or array.
func object(d *json.Decoder, first json.Token, required fields, forbidden ...string) error {
	if first != json.Delim('{') {
		return errors.New("expected object")
	}
	seen := make(map[string]bool)
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		name := key.(string) // json.Valid guarantees an object key here.
		if slices.Contains(forbidden, name) {
			return fmt.Errorf("unexpected %s", name)
		}
		if seen[name] {
			return errors.New("duplicate JSON key")
		}
		seen[name] = true
		v, err := d.Token()
		if err != nil {
			return err
		}
		if read, ok := required[name]; ok {
			if err := read(v); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		} else if err := skip(d, v); err != nil {
			return err
		}
	}
	var missing string
	for name := range required {
		if !seen[name] && (missing == "" || name < missing) {
			missing = name
		}
	}
	if missing != "" {
		return fmt.Errorf("missing %s", missing)
	}
	_, err := d.Token()
	return err
}

func skip(d *json.Decoder, v json.Token) error {
	switch v {
	case json.Delim('{'):
		return object(d, v, nil)
	case json.Delim('['):
		for d.More() {
			item, err := d.Token()
			if err != nil {
				return err
			}
			if err := skip(d, item); err != nil {
				return err
			}
		}
		_, err := d.Token()
		return err
	}
	return nil
}
