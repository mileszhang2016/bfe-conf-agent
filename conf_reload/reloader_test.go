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

package conf_reload

import (
	"context"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/baidu/conf-agent/config"
	"github.com/baidu/conf-agent/xfile"
)

func TestReloader_reload(t *testing.T) {
	if runtime.GOOS == "windows" {
		old, ok := os.LookupEnv("MSYS")
		os.Setenv("MSYS", "winsymlinks:nativestrict")
		defer func() {
			if ok {
				os.Setenv("MSYS", old)
			} else {
				os.Unsetenv("MSYS")
			}
		}()
	}

	dir, err := ioutil.TempDir("", "conf-agent-reloader-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	confDir := filepath.Join(dir, "mod_tls")
	oldVersion := "20260730133856"
	newVersion := "20260730144012"

	if err := xfile.FileOverwrite(filepath.Join(confDir+"_"+oldVersion, "tls.data"), []byte(`{"Version":"20260730133856"}`)); err != nil {
		t.Fatal(err)
	}
	if err := xfile.FileOverwrite(filepath.Join(confDir+"_"+oldVersion, "static.conf"), []byte("static")); err != nil {
		t.Fatal(err)
	}
	if err := xfile.FileLink(confDir+"_"+oldVersion, confDir); err != nil {
		t.Fatal(err)
	}

	newAPIMode := func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"ErrNum":200,"Data":{"Version":%q,"Certs":[]}}`, newVersion)
	}
	apiMode := newAPIMode
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if apiMode == nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		apiMode(w, r)
	}))
	defer apiServer.Close()

	reloadCalls := 0
	bfeMode := "ok"
	bfeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reloadCalls++
		wantPath := confDir + "_" + newVersion
		if got := r.URL.Query().Get("path"); got != wantPath {
			t.Errorf("BFE reload path = %q, want %q", got, wantPath)
		}
		if bfeMode == "ok" {
			fmt.Fprint(w, `{"error":null}`)
		} else {
			fmt.Fprint(w, `{"error":"reload failed"}`)
		}
	}))
	defer bfeServer.Close()

	rc := &config.ReloaderConfig{
		Name:           "mod_tls",
		ConfDir:        confDir,
		ReloadInterval: time.Second,
		CopyFiles:      []string{"static.conf"},
		NormalFileTasks: []*config.NormalFileTaskConfig{
			{
				BFECluster:      "c1",
				ConfDir:         confDir,
				ConfAPI:         apiServer.URL,
				ConfFileName:    "tls.data",
				ConfTaskTimeout: time.Second,
			},
		},
		Trigger: config.TriggerConfig{
			BFEReloadAPI:     bfeServer.URL,
			BFEReloadTimeout: time.Second,
			ConfDir:          confDir,
		},
	}

	r, err := NewReloader(rc)
	if err != nil {
		t.Fatalf("NewReloader() error = %v", err)
	}
	ctx := context.Background()

	// 1. Probe failure: BFE not triggered.
	apiMode = nil
	r.reload(ctx)
	if reloadCalls != 0 {
		t.Fatalf("expected no BFE reload on probe failure, got %d", reloadCalls)
	}
	assertActiveVersion(t, confDir, oldVersion)

	// 2. No update: BFE not triggered.
	apiMode = func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"ErrNum":200,"Data":null}`)
	}
	r.reload(ctx)
	if reloadCalls != 0 {
		t.Fatalf("expected no BFE reload on null data, got %d", reloadCalls)
	}

	// 3. BFE reload failure: symlink stays on old version.
	apiMode = newAPIMode
	bfeMode = "fail"
	r.reload(ctx)
	if reloadCalls != 1 {
		t.Fatalf("expected 1 BFE reload attempt, got %d", reloadCalls)
	}
	assertActiveVersion(t, confDir, oldVersion)

	// 4. Success: new version dir stored, CopyFiles copied, symlink switched and old dir removed.
	bfeMode = "ok"
	r.reload(ctx)
	if reloadCalls != 2 {
		t.Fatalf("expected 2 BFE reload attempts, got %d", reloadCalls)
	}
	assertActiveVersion(t, confDir, newVersion)
	bs, err := ioutil.ReadFile(filepath.Join(confDir, "static.conf"))
	if err != nil || string(bs) != "static" {
		t.Fatalf("static.conf = %q, err = %v", bs, err)
	}
	bs, err = ioutil.ReadFile(filepath.Join(confDir, "tls.data"))
	if err != nil || string(bs) != fmt.Sprintf(`{"Version":%q,"Certs":[]}`, newVersion) {
		t.Fatalf("tls.data = %q, err = %v", bs, err)
	}
	if _, err := os.Stat(confDir + "_" + oldVersion); !os.IsNotExist(err) {
		t.Fatal("expected old version dir removed")
	}
}

func assertActiveVersion(t *testing.T, confDir, wantVersion string) {
	t.Helper()
	got, err := filepath.EvalSymlinks(confDir)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(confDir + "_" + wantVersion)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("active version dir = %s, want %s", got, want)
	}
}
