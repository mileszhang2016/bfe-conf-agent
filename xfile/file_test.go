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

package xfile

import (
	"errors"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func setupTempDir(t *testing.T) string {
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

	dir, err := ioutil.TempDir("", "conf-agent-xfile-")
	if err != nil {
		t.Fatalf("create temp dir fail: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestIsFileNotExistError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "other", err: errors.New("permission denied"), want: false},
		{name: "not_exist", err: errors.New("open /tmp/x: no such file or directory"), want: true},
		{name: "case_insensitive", err: fmt.Errorf("cp: No Such File Or Directory"), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsFileNotExistError(tt.err); got != tt.want {
				t.Errorf("IsFileNotExistError() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFileOverwrite(t *testing.T) {
	dir := setupTempDir(t)

	t.Run("create_nested_file", func(t *testing.T) {
		file := filepath.Join(dir, "a", "b", "conf.data")
		if err := FileOverwrite(file, []byte("v1")); err != nil {
			t.Fatalf("FileOverwrite() error = %v", err)
		}
		bs, err := ioutil.ReadFile(file)
		if err != nil || string(bs) != "v1" {
			t.Fatalf("read file = %q, err = %v, want v1", bs, err)
		}

		if err := FileOverwrite(file, []byte("v2")); err != nil {
			t.Fatalf("FileOverwrite() overwrite error = %v", err)
		}
		bs, err = ioutil.ReadFile(file)
		if err != nil || string(bs) != "v2" {
			t.Fatalf("read file after overwrite = %q, err = %v, want v2", bs, err)
		}
	})

	t.Run("fail_when_parent_is_file", func(t *testing.T) {
		parent := filepath.Join(dir, "plain_file")
		if err := FileOverwrite(parent, []byte("x")); err != nil {
			t.Fatalf("FileOverwrite() error = %v", err)
		}
		if err := FileOverwrite(filepath.Join(parent, "child"), []byte("y")); err == nil {
			t.Fatal("FileOverwrite() expected error when parent is a file")
		}
	})
}

func TestFileCopyRecursive(t *testing.T) {
	dir := setupTempDir(t)
	src := filepath.Join(dir, "src")
	if err := FileOverwrite(filepath.Join(src, "sub", "a.data"), []byte("hello")); err != nil {
		t.Fatal(err)
	}

	t.Run("copy_dir", func(t *testing.T) {
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, os.ModePerm); err != nil {
			t.Fatal(err)
		}
		if err := FileCopyRecursive(src, dst); err != nil {
			t.Fatalf("FileCopyRecursive() error = %v", err)
		}
		bs, err := ioutil.ReadFile(filepath.Join(dst, "src", "sub", "a.data"))
		if err != nil || string(bs) != "hello" {
			t.Fatalf("copied file = %q, err = %v", bs, err)
		}
	})

	t.Run("missing_src", func(t *testing.T) {
		err := FileCopyRecursive(filepath.Join(dir, "missing"), filepath.Join(dir, "dst"))
		if err == nil {
			t.Fatal("FileCopyRecursive() expected error for missing source")
		}
		if !IsFileNotExistError(err) {
			t.Fatalf("expected file-not-exist error, got %v", err)
		}
	})
}

func TestFileLink(t *testing.T) {
	dir := setupTempDir(t)
	target1 := filepath.Join(dir, "target1")
	target2 := filepath.Join(dir, "target2")
	if err := FileOverwrite(filepath.Join(target1, "v.data"), []byte("1")); err != nil {
		t.Fatal(err)
	}
	if err := FileOverwrite(filepath.Join(target2, "v.data"), []byte("2")); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(dir, "link")
	if err := FileLink(target1, link); err != nil {
		t.Fatalf("FileLink() error = %v", err)
	}
	assertLinkTarget(t, link, target1)

	if err := os.RemoveAll(link); err != nil {
		t.Fatal(err)
	}
	if err := FileLink(target2, link); err != nil {
		t.Fatalf("FileLink() relink error = %v", err)
	}
	assertLinkTarget(t, link, target2)

	if err := FileLink(filepath.Join(dir, "missing"), link); err != nil {
		t.Fatalf("FileLink() to missing target error = %v", err)
	}
}

func TestRenameFileIfNotLinkFile(t *testing.T) {
	dir := setupTempDir(t)

	t.Run("old_path_not_exist", func(t *testing.T) {
		err := RenameFileIfNotLinkFile(filepath.Join(dir, "missing"), filepath.Join(dir, "backup"))
		if err == nil {
			t.Fatal("expected error for missing oldPath")
		}
	})

	t.Run("already_link", func(t *testing.T) {
		realDir := filepath.Join(dir, "real")
		if err := FileOverwrite(filepath.Join(realDir, "a.data"), []byte("x")); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "link_dir")
		if err := FileLink(realDir, link); err != nil {
			t.Fatal(err)
		}
		if err := RenameFileIfNotLinkFile(link, filepath.Join(dir, "backup")); err != nil {
			t.Fatalf("RenameFileIfNotLinkFile() error = %v", err)
		}
		assertLinkTarget(t, link, realDir)
		if _, err := os.Stat(filepath.Join(dir, "backup")); !os.IsNotExist(err) {
			t.Fatal("backup should not exist for symlink")
		}
	})

	t.Run("normal_dir", func(t *testing.T) {
		normal := filepath.Join(dir, "normal")
		if err := FileOverwrite(filepath.Join(normal, "b.data"), []byte("y")); err != nil {
			t.Fatal(err)
		}
		backup := filepath.Join(dir, "normal_backup")
		if err := RenameFileIfNotLinkFile(normal, backup); err != nil {
			t.Fatalf("RenameFileIfNotLinkFile() error = %v", err)
		}
		assertLinkTarget(t, normal, backup)
		bs, err := ioutil.ReadFile(filepath.Join(normal, "b.data"))
		if err != nil || string(bs) != "y" {
			t.Fatalf("file via new link = %q, err = %v", bs, err)
		}
	})
}

func assertLinkTarget(t *testing.T, link, wantTarget string) {
	t.Helper()
	got, err := filepath.EvalSymlinks(link)
	if err != nil {
		t.Fatalf("EvalSymlinks(%s) error = %v", link, err)
	}
	want, err := filepath.EvalSymlinks(wantTarget)
	if err != nil {
		t.Fatalf("EvalSymlinks(%s) error = %v", wantTarget, err)
	}
	if got != want {
		t.Fatalf("link target = %s, want %s", got, want)
	}
}
