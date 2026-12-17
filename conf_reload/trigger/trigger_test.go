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

package trigger

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"path/filepath"
	"testing"
	"time"

	"github.com/baidu/conf-agent/config"
)

func TestTrigger_TriggerBFEReload(t *testing.T) {
	tests := []struct {
		name             string
		reloadFile       string
		BFEReloadTimeout time.Duration
		cost             time.Duration
		statusCode       int
		rps              string
		wantErr          bool
	}{
		{
			name:             "success",
			BFEReloadTimeout: time.Second,
			rps:              `{"error":null}`,
		},
		{
			name:             "success_with_reload_file",
			BFEReloadTimeout: time.Second,
			reloadFile:       "route_rule.data",
			rps:              `{"error":""}`,
		},
		{
			name:             "fail_error_rsp",
			BFEReloadTimeout: time.Second,
			rps:              `{"error":"some error"}`,
			wantErr:          true,
		},
		{
			name:             "fail_http_500",
			BFEReloadTimeout: time.Second,
			statusCode:       http.StatusInternalServerError,
			rps:              `{"error":null}`,
			wantErr:          true,
		},
		{
			name:             "fail_invalid_json",
			BFEReloadTimeout: time.Second,
			rps:              `{bad`,
			wantErr:          true,
		},
		{
			name:             "fail_timeout",
			BFEReloadTimeout: time.Millisecond,
			cost:             50 * time.Millisecond,
			rps:              `{"error":null}`,
			wantErr:          true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			confDir := filepath.Join(t.TempDir(), "mod_tls")
			version := "20260730144012"

			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wantPath := confDir + "_" + version
				if tt.reloadFile != "" {
					wantPath = path.Join(wantPath, tt.reloadFile)
				}
				if got := r.URL.Query().Get("path"); got != wantPath {
					t.Errorf("path query = %q, want %q", got, wantPath)
				}
				if tt.cost > 0 {
					time.Sleep(tt.cost)
				}
				if tt.statusCode != 0 {
					w.WriteHeader(tt.statusCode)
				}
				fmt.Fprintln(w, tt.rps)
			}))
			defer ts.Close()

			trigger := &Trigger{
				c: config.TriggerConfig{
					BFEReloadAPI:     ts.URL,
					BFEReloadTimeout: tt.BFEReloadTimeout,
					ConfDir:          confDir,
					ReloadFile:       tt.reloadFile,
				},
			}
			if err := trigger.TriggerBFEReload(context.Background(), version); (err != nil) != tt.wantErr {
				t.Errorf("Trigger.TriggerBFEReload() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
