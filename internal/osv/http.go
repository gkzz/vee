package osv

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"
)

const requestTimeout = 10 * time.Second

func (c *Client) request(ctx context.Context, method, endpoint string, payload []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, ErrTransport
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "vee")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := c.http.Do(req)
	if err != nil {
		return nil, requestError(ctx)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, HTTPStatusError(res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil {
		return nil, requestError(ctx)
	}
	if len(body) > maxResponseBytes {
		return nil, ErrResponseTooLarge
	}
	return body, nil
}

func requestError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrTransport
}
