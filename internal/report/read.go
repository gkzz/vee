package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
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
	// The version may follow changes. Discover it before deciding whether
	// task is an extension or a reserved field. The token pass below still
	// checks duplicate keys throughout the document.
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return Report{}, err
	}
	version, err := strconv.Atoi(string(root["schemaVersion"]))
	if err != nil || version < 1 || version > 5 {
		return Report{}, errors.New("schemaVersion: expected schema version 1, 2, 3, 4 or 5")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	r := Report{SchemaVersion: version}
	first, err := d.Token()
	if err != nil {
		return Report{}, err
	}
	common := fields{
		"complete":    boolField(&r.Complete),
		"changes":     array(d, &r.Changes, func(d *json.Decoder, first json.Token, c *Change) error { return readChange(d, first, c, version) }),
		"diagnostics": array(d, &r.Diagnostics, readDiagnostic),
	}
	if version == 5 {
		r.Scope = new(Scope)
		common["scope"] = func(first json.Token) error {
			return object(d, first, fields{
				"miseTaskTools":  boolField(&r.Scope.MiseTaskTools),
				"miseMinVersion": boolField(&r.Scope.MiseMinVersion),
				"miseLock":       textField(&r.Scope.MiseLock),
			})
		}
	}
	err = object(d, first, common)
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
	case 5:
		err = r.readTaskScope(data, root)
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

func readChange(d *json.Decoder, first json.Token, c *Change, version int) error {
	required := fields{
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
	}
	var optional fields
	if version == 5 {
		optional = fields{"task": func(v json.Token) error { c.Task = new(string); return textField(c.Task)(v) }}
	}
	if err := objectFields(d, first, required, optional); err != nil {
		return err
	}
	for _, side := range []*Declaration{c.Before, c.After} {
		if side == nil {
			continue
		}
		pair := DeclarationType{c.Manager, side.DepType}
		if !pair.supported(version) {
			return errors.New("invalid manager or declaration type")
		}
		if (side.DepType == "taskTools") != (c.Task != nil) {
			return errors.New("expected task exactly on mise taskTools declarations")
		}
		if side.DepType == "minimum" && c.DepName != "mise" {
			return errors.New("invalid mise minimum name")
		}
	}
	if c.Manager == "mise" && c.Before != nil && c.After != nil && c.Before.DepType != c.After.DepType {
		return errors.New("inconsistent mise declaration types")
	}
	return c.validateClassification()
}

func (c Change) validateClassification() error {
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

// DeclarationType identifies a manager and declaration type in a JSON report.
type DeclarationType struct {
	Manager, DepType string
}

var firstSchema = map[DeclarationType]int{
	{"gomod", "require"}:       1,
	{"gomod", "indirect"}:      1,
	{"npm", "dependencies"}:    1,
	{"npm", "devDependencies"}: 1,
	{"mise", "minimum"}:        1,
	{"mise", "tools"}:          1,
	{"mise", "taskTools"}:      5,
}

func (pair DeclarationType) supported(version int) bool {
	first, ok := firstSchema[pair]
	return ok && version >= first && version <= 5
}

// DeclarationTypes lists the pairs accepted by ReadJSON for a schema version.
func DeclarationTypes(version int) iter.Seq[DeclarationType] {
	return func(yield func(DeclarationType) bool) {
		for pair := range firstSchema {
			if pair.supported(version) && !yield(pair) {
				return
			}
		}
	}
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
	return objectFields(d, first, required, nil, forbidden...)
}

func objectFields(d *json.Decoder, first json.Token, required, optional fields, forbidden ...string) error {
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
		read := required[name]
		if read == nil {
			read = optional[name]
		}
		if read != nil {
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

func (r *Report) readTaskScope(data []byte, root map[string]json.RawMessage) error {
	if !r.Scope.MiseTaskTools {
		return errors.New("v5 requires miseTaskTools")
	}
	type identity struct{ path, task, tool string }
	seen := make(map[identity]bool)
	for _, row := range r.Changes {
		if row.DisplayType() == "minimum" && !r.Scope.MiseMinVersion {
			return errors.New("minimum change outside scope")
		}
		if row.Task != nil {
			key := identity{row.PackageFile, *row.Task, row.DepName}
			if seen[key] {
				return errors.New("duplicate task tool change")
			}
			seen[key] = true
		}
	}
	switch r.Scope.MiseLock {
	case "off":
		if root["miseLock"] != nil || root["misePairs"] != nil || root["miseLockDirs"] != nil {
			return errors.New("lock payload outside scope")
		}
	case "fixed":
		if root["misePairs"] != nil || root["miseLockDirs"] != nil {
			return errors.New("expanded lock payload in fixed scope")
		}
		if err := r.readMiseLock(data); err != nil {
			return err
		}
	case "expanded":
		return r.readMisePairs(data, root["miseLockDirs"] != nil)
	default:
		return errors.New("invalid scope.miseLock")
	}
	return r.checkPairDiagnostics()
}
