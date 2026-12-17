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

package file_store

import (
	"context"
	"io/ioutil"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/baidu/conf-agent/xfile"
)

func setupStoreDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		old, ok := os.LookupEnv("MSYS")
		os.Setenv("MSYS", "winsymlinks:nativestrict")
		t.Cleanup(func() {
			if ok {
				os.Setenv("MSYS", old)
			} else {
				os.Unsetenv("MSYS")
			}
		})
	}
	dir, err := ioutil.TempDir("", "conf-agent-store-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestFileStore_StoreFile2TmpDir(t *testing.T) {
	root := setupStoreDir(t)
	confDir := filepath.Join(root, "tls_conf")

	if err := xfile.FileOverwrite(filepath.Join(confDir, "static.conf"), []byte("static")); err != nil {
		t.Fatal(err)
	}
	if err := xfile.FileOverwrite(filepath.Join(confDir, "sub", "extra.conf"), []byte("extra")); err != nil {
		t.Fatal(err)
	}

	fs, err := NewFileStore(confDir, []string{"static.conf", "sub", "missing.conf"})
	if err != nil {
		t.Fatal(err)
	}
	if got := fs.tmpDir("v1"); got != confDir+"_v1" {
		t.Fatalf("tmpDir() = %s", got)
	}

	ctx := context.Background()
	version := "20260730144012"
	files := map[string][]byte{
		"server_cert_conf.data": []byte("main"),
		"cert/server.crt":       []byte("cert"),
	}
	if err := fs.StoreFile2TmpDir(ctx, version, files); err != nil {
		t.Fatalf("StoreFile2TmpDir() error = %v", err)
	}

	tmpDir := fs.tmpDir(version)
	assertFileContent(t, filepath.Join(tmpDir, "server_cert_conf.data"), "main")
	assertFileContent(t, filepath.Join(tmpDir, "cert", "server.crt"), "cert")
	assertFileContent(t, filepath.Join(tmpDir, "static.conf"), "static")
	assertFileContent(t, filepath.Join(tmpDir, "sub", "extra.conf"), "extra")

	// Same version rebuild removes old tmpDir, then re-copies CopyFiles and writes new files.
	if err := fs.StoreFile2TmpDir(ctx, version, map[string][]byte{"only.data": []byte("new")}); err != nil {
		t.Fatalf("StoreFile2TmpDir() rebuild error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, "cert", "server.crt")); !os.IsNotExist(err) {
		t.Fatal("expected stale downloaded file to be removed on rebuild")
	}
	assertFileContent(t, filepath.Join(tmpDir, "static.conf"), "static")
	assertFileContent(t, filepath.Join(tmpDir, "only.data"), "new")
}

func TestFileStore_UpdateDefaultConfDir(t *testing.T) {
	root := setupStoreDir(t)
	confDir := filepath.Join(root, "mod")
	v1 := confDir + "_v1"
	v2 := confDir + "_v2"

	if err := xfile.FileOverwrite(filepath.Join(v1, "a.data"), []byte("1")); err != nil {
		t.Fatal(err)
	}
	if err := xfile.FileOverwrite(filepath.Join(v2, "a.data"), []byte("2")); err != nil {
		t.Fatal(err)
	}
	if err := xfile.FileLink(v1, confDir); err != nil {
		t.Fatal(err)
	}

	fs, err := NewFileStore(confDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.UpdateDefaultConfDir(context.Background(), "v2"); err != nil {
		t.Fatalf("UpdateDefaultConfDir() error = %v", err)
	}

	got, err := filepath.EvalSymlinks(confDir)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(v2)
	if got != want {
		t.Fatalf("active dir = %s, want %s", got, want)
	}
	if _, err := os.Stat(v1); !os.IsNotExist(err) {
		t.Fatal("expected old version dir v1 to be removed")
	}
	assertFileContent(t, filepath.Join(confDir, "a.data"), "2")

	missingStore, err := NewFileStore(filepath.Join(root, "never_existed"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := missingStore.UpdateDefaultConfDir(context.Background(), "v2"); err == nil {
		t.Fatal("expected error when ConfDir does not exist")
	}
}

func assertFileContent(t *testing.T, file, want string) {
	t.Helper()
	bs, err := ioutil.ReadFile(file)
	if err != nil || string(bs) != want {
		t.Fatalf("file %s = %q, err = %v, want %q", file, bs, err, want)
	}
}
