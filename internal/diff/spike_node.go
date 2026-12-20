package diff

import (
	"encoding/json"
	"fmt"
	"strings"
)

// nodeRuntime extracts packageManager and engines declarations from
// package.json. It does not interpret version ranges.
func nodeRuntime(raw string) (map[string]string, error) {
	var root map[string]any
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&root); err != nil {
		return nil, err
	}
	result := make(map[string]string)
	if pm, ok := root["packageManager"]; ok {
		v, ok := pm.(string)
		if !ok {
			return nil, fmt.Errorf("packageManager must be a string")
		}
		if v != "" {
			result["packageManager"] = v
		}
	}
	if engines, ok := root["engines"]; ok {
		obj, ok := engines.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("engines must be an object")
		}
		for name, value := range obj {
			v, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("engine %q must be a string", name)
			}
			result["engines."+name] = v
		}
	}
	return result, nil
}
