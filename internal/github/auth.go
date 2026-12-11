package github

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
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
	token, err := runGHToken(ctx, c.worktree)
	if err != nil {
		return nil, err
	}
	cached := &cachedCredential{token: token}
	c.credential.Store(cached)
	return cached, nil
}

func runGHToken(ctx context.Context, worktree string) (string, error) {
	gh, searchPath, err := findGH(worktree)
	if err != nil {
		return "", errors.Join(ErrAuthentication, err)
	}
	cmd := exec.CommandContext(ctx, gh, "auth", "token", "--hostname", "github.com")
	setGHCancellation(cmd)
	cmd.Dir = filepath.VolumeName(gh) + string(filepath.Separator)
	cmd.Env = append(cmd.Environ(),
		"PATH="+searchPath, "NoDefaultCurrentDirectoryInExePath=1",
		"GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1",
		"GH_NO_EXTENSION_UPDATE_NOTIFIER=1", "GH_TELEMETRY=0",
		"GH_HOST=", "GH_REPO=", "GH_PATH=", "GH_DEBUG=", "DEBUG=", "GODEBUG=",
		"HTTP_PROXY=", "HTTPS_PROXY=", "ALL_PROXY=", "NO_PROXY=",
		"http_proxy=", "https_proxy=", "all_proxy=", "no_proxy=",
	)
	cmd.WaitDelay = 250 * time.Millisecond
	var output tokenOutput
	cmd.Stdout = &output
	// The default stdin and stderr are disconnected from the caller.
	err = cmd.Run()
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

type tokenOutput struct {
	buffer bytes.Buffer
}

func (out *tokenOutput) Write(p []byte) (int, error) {
	if len(p) > maxTokenBytes-out.buffer.Len() {
		return 0, ErrAuthentication
	}
	return out.buffer.Write(p)
}
