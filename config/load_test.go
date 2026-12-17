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

package config

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConf(t *testing.T) {
	dir, err := ioutil.TempDir("", "conf-agent-config-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	t.Run("success", func(t *testing.T) {
		file := filepath.Join(dir, "ok.toml")
		if err := ioutil.WriteFile(file, []byte("[Basic]\nBFECluster = \"c1\"\nBFEMonitorPort = 9000\n"), 0644); err != nil {
			t.Fatal(err)
		}
		out := &ConfigFile{}
		if err := LoadConf(file, out); err != nil {
			t.Fatalf("LoadConf() error = %v", err)
		}
		if out.Basic.BFECluster != "c1" || out.Basic.BFEMonitorPort != 9000 {
			t.Fatalf("unexpected parsed config: %+v", out.Basic)
		}
	})

	t.Run("missing_file", func(t *testing.T) {
		if err := LoadConf(filepath.Join(dir, "missing.toml"), &ConfigFile{}); err == nil {
			t.Fatal("expected error for missing file")
		}
	})

	t.Run("invalid_toml", func(t *testing.T) {
		file := filepath.Join(dir, "bad.toml")
		if err := ioutil.WriteFile(file, []byte("[Basic\nBFECluster = "), 0644); err != nil {
			t.Fatal(err)
		}
		if err := LoadConf(file, &ConfigFile{}); err == nil {
			t.Fatal("expected error for invalid TOML")
		}
	})
}
