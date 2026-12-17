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

package prober

import (
	"context"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baidu/conf-agent/config"
	"github.com/ohler55/ojg/jp"
)

func mustParseJSONPaths(t *testing.T, paths ...string) []jp.Expr {
	t.Helper()
	out := make([]jp.Expr, 0, len(paths))
	for _, p := range paths {
		expr, err := jp.ParseString(p)
		if err != nil {
			t.Fatalf("parse JSONPath %q fail: %v", p, err)
		}
		out = append(out, expr)
	}
	return out
}

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := ioutil.TempDir("", "conf-agent-prober-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestCalculateVersion(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
		wantErr bool
	}{
		{name: "empty", content: "", want: ""},
		{name: "null", content: "null", want: ""},
		{name: "timestamp", content: `{"Version":"2026-07-30 14:40:12"}`, want: "20260730144012"},
		{name: "empty_version", content: `{"Version":"v"}`, want: "00000000000000"},
		{name: "missing_version", content: `{"Rules":[]}`, want: "00000000000000"},
		{name: "bad_json", content: `{bad`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := calculateVersion([]byte(tt.content))
			if (err != nil) != tt.wantErr {
				t.Fatalf("calculateVersion() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("calculateVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadLocalVersion(t *testing.T) {
	dir := tempDir(t)

	v, err := loadLocalVersion(filepath.Join(dir, "missing.data"))
	if err != nil || v != "" {
		t.Fatalf("missing file: v=%q, err=%v", v, err)
	}

	file := filepath.Join(dir, "exist.data")
	if err := ioutil.WriteFile(file, []byte(`{"Version":"20260730144012"}`), 0644); err != nil {
		t.Fatal(err)
	}
	v, err = loadLocalVersion(file)
	if err != nil || v != "20260730144012" {
		t.Fatalf("valid file: v=%q, err=%v", v, err)
	}

	bad := filepath.Join(dir, "bad.data")
	if err := ioutil.WriteFile(bad, []byte(`{bad`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadLocalVersion(bad); err == nil || !strings.Contains(err.Error(), "bad file content") {
		t.Fatalf("bad file: err=%v", err)
	}
}

func TestNormalFileTask_FetchConfFiles(t *testing.T) {
	dir := tempDir(t)
	confDir := filepath.Join(dir, "mod_tls")
	if err := ioutil.WriteFile(filepath.Join(dir, "placeholder"), []byte(""), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(confDir, os.ModePerm); err != nil {
		t.Fatal(err)
	}
	if err := ioutil.WriteFile(filepath.Join(confDir, "tls.data"), []byte(`{"Version":"2026-07-30 13:38:56"}`), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("no_update", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("version") != "20260730133856" || r.URL.Query().Get("bfe_cluster") != "c1" {
				t.Errorf("unexpected query: %s", r.URL.RawQuery)
			}
			if r.Header.Get("Authorization") != "Token abc" {
				t.Errorf("unexpected Authorization: %s", r.Header.Get("Authorization"))
			}
			fmt.Fprint(w, `{"ErrNum":200,"Data":null}`)
		}))
		defer ts.Close()

		task, err := NewNormalFileTask(config.NormalFileTaskConfig{
			BFECluster:      "c1",
			ConfDir:         confDir,
			ConfAPI:         ts.URL,
			ConfFileName:    "tls.data",
			ConfTaskHeaders: map[string]string{"Authorization": "Token abc"},
			ConfTaskTimeout: time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		got, err := task.FetchConfFiles(context.Background())
		if err != nil || len(got) != 0 {
			t.Fatalf("FetchConfFiles() = %v, err %v", got, err)
		}
	})

	t.Run("has_update", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"ErrNum":200,"Data":{"Version":"20260730144012","Certs":[]}}`)
		}))
		defer ts.Close()

		task, err := NewNormalFileTask(config.NormalFileTaskConfig{
			BFECluster:      "c1",
			ConfDir:         confDir,
			ConfAPI:         ts.URL,
			ConfFileName:    "tls.data",
			ConfTaskTimeout: time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		got, err := task.FetchConfFiles(context.Background())
		if err != nil || len(got) != 1 {
			t.Fatalf("FetchConfFiles() = %v, err %v", got, err)
		}
		if got[0].Name != "tls.data" || got[0].Version != "20260730144012" {
			t.Fatalf("unexpected file result: %+v", got[0])
		}
	})

	t.Run("server_error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer ts.Close()

		task, err := NewNormalFileTask(config.NormalFileTaskConfig{
			ConfDir:         confDir,
			ConfAPI:         ts.URL,
			ConfFileName:    "tls.data",
			ConfTaskTimeout: time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := task.FetchConfFiles(context.Background()); err == nil {
			t.Fatal("expected error for HTTP 500")
		}
	})
}

func TestMultiKeyFileTask_FetchConfFiles(t *testing.T) {
	dir := tempDir(t)
	confDir := filepath.Join(dir, "server_data_conf")
	if err := os.MkdirAll(confDir, os.ModePerm); err != nil {
		t.Fatal(err)
	}
	if err := ioutil.WriteFile(filepath.Join(confDir, "host.data"), []byte(`{"Version":"20260730133856"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ioutil.WriteFile(filepath.Join(confDir, "route.data"), []byte(`{"Version":"20260730133859"}`), 0644); err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("version") != "20260730133859" {
			t.Errorf("expected max local version, got %s", r.URL.Query().Get("version"))
		}
		fmt.Fprint(w, `{"ErrNum":200,"Data":{`+
			`"HostTable":{"Version":"20260730144012"},`+
			`"RouteTable":{"Version":"20260730144013"}`+
			`}}`)
	}))
	defer ts.Close()

	task, err := NewMultiKeyFileTask(config.MultiJSONKeyFileTaskConfig{
		BFECluster: "c1",
		ConfDir:    confDir,
		ConfAPI:    ts.URL,
		Key2ConfFile: map[string]string{
			"HostTable":  "host.data",
			"RouteTable": "route.data",
			"MissingKey": "missing.data",
		},
		ConfTaskTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := task.FetchConfFiles(context.Background())
	if err != nil {
		t.Fatalf("FetchConfFiles() error = %v", err)
	}
	versions := map[string]string{}
	for _, f := range got {
		versions[f.Name] = f.Version
	}
	if len(versions) != 2 || versions["host.data"] != "20260730144012" || versions["route.data"] != "20260730144013" {
		t.Fatalf("unexpected multi-key results: %+v", versions)
	}
}

func TestRemoveDirVersionInfo(t *testing.T) {
	tests := []struct {
		in         string
		wantRemote string
		wantLocal  string
		wantErr    bool
	}{
		{in: "tls_conf_20260730144012/cert/server.crt", wantRemote: "tls_conf/cert/server.crt", wantLocal: "cert/server.crt"},
		{in: "tls_conf_1/server.crt", wantRemote: "tls_conf/server.crt", wantLocal: "server.crt"},
		{in: "server.crt", wantErr: true},
		{in: "gslb/server.crt", wantErr: true},
		{in: "tls_conf/server.crt", wantRemote: "tls/server.crt", wantLocal: "server.crt"},
		{in: "tls_conf_/server.crt", wantErr: true},
	}
	for _, tt := range tests {
		remote, local, err := removeDirVersionInfo(tt.in)
		if (err != nil) != tt.wantErr {
			t.Fatalf("removeDirVersionInfo(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
		}
		if remote != tt.wantRemote || local != tt.wantLocal {
			t.Fatalf("removeDirVersionInfo(%q) = (%q, %q), want (%q, %q)", tt.in, remote, local, tt.wantRemote, tt.wantLocal)
		}
	}
}

func TestExtraFileTask_FetchConfFiles(t *testing.T) {
	dir := tempDir(t)
	confDir := filepath.Join(dir, "tls_conf")
	if err := os.MkdirAll(confDir, os.ModePerm); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/main", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"ErrNum":200,"Data":{"Version":"20260730144012","Config":{"CertConf":{"default":{"ServerCertFile":"tls_conf_20260730144012/cert/server.crt"}}}}}`)
	})
	mux.HandleFunc("/extra/tls_conf/cert/server.crt", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token extra" {
			t.Errorf("unexpected extra file header: %s", r.Header.Get("Authorization"))
		}
		fmt.Fprint(w, "CERT-DATA")
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	c := config.ExtraFileTaskConfig{
		NormalFileTaskConfig: config.NormalFileTaskConfig{
			BFECluster:      "c1",
			ConfDir:         confDir,
			ConfAPI:         ts.URL + "/main",
			ConfFileName:    "server_cert_conf.data",
			ConfTaskTimeout: time.Second,
		},
		ExtraFileServer:      ts.URL + "/extra/",
		ExtraFileTaskHeaders: map[string]string{"Authorization": "Token extra"},
		ExtraFileTaskTimeout: time.Second,
	}
	task, err := NewExtraFileTask(c)
	if err != nil {
		t.Fatal(err)
	}
	task.config.JSONPaths = mustParseJSONPaths(t, "$.Config.CertConf.*.ServerCertFile")

	got, err := task.FetchConfFiles(context.Background())
	if err != nil {
		t.Fatalf("FetchConfFiles() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 files, got %d", len(got))
	}
	foundCert := false
	for _, f := range got {
		if f.Name == "cert/server.crt" {
			foundCert = true
			if string(f.Content) != "CERT-DATA" {
				t.Fatalf("cert content = %s", f.Content)
			}
		}
	}
	if !foundCert {
		t.Fatalf("expected cert/server.crt in results: %+v", got)
	}
}

func TestProber_Probe(t *testing.T) {
	dir := tempDir(t)
	confDir := filepath.Join(dir, "mod")
	if err := os.MkdirAll(confDir, os.ModePerm); err != nil {
		t.Fatal(err)
	}

	t.Run("aggregate_and_error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/bad" {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			fmt.Fprintf(w, `{"ErrNum":200,"Data":{"Version":"20260730144012","Path":%q}}`, r.URL.Path)
		}))
		defer ts.Close()

		nfts := []*config.NormalFileTaskConfig{
			{ConfDir: confDir, ConfAPI: ts.URL + "/a", ConfFileName: "a.data", ConfTaskTimeout: time.Second},
			{ConfDir: confDir, ConfAPI: ts.URL + "/b", ConfFileName: "b.data", ConfTaskTimeout: time.Second},
		}
		p, err := NewProber(nfts, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := p.Probe(context.Background())
		if err != nil || len(got) != 2 {
			t.Fatalf("Probe() = %v, err %v", got, err)
		}

		badProber, err := NewProber([]*config.NormalFileTaskConfig{
			{ConfDir: confDir, ConfAPI: ts.URL + "/a", ConfFileName: "a.data", ConfTaskTimeout: time.Second},
			{ConfDir: confDir, ConfAPI: ts.URL + "/bad", ConfFileName: "bad.data", ConfTaskTimeout: time.Second},
		}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := badProber.Probe(context.Background()); err == nil {
			t.Fatal("expected Probe() error when a task fails")
		}
	})
}
