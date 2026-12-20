package diff

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// pnpmLock extracts importer declarations and resolved package versions from
// a pnpm v9 lockfile. It does not resolve dependency edges.
func pnpmLock(raw string) (map[string]string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, fmt.Errorf("parse pnpm lockfile: %w", err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("pnpm lockfile must be a mapping")
	}
	root := doc.Content[0]
	lockVersion := yamlField(root, "lockfileVersion")
	if lockVersion == nil || lockVersion.Value != "9.0" {
		return nil, fmt.Errorf("unsupported pnpm lockfile version")
	}
	importers, packages := yamlField(root, "importers"), yamlField(root, "packages")
	if packages == nil {
		packages = &yaml.Node{Kind: yaml.MappingNode}
	}
	if importers == nil || importers.Kind != yaml.MappingNode || packages == nil || packages.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("pnpm v9 lockfile requires importers and packages mappings")
	}
	result := make(map[string]string)
	for i := 0; i < len(importers.Content); i += 2 {
		path, importer := importers.Content[i].Value, importers.Content[i+1]
		if importer.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("invalid importer %q", path)
		}
		for _, section := range []string{"dependencies", "devDependencies", "optionalDependencies"} {
			entries := yamlField(importer, section)
			if entries == nil {
				continue
			}
			if entries.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("invalid %s in importer %q", section, path)
			}
			for j := 0; j < len(entries.Content); j += 2 {
				name, spec := entries.Content[j].Value, entries.Content[j+1]
				version := yamlField(spec, "version")
				if version == nil || version.Value == "" {
					continue
				}
				result["importer:"+path+":"+section+":"+name] = version.Value
			}
		}
	}
	for i := 0; i < len(packages.Content); i += 2 {
		key, value := packages.Content[i].Value, packages.Content[i+1]
		version := packageVersion(key, value)
		if version == "" {
			continue
		}
		result["package:"+key] = version
	}
	return result, nil
}

func yamlField(node *yaml.Node, name string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == name {
			return node.Content[i+1]
		}
	}
	return nil
}

func packageVersion(key string, value *yaml.Node) string {
	if version := yamlField(value, "version"); version != nil && version.Value != "" {
		return version.Value
	}
	// pnpm package keys may include peer suffixes. The last @ after the last
	// slash separates the package name from its resolved version.
	base := key
	if slash := strings.LastIndex(base, "/"); slash >= 0 {
		base = base[slash+1:]
	}
	if at := strings.LastIndex(base, "@"); at >= 0 && at+1 < len(base) {
		return strings.SplitN(base[at+1:], "(", 2)[0]
	}
	return ""
}
