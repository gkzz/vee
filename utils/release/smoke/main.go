// Command smoke runs a staged upgrade with a local build or a verified archive.
package main

import (
	"bytes"
	"debug/buildinfo"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/gkzz/vee/internal/report"
)

func main() {
	dir := flag.String("dir", "", "directory containing release archives and checksums.txt")
	revision := flag.String("revision", "", "full commit SHA of the release archives")
	flag.Parse()
	if flag.NArg() != 0 || (*dir == "") != (*revision == "") {
		flag.Usage()
		os.Exit(2)
	}
	if err := smoke(*dir, *revision); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func smoke(dir, revision string) error {
	work, err := os.MkdirTemp("", "vee-smoke-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	target := runtime.GOOS + "_" + runtime.GOARCH
	binary := filepath.Join(work, "vee")
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		binary += ".exe"
		ext = ".zip"
	}
	source := "local working tree"
	if dir == "" {
		cmd := exec.Command("go", "build", "-buildvcs=false", "-mod=readonly", "-o", binary, "./cmd/vee")
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	} else {
		if !regexp.MustCompile("^[a-f0-9]{40}$").MatchString(revision) {
			return fmt.Errorf("expected a full commit SHA")
		}
		name := "vee_" + revision + "_" + target + ext
		data, digest, err := verifiedBinary(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(binary, data, 0755); err != nil {
			return err
		}
		source = fmt.Sprintf("commit %s, archive %s\n- SHA-256: `%s`", revision, name, digest)
	}
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		return err
	}
	if err := checkTarget(info.Settings); err != nil {
		return err
	}
	fmt.Printf("Testing %s binary built with %s\n", target, info.GoVersion)
	if err := compare(work, binary); err != nil {
		return err
	}
	result := fmt.Sprintf("### Native CLI smoke test\n\n- Source: %s\n- Runner: %s/%s\n- Compiler: %s\n- Passed: staged Go upgrade and offline replay\n", source, runtime.GOOS, runtime.GOARCH, info.GoVersion)
	fmt.Print(result)
	if path := os.Getenv("GITHUB_STEP_SUMMARY"); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = f.WriteString(result)
		return err
	}
	return nil
}

func checkTarget(settings []debug.BuildSetting) error {
	var goos, arch string
	for _, setting := range settings {
		switch setting.Key {
		case "GOOS":
			goos = setting.Value
		case "GOARCH":
			arch = setting.Value
		}
	}
	if goos != runtime.GOOS || arch != runtime.GOARCH {
		return fmt.Errorf("binary target %q/%q does not match runner %s/%s", goos, arch, runtime.GOOS, runtime.GOARCH)
	}
	return nil
}

func run(dir, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=file", "GIT_NO_LAZY_FETCH=1", "GOPROXY=off", "GOSUMDB=off", "GOWORK=off", "GOTOOLCHAIN=local")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cmd, err)
	}
	return out, nil
}

func compare(work, binary string) error {
	repo := filepath.Join(work, "fixture")
	if _, err := run(work, "git", "init", "-q", repo); err != nil {
		return err
	}
	stage := func(version string) error {
		mod := "module example.org/app\n\ngo 1.26\n\nrequire example.org/lib " + version + "\n"
		if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte(mod), 0600); err != nil {
			return err
		}
		_, err := run(repo, "git", "add", "go.mod")
		return err
	}
	if err := stage("v1.0.0"); err != nil {
		return err
	}
	if _, err := run(repo, "git", "-c", "user.name=vee", "-c", "user.email=vee@example.org", "commit", "-qm", "baseline"); err != nil {
		return err
	}
	if err := stage("v1.1.0"); err != nil {
		return err
	}
	data, err := run(repo, binary, "diff", "--staged", "--json")
	if err != nil {
		return err
	}
	r, err := report.ReadJSON(data)
	if err != nil {
		return err
	}
	if r.SchemaVersion != 1 || !r.Complete || len(r.Diagnostics) != 0 || len(r.Changes) != 1 {
		return fmt.Errorf("expected one complete change: %s", data)
	}
	c := r.Changes[0]
	if c.Manager != "gomod" || c.PackageFile != "go.mod" || c.DepName != "example.org/lib" || c.ChangeType != report.ChangeModified || c.VersionChange == nil || *c.VersionChange != report.VersionUpgrade || c.Before == nil || c.After == nil || c.Before.Value != "v1.0.0" || c.After.Value != "v1.1.0" {
		return fmt.Errorf("unexpected upgrade: %s", data)
	}
	path := filepath.Join(work, "report.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	replay, err := run(work, binary, "show", path)
	if err != nil {
		return err
	}
	direct, err := run(repo, binary, "diff", "--staged")
	if err != nil {
		return err
	}
	if len(direct) == 0 || !bytes.Equal(direct, replay) {
		return fmt.Errorf("offline replay differs from staged comparison")
	}
	return nil
}
