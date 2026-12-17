package osv

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

func parseBatch(body []byte, size int) ([]json.RawMessage, error) {
	fields := responseObject(body)
	results := rawArray(fields["results"])
	if results == nil || len(results) != size {
		return nil, ErrInvalidResponse
	}
	return results, nil
}

func parsePage(raw json.RawMessage) ([]string, string, error) {
	fields := objectFields(raw)
	if fields == nil {
		return nil, "", ErrInvalidResponse
	}
	var ids []string
	if rawVulns, present := fields["vulns"]; present {
		vulns := rawArray(rawVulns)
		if vulns == nil {
			return nil, "", ErrInvalidResponse
		}
		for _, vuln := range vulns {
			id, valid := jsonString(objectFields(vuln)["id"])
			if !valid || strings.TrimSpace(id) == "" {
				return nil, "", ErrInvalidResponse
			}
			ids = append(ids, id)
		}
	}
	var token string
	if rawToken, present := fields["next_page_token"]; present {
		value, valid := jsonString(rawToken)
		if !valid || value == "" {
			return nil, "", ErrInvalidResponse
		}
		token = value
	}
	return ids, token, nil
}

func parseAdvisory(body []byte, requestedID string) (Advisory, error) {
	fields := responseObject(body)
	id, valid := jsonString(fields["id"])
	if !valid || id != requestedID {
		return Advisory{}, ErrInvalidResponse
	}
	detail := Advisory{ID: id}
	if rawAliases, present := fields["aliases"]; present {
		aliases := rawArray(rawAliases)
		if aliases == nil {
			return Advisory{}, ErrInvalidResponse
		}
		for _, rawAlias := range aliases {
			alias, valid := jsonString(rawAlias)
			if !valid || strings.TrimSpace(alias) == "" {
				return Advisory{}, ErrInvalidResponse
			}
			detail.Aliases = append(detail.Aliases, alias)
		}
	}
	return detail, nil
}

func responseObject(body []byte) map[string]json.RawMessage {
	if !utf8.Valid(body) || !json.Valid(body) {
		return nil
	}
	return objectFields(body)
}

// objectFields consumes one already validated JSON value. Reject duplicate keys
// so conflicting values cannot silently resolve to the last one.
func objectFields(raw []byte) map[string]json.RawMessage {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil
	}
	fields := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return nil
		}
		if _, duplicate := fields[key]; duplicate {
			return nil
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil
		}
		fields[key] = value
	}
	return fields
}

func rawArray(raw json.RawMessage) []json.RawMessage {
	var values []json.RawMessage
	if json.Unmarshal(raw, &values) != nil {
		return nil
	}
	return values
}

func jsonString(raw json.RawMessage) (string, bool) {
	var value *string
	if json.Unmarshal(raw, &value) != nil || value == nil {
		return "", false
	}
	return *value, true
}
