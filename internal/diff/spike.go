package diff

import (
	"os"
	"path"
)

func SpikeEnabled() bool { return os.Getenv("VEE_SPIKE_LOCKFILES") == "1" }

func LockManager(name string) string {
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

func readLock(manager, raw string) (map[string]string, error) {
	switch manager {
	case "mise-lock":
		return miseLock(raw)
	case "pnpm":
		return pnpmLock(raw)
	default:
		return actionsLock(raw)
	}
}
