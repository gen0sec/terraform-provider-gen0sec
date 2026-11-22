// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

// Package crud is one generic implementation of resource.Resource that works
// for every management API resource, because every resource follows the same
// contract. The per-resource half (schema and model) is in internal/schemas.
package crud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
)

// Client talks to the management API.
type Client struct {
	Endpoint  string
	APIKey    string
	UserAgent string
	HTTP      *http.Client
}

// Problem is the API's RFC 9457 error body.
type Problem struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Errors []struct {
		Message  string `json:"message"`
		Location string `json:"location"`
		Value    any    `json:"value"`
	} `json:"errors"`
}

func (p *Problem) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (HTTP %d)", p.Detail, p.Status)
	for _, e := range p.Errors {
		fmt.Fprintf(&b, "\n  - %s: %s", e.Location, e.Message)
		if e.Value != nil {
			fmt.Fprintf(&b, " (got %v)", e.Value)
		}
	}
	return b.String()
}

// IsNotFound reports a 404 from the API.
func IsNotFound(err error) bool {
	var p *Problem
	return errors.As(err, &p) && p.Status == http.StatusNotFound
}

// response is a decoded success response.
type response struct {
	Status int
	Body   map[string]any
}

const maxAttempts = 4

// backoff is the wait after a failed attempt; tests shorten it.
var backoff = func(attempt int) time.Duration {
	return time.Duration(1<<attempt)*250*time.Millisecond + time.Duration(rand.IntN(250))*time.Millisecond
}

// Do sends one request, retrying transport errors, 429 and 5xx with backoff.
// Retrying a POST is safe because creates carry an Idempotency-Key.
//
// A write made conditional with If-Match is different: if an attempt that
// failed was applied anyway (a gateway timed out after the API wrote it), the
// retry fails the precondition. An error that follows such an attempt
// satisfies MaybeApplied, so the caller can check the object before reporting
// a conflict.
func (c *Client) Do(ctx context.Context, method, path string, body any, headers map[string]string) (*response, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}

	var lastErr error
	maybeApplied := false
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		res, retry, err := c.once(ctx, method, path, payload, headers)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if !retry || attempt == maxAttempts {
			break
		}
		// Of the retried failures, only a 429 is known to have done nothing.
		var p *Problem
		if !errors.As(err, &p) || p.Status != http.StatusTooManyRequests {
			maybeApplied = true
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff(attempt)):
		}
	}
	if maybeApplied {
		return nil, &afterRetryError{lastErr}
	}
	return nil, lastErr
}

// DoOnce sends a request that must not be repeated once the server may have
// applied it, such as a batch, which has no Idempotency-Key. Only a 429, which
// applied nothing, is retried. A failure the server may have applied
// satisfies MaybeApplied.
func (c *Client) DoOnce(ctx context.Context, method, path string, body any, headers map[string]string) (*response, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	for attempt := 1; ; attempt++ {
		res, retry, err := c.once(ctx, method, path, payload, headers)
		if err == nil {
			return res, nil
		}
		var p *Problem
		if errors.As(err, &p) && p.Status == http.StatusTooManyRequests && attempt < maxAttempts {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
			continue
		}
		if retry {
			return nil, &afterRetryError{err}
		}
		return nil, err
	}
}

// afterRetryError is the error of a request that was retried after an
// attempt the server may have applied.
type afterRetryError struct{ err error }

func (e *afterRetryError) Error() string { return e.err.Error() }
func (e *afterRetryError) Unwrap() error { return e.err }

// MaybeApplied reports an error that followed an attempt the server may have
// applied: its connection failed, or it got a 5xx.
func MaybeApplied(err error) bool {
	var a *afterRetryError
	return errors.As(err, &a)
}

func (c *Client) once(ctx context.Context, method, path string, payload []byte, headers map[string]string) (*response, bool, error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.Endpoint, "/")+path, bytes.NewReader(payload))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.UserAgent)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, true, err
	}

	if res.StatusCode >= 400 {
		p := &Problem{Status: res.StatusCode}
		if json.Unmarshal(raw, p) != nil || p.Detail == "" {
			p.Detail = strings.TrimSpace(string(raw))
			if p.Detail == "" {
				p.Detail = http.StatusText(res.StatusCode)
			}
		}
		p.Status = res.StatusCode
		retry := res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500
		return nil, retry, p
	}

	out := &response{Status: res.StatusCode}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out.Body); err != nil {
			return nil, false, fmt.Errorf("%s %s: decoding response: %w", method, path, err)
		}
	}
	return out, false, nil
}
