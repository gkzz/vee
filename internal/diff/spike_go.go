package diff

import "golang.org/x/mod/modfile"

// goRuntime extracts explicitly declared Go versions from a parsed go.mod.
func goRuntime(manifest *modfile.File) map[string]string {
	result := make(map[string]string, 2)
	if manifest == nil {
		return result
	}
	if manifest.Go != nil {
		result["go"] = manifest.Go.Version
	}
	if manifest.Toolchain != nil {
		result["toolchain"] = manifest.Toolchain.Name
	}
	return result
}
