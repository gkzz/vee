package report

import (
	"strings"
	"testing"
)

const taskScopeOff = `"scope":{"miseTaskTools":true,"miseMinVersion":false,"miseLock":"off"}`
const taskScopeFixed = `"scope":{"miseTaskTools":true,"miseMinVersion":false,"miseLock":"fixed"}`
const taskScopeExpanded = `"scope":{"miseTaskTools":true,"miseMinVersion":false,"miseLock":"expanded"}`
const taskUnsupported = `{"packageFile":"mise.toml","code":"miseTaskToolsUnsupported","message":"unsupported"}`
const taskMinimumUnsupported = `{"packageFile":"mise.toml","code":"unsupportedMiseMinVersion","message":"unsupported"}`
const taskUnknownIssue = `{"packageFile":"mise.toml","code":"futureDiagnostic","message":"future"}`

const fixedIncomplete = `{"path":".config/mise/mise.lock","status":"incomplete","updates":[]}`
const fixedAvailable = `{"path":".config/mise/mise.lock","status":"available","updates":[]}`
const rootIncomplete = `{"lockPath":"mise.lock","configPaths":["mise.toml"],"status":"incomplete","updates":[]}`
const rootAvailable = `{"lockPath":"mise.lock","configPaths":["mise.toml"],"status":"available","updates":[]}`
const lockIncompleteIssue = `{"packageFile":".config/mise/mise.lock","code":"miseLockIncomplete","message":"incomplete"}`
const rootLockIncompleteIssue = `{"packageFile":"mise.toml","code":"miseLockIncomplete","message":"incomplete"}`
const missingDirectoryIssue = `{"packageFile":"apps","code":"miseLockDirectoryMissing","message":"missing"}`

func taskV5(scope, lockField, diagnostics string) string {
	complete := "true"
	if diagnostics != "" {
		complete = "false"
	}
	return `{"schemaVersion":5,"complete":` + complete + `,` + scope + `, "changes":[],"diagnostics":[` + diagnostics + `]` + lockField + `}`
}

func TestReadJSONV5TaskDiagnosticConsistency(t *testing.T) {
	for name, input := range map[string]string{
		"task diagnostic without lock":                 taskV5(taskScopeOff, "", taskUnsupported),
		"available lock with task diagnostic":          taskV5(taskScopeFixed, `,"miseLock":`+fixedAvailable, taskUnsupported),
		"expanded available lock with task diagnostic": taskV5(taskScopeExpanded, `,"misePairs":[`+rootAvailable+`]`, taskUnsupported),
		"matching incomplete fixed lock diagnostic":    taskV5(taskScopeFixed, `,"miseLock":`+fixedIncomplete, lockIncompleteIssue),
		"matching incomplete expanded lock diagnostic": taskV5(taskScopeExpanded, `,"misePairs":[`+rootIncomplete+`]`, rootLockIncompleteIssue),
		"task diagnostic beside missing directory": taskV5(taskScopeExpanded, `,"miseLockDirs":["apps"],"misePairs":[]`,
			strings.Replace(taskUnsupported, "mise.toml", "other/mise.toml", 1)+`,`+missingDirectoryIssue),
		"unknown diagnostic at incomplete lock path": taskV5(taskScopeFixed, `,"miseLock":`+fixedIncomplete,
			strings.Replace(lockIncompleteIssue, "miseLockIncomplete", "futureDiagnostic", 1)),
		"task diagnostic and matching lock diagnostic": taskV5(taskScopeFixed, `,"miseLock":`+fixedIncomplete, taskUnsupported+`,`+lockIncompleteIssue),
		"unknown independent diagnostic":               taskV5(taskScopeOff, "", taskUnknownIssue),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadJSON([]byte(input)); err != nil {
				t.Fatalf("ReadJSON rejected valid v5 diagnostics: %v", err)
			}
		})
	}
}

func TestReadJSONV5RejectsInconsistentTaskDiagnostics(t *testing.T) {
	fixedWithMinimum := strings.Replace(taskScopeFixed, "false", "true", 1)
	sameTask := strings.Replace(taskUnsupported, "mise.toml", groupedConfig, 1)
	sameMinimum := strings.Replace(taskMinimumUnsupported, "mise.toml", groupedConfig, 1)
	for name, input := range map[string]string{
		"minimum diagnostic when disabled":                         taskV5(taskScopeOff, "", taskMinimumUnsupported),
		"orphan lock diagnostic with checks off":                   taskV5(taskScopeOff, "", lockIncompleteIssue),
		"missing directory while lock checks are off":              taskV5(taskScopeOff, "", missingDirectoryIssue),
		"incomplete lock explained only by task diagnostic":        taskV5(fixedWithMinimum, `,"miseLock":`+fixedIncomplete, sameTask),
		"incomplete lock explained only by min version diagnostic": taskV5(fixedWithMinimum, `,"miseLock":`+fixedIncomplete, sameMinimum),
		"incomplete lock explained by task and min diagnostics":    taskV5(fixedWithMinimum, `,"miseLock":`+fixedIncomplete, sameTask+`,`+sameMinimum),
		"directory diagnostic without selected directory":          taskV5(taskScopeExpanded, `,"miseLockDirs":["other"],"misePairs":[]`, missingDirectoryIssue),
		"task diagnostic below missing directory": taskV5(taskScopeExpanded, `,"miseLockDirs":["apps"],"misePairs":[]`,
			strings.Replace(taskUnsupported, "mise.toml", "apps/mise.toml", 1)+`,`+missingDirectoryIssue),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadJSON([]byte(input)); err == nil {
				t.Fatalf("ReadJSON accepted inconsistent v5 diagnostics: %s", input)
			}
		})
	}
}
