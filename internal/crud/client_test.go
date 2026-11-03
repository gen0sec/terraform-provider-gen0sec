// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package crud

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func init() { backoff = func(int) time.Duration { return 0 } }

// answers serves the given statuses in turn (the last one repeatedly), with a
// problem body for errors, and records each request body. A status of 0
// drops the connection instead.
func answers(t *testing.T, statuses ...int) (*Client, *[]string) {
	t.Helper()
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		bodies = append(bodies, string(b))
		status := statuses[min(len(bodies), len(statuses))-1]
		switch {
		case status == 0:
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
		case status >= 400:
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]any{"status": status, "code": "some_code", "detail": "it failed"})
		default:
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]any{"id": "r1"})
		}
	}))
	t.Cleanup(srv.Close)
	return &Client{Endpoint: srv.URL, APIKey: "k", HTTP: srv.Client()}, &bodies
}

func TestDoRetriesServerErrors(t *testing.T) {
	c, bodies := answers(t, 503, 0, 200)
	res, err := c.Do(context.Background(), http.MethodPost, "/things", map[string]any{"name": "a"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Body["id"] != "r1" {
		t.Errorf("body = %v", res.Body)
	}
	if len(*bodies) != 3 {
		t.Fatalf("%d attempts, want 3", len(*bodies))
	}
	for _, b := range *bodies {
		if b != `{"name":"a"}` {
			t.Errorf("attempt sent %q, want the same body each time", b)
		}
	}
}

func TestDoDoesNotRetryClientErrors(t *testing.T) {
	c, bodies := answers(t, 422)
	_, err := c.Do(context.Background(), http.MethodPut, "/things/r1", map[string]any{}, nil)
	p, ok := err.(*Problem)
	if !ok || p.Status != 422 || p.Code != "some_code" {
		t.Fatalf("err = %#v, want the 422 problem", err)
	}
	if len(*bodies) != 1 {
		t.Errorf("%d attempts, want 1", len(*bodies))
	}
	if MaybeApplied(err) {
		t.Error("MaybeApplied after a single attempt")
	}
}

func TestDoGivesUp(t *testing.T) {
	c, bodies := answers(t, 500)
	_, err := c.Do(context.Background(), http.MethodGet, "/things/r1", nil, nil)
	if !strings.Contains(err.Error(), "it failed (HTTP 500)") {
		t.Errorf("err = %v", err)
	}
	if len(*bodies) != maxAttempts {
		t.Errorf("%d attempts, want %d", len(*bodies), maxAttempts)
	}
}

// A conditional write that fails its precondition on a retry may have been
// applied by the attempt before, unless that attempt was turned away with a
// 429.
func TestMaybeApplied(t *testing.T) {
	for name, tc := range map[string]struct {
		statuses []int
		want     bool
	}{
		"gateway timeout": {[]int{504, 412}, true},
		"connection lost": {[]int{0, 412}, true},
		"rate limited":    {[]int{429, 412}, false},
		"no retry":        {[]int{412}, false},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := answers(t, tc.statuses...)
			_, err := c.Do(context.Background(), http.MethodPut, "/things/r1", map[string]any{}, map[string]string{"If-Match": `"1"`})
			if !isConflict(err) {
				t.Fatalf("err = %v, want the 412", err)
			}
			if got := MaybeApplied(err); got != tc.want {
				t.Errorf("MaybeApplied = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProblemWithoutJSONBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "upstream says no", http.StatusForbidden)
	}))
	defer srv.Close()
	c := &Client{Endpoint: srv.URL + "/", HTTP: srv.Client()}
	_, err := c.Do(context.Background(), http.MethodGet, "/things", nil, nil)
	if err == nil || err.Error() != "upstream says no (HTTP 403)" {
		t.Errorf("err = %v", err)
	}
}
