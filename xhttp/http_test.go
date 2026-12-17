// Copyright (c) 2021 The BFE Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package xhttp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPRequest_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Token abc" {
			t.Errorf("Authorization = %q, want %q", got, "Token abc")
		}
		if got := r.Header.Get("X-Extra"); got != "1" {
			t.Errorf("X-Extra = %q, want 1", got)
		}
		fmt.Fprint(w, `{"ErrNum":200,"Data":"ok"}`)
	}))
	defer ts.Close()

	type rsp struct {
		ErrNum int
		Data   string
	}
	out := &rsp{}

	req := NewHTTPRequest().
		Decorate(
			HTTPRequestTimeoutOp(time.Second),
			SimpleRequestOp(http.MethodGet, ts.URL, nil),
			HTTPRequestHeaderOp(map[string]string{
				"Authorization": "Token abc",
				"X-Extra":       "1",
			}),
		).
		Do().
		Decorate(
			RspBodyRawReaderOp,
			RspCode200Op,
			RspBodyJSONReader(out),
		)

	if err := req.Err(); err != nil {
		t.Fatalf("Err() = %v", err)
	}
	if string(req.RawContent) != `{"ErrNum":200,"Data":"ok"}` {
		t.Fatalf("RawContent = %s", req.RawContent)
	}
	if out.ErrNum != 200 || out.Data != "ok" {
		t.Fatalf("decoded = %+v", out)
	}
}

func TestHTTPRequest_Errors(t *testing.T) {
	t.Run("bad_status_code", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, "boom")
		}))
		defer ts.Close()

		req := NewHTTPRequest().
			Decorate(SimpleRequestOp(http.MethodGet, ts.URL, nil)).
			Do().
			Decorate(RspBodyRawReaderOp, RspCode200Op)
		if err := req.Err(); err == nil || !strings.Contains(err.Error(), "bad StatuCode: 500") {
			t.Fatalf("Err() = %v, want bad StatuCode 500", err)
		}
	})

	t.Run("invalid_json", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{invalid`)
		}))
		defer ts.Close()

		req := NewHTTPRequest().
			Decorate(SimpleRequestOp(http.MethodGet, ts.URL, nil)).
			Do().
			Decorate(RspBodyRawReaderOp, RspCode200Op, RspBodyJSONReader(&struct{}{}))
		if err := req.Err(); err == nil || !strings.Contains(err.Error(), "json.Unmarshal fail") {
			t.Fatalf("Err() = %v, want json.Unmarshal fail", err)
		}
	})

	t.Run("rsp_body_raw_reader_nil_response", func(t *testing.T) {
		req := NewHTTPRequest().Decorate(RspBodyRawReaderOp)
		if err := req.Err(); err == nil || !strings.Contains(err.Error(), "body is nil") {
			t.Fatalf("Err() = %v, want body is nil", err)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(50 * time.Millisecond)
		}))
		defer ts.Close()

		req := NewHTTPRequest().
			Decorate(HTTPRequestTimeoutOp(time.Millisecond), SimpleRequestOp(http.MethodGet, ts.URL, nil)).
			Do()
		if err := req.Err(); err == nil {
			t.Fatal("expected timeout error")
		}
	})

	t.Run("short_circuit_on_decorate_error", func(t *testing.T) {
		called := false
		req := NewHTTPRequest().
			Decorate(
				func(h *HTTPRequest) error { return fmt.Errorf("first failed") },
				func(h *HTTPRequest) error { called = true; return nil },
			)
		if req.Err() == nil || called {
			t.Fatalf("Err() = %v, subsequent op called = %v", req.Err(), called)
		}
	})

	t.Run("invalid_url", func(t *testing.T) {
		req := NewHTTPRequest().Decorate(SimpleRequestOp(http.MethodGet, "http://[::1", nil))
		if err := req.Err(); err == nil {
			t.Fatal("expected error for invalid URL")
		}
	})
}

func TestHTTPRequestTimeoutOp_Default(t *testing.T) {
	hr := NewHTTPRequest()
	if hr.Client != defaultClient {
		t.Fatal("expected default client")
	}
	if err := HTTPRequestTimeoutOp(0)(hr); err != nil {
		t.Fatalf("HTTPRequestTimeoutOp(0) error = %v", err)
	}
	if hr.Client != defaultClient {
		t.Fatal("timeout < 1 should keep default client")
	}
}
