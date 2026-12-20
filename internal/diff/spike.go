package diff

import (
	"os"
	"path"
)

func runtimeSpike() bool { return os.Getenv("VEE_SPIKE_RUNTIMES") == "1" }
func SpikeEnabled() bool { return runtimeSpike() || lockSpike() }
func lockSpike() bool    { return os.Getenv("VEE_SPIKE_LOCKFILES") == "1" }

func SpikeManager(name string) string {
	if path.Dir(name) == ".github/workflows" && (path.Ext(name) == ".yml" || path.Ext(name) == ".yaml") && runtimeSpike() {
		return "github-actions"
	}
	if !lockSpike() {
		return ""
	}
	switch {
	case path.Base(name) == "mise.lock":
		return "mise-lock"
	case path.Base(name) == "pnpm-lock.yaml":
		return "pnpm"
	case name == ".github/workflows/actions.lock":
		return "actions-lock"
	}
	return ""
}

func readSpike(manager, raw string) (map[string]string, error) {
	switch manager {
	case "github-actions":
		return workflowUses(raw)
	case "mise-lock":
		return miseLock(raw)
	case "pnpm":
		return pnpmLock(raw)
	default:
		return actionsLock(raw)
	}
}
