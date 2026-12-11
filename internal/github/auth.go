package github

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	authTimeout   = 3 * time.Second
	maxTokenBytes = 4 << 10
)

type cachedCredential struct {
	token string
}

func (c *Client) credentials(ctx context.Context) (*cachedCredential, error) {
	ctx, cancel := context.WithTimeout(ctx, authTimeout)
	defer cancel()
	select {
	case c.authLock <- struct{}{}:
		defer func() { <-c.authLock }()
	case <-ctx.Done():
		return nil, operationError(ctx.Err(), ErrAuthentication)
	}
	if ctx.Err() != nil {
		return nil, operationError(ctx.Err(), ErrAuthentication)
	}
	if cached := c.credential.Load(); cached != nil {
		return cached, nil
	}
	token, err := runGHToken(ctx, c.ghPath)
	if err != nil {
		return nil, err
	}
	cached := &cachedCredential{token: token}
	c.credential.Store(cached)
	return cached, nil
}

func runGHToken(ctx context.Context, ghPath string) (string, error) {
	// The caller vouches for the executable and its parent directories. Never
	// search PATH or use a repository-relative path, even when gh is missing.
	if !filepath.IsAbs(ghPath) {
		return "", errors.Join(ErrAuthentication, ErrGHExecutable)
	}
	cmd := exec.CommandContext(ctx, ghPath, "auth", "token", "--hostname", "github.com")
	setGHCancellation(cmd)
	cmd.Dir = filepath.VolumeName(ghPath) + string(filepath.Separator)
	cmd.Env = ghEnvironment()
	cmd.WaitDelay = 250 * time.Millisecond
	var output tokenOutput
	cmd.Stdout = &output
	// The default stdin and stderr are disconnected from the caller.
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", operationError(ctx.Err(), ErrAuthentication)
	}
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return "", errors.Join(ErrAuthentication, ErrGHExecutable)
	}
	if err != nil {
		return "", ErrAuthentication
	}
	token := strings.TrimSpace(output.buffer.String())
	if token == "" || strings.ContainsFunc(token, func(c rune) bool { return c < '!' || c > '~' }) {
		return "", ErrAuthentication
	}
	return token, nil
}

func ghEnvironment() []string {
	env := []string{
		"GH_PROMPT_DISABLED=1",
		"GH_NO_UPDATE_NOTIFIER=1",
		"GH_NO_EXTENSION_UPDATE_NOTIFIER=1",
		"GH_TELEMETRY=0",
	}
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN", "DBUS_SESSION_BUS_ADDRESS"} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	for _, name := range []string{"GH_CONFIG_DIR", "HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "APPDATA", "USERPROFILE"} {
		if value := os.Getenv(name); filepath.IsAbs(value) {
			env = append(env, name+"="+value)
		}
	}
	return env
}

type tokenOutput struct {
	buffer bytes.Buffer
}

func (out *tokenOutput) Write(p []byte) (int, error) {
	if len(p) > maxTokenBytes-out.buffer.Len() {
		return 0, ErrAuthentication
	}
	return out.buffer.Write(p)
}
