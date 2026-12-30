package diff

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ValidateJSONText checks one JSON document before encoding/json can replace
// malformed Unicode in dependency names or project settings paths.
func ValidateJSONText(raw string) error {
	if !utf8.ValidString(raw) {
		return fmt.Errorf("invalid UTF-8")
	}
	if !json.Valid([]byte(raw)) {
		return fmt.Errorf("invalid JSON syntax")
	}
	if !validSurrogates(raw) {
		return fmt.Errorf("unpaired UTF-16 surrogate escape")
	}
	return nil
}

// Walk every object so duplicate keys cannot silently replace earlier values.
// Only retain declarations from the two supported top-level sections.
func packageDeclarations(raw string, versions map[dependency]string) error {
	if err := ValidateJSONText(raw); err != nil {
		return err
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	return readJSONValue(d, versions, true, "")
}

func readJSONValue(d *json.Decoder, versions map[dependency]string, root bool, section string) error {
	tok, err := d.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') {
		if root {
			return fmt.Errorf("expected a JSON object")
		}
		if section != "" {
			return fmt.Errorf("%s must be an object", section)
		}
		if tok != json.Delim('[') {
			return nil
		}
		for d.More() {
			if err := readJSONValue(d, versions, false, ""); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	}
	seen := make(map[string]bool)
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		name, ok := key.(string)
		if !ok {
			return fmt.Errorf("expected an object key")
		}
		if seen[name] {
			return fmt.Errorf("duplicate key %q", name)
		}
		seen[name] = true
		if section != "" {
			value, err := d.Token()
			if err != nil {
				return err
			}
			version, ok := value.(string)
			if !ok {
				return fmt.Errorf("%s entry %q must be a string", section, name)
			}
			versions[dependency{section, name}] = version
			continue
		}
		child := ""
		if root && (name == "dependencies" || name == "devDependencies") {
			child = name
		}
		if err := readJSONValue(d, versions, false, child); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

// encoding/json replaces lone surrogates with U+FFFD. Reject them before
// decoding so distinct dependency names and values cannot collapse.
func validSurrogates(raw string) bool {
	for {
		i := strings.IndexByte(raw, '\\')
		if i < 0 || i+1 == len(raw) {
			return true
		}
		escape := raw[i+1]
		raw = raw[i+2:]
		if escape != 'u' || len(raw) < 4 {
			continue
		}
		n, _ := strconv.ParseUint(raw[:4], 16, 16)
		raw = raw[4:]
		if n < 0xd800 || n > 0xdfff {
			continue
		}
		if n > 0xdbff || len(raw) < 6 || !strings.HasPrefix(raw, `\u`) {
			return false
		}
		low, _ := strconv.ParseUint(raw[2:6], 16, 16)
		if low < 0xdc00 || low > 0xdfff {
			return false
		}
		raw = raw[6:]
	}
}
