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
	"strings"
	"testing"
	"time"
)

const validLoggerTOML = `
[Logger]
LogDir = "./log"
LogName = "conf_agent"
LogLevel = "INFO"
RotateWhen = "MIDNIGHT"
BackupCount = 2
Format = "%M"
`

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	dir, err := ioutil.TempDir("", "conf-agent-init-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	file := filepath.Join(dir, "conf-agent.toml")
	if err := ioutil.WriteFile(file, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestInit_DefaultsAndInheritance(t *testing.T) {
	content := validLoggerTOML + `
[Basic]
BFECluster = "default-cluster"
ConfServer = "http://api:8183"
ConfTaskHeaders = {"Authorization" = "Token t1"}
ExtraFileServer = "http://api:8183/inner-api/v1/configs/extra_files/"
ExtraFileTaskHeaders = {"Authorization" = "Token t2"}

[Reloaders.z_mod]
[[Reloaders.z_mod.NormalFileTasks]]
ConfAPI = "/inner-api/v1/configs/a"
ConfFileName = "a.data"

[Reloaders.a_mod]
BFECluster = "override-cluster"
ConfDir = "/custom/dir/a_mod"
BFEReloadAPI = "/reload/custom_a"
ReloadFile = "sub/rule.data"
BFEReloadTimeoutMs = 800
ReloadIntervalMs = 3000
CopyFiles = ["static.conf"]

[[Reloaders.a_mod.MultiKeyFileTasks]]
ConfAPI = "/inner-api/v1/configs/multi"
Key2ConfFile = {"HostTable" = "host.data"}

[[Reloaders.a_mod.ExtraFileTasks]]
ConfAPI = "/inner-api/v1/configs/extra"
ConfFileName = "server_cert_conf.data"
ExtraFileJSONPaths = ["$.Config.CertConf.*.ServerCertFile"]
`
	cfg, err := Init(writeConfigFile(t, content))
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if len(cfg.Reloaders) != 2 {
		t.Fatalf("expected 2 reloaders, got %d", len(cfg.Reloaders))
	}
	if cfg.Reloaders[0].Name != "a_mod" || cfg.Reloaders[1].Name != "z_mod" {
		t.Fatalf("reloaders should be sorted by name, got %s, %s", cfg.Reloaders[0].Name, cfg.Reloaders[1].Name)
	}
	if cfg.Logger.LogLevel != "INFO" || cfg.Logger.BackupCount != 2 {
		t.Fatalf("unexpected logger config: %+v", cfg.Logger)
	}

	a := cfg.Reloaders[0]
	if a.ConfDir != "/custom/dir/a_mod" || a.Trigger.ConfDir != "/custom/dir/a_mod" {
		t.Fatalf("unexpected ConfDir: %+v", a.Trigger)
	}
	if a.Trigger.BFEReloadAPI != "http://127.0.0.1:8421/reload/custom_a" {
		t.Fatalf("unexpected BFEReloadAPI: %s", a.Trigger.BFEReloadAPI)
	}
	if a.Trigger.ReloadFile != "sub/rule.data" {
		t.Fatalf("unexpected ReloadFile: %s", a.Trigger.ReloadFile)
	}
	if a.Trigger.BFEReloadTimeout != 800*time.Millisecond || a.ReloadInterval != 3*time.Second {
		t.Fatalf("unexpected timeout/interval: %+v", a)
	}
	if len(a.CopyFiles) != 1 || a.CopyFiles[0] != "static.conf" {
		t.Fatalf("unexpected CopyFiles: %v", a.CopyFiles)
	}

	mft := a.MultiJSONKeyFileTasks[0]
	if mft.BFECluster != "override-cluster" {
		t.Fatalf("expected overridden BFECluster, got %s", mft.BFECluster)
	}
	if mft.ConfAPI != "http://api:8183/inner-api/v1/configs/multi" {
		t.Fatalf("unexpected multi ConfAPI: %s", mft.ConfAPI)
	}
	if mft.ConfTaskHeaders["Authorization"] != "Token t1" || mft.ConfTaskTimeout != 2500*time.Millisecond {
		t.Fatalf("multi task should inherit Basic headers/timeout: %+v", mft)
	}

	eft := a.ExtraFileFileTasks[0]
	if eft.BFECluster != "override-cluster" {
		t.Fatalf("expected overridden BFECluster on extra task, got %s", eft.BFECluster)
	}
	if eft.ExtraFileServer != "http://api:8183/inner-api/v1/configs/extra_files/" {
		t.Fatalf("unexpected ExtraFileServer: %s", eft.ExtraFileServer)
	}
	if eft.ExtraFileTaskHeaders["Authorization"] != "Token t2" || eft.ExtraFileTaskTimeout != 2500*time.Millisecond {
		t.Fatalf("extra task should inherit Basic extra headers/timeout: %+v", eft)
	}
	if len(eft.JSONPaths) != 1 {
		t.Fatalf("expected 1 compiled JSONPath, got %d", len(eft.JSONPaths))
	}

	z := cfg.Reloaders[1]
	if z.ConfDir != "/home/work/bfe/conf/z_mod" {
		t.Fatalf("expected default ConfDir, got %s", z.ConfDir)
	}
	if z.Trigger.BFEReloadAPI != "http://127.0.0.1:8421/reload/z_mod" {
		t.Fatalf("unexpected default BFEReloadAPI: %s", z.Trigger.BFEReloadAPI)
	}
	if z.Trigger.BFEReloadTimeout != 1500*time.Millisecond || z.ReloadInterval != 10*time.Second {
		t.Fatalf("expected default timeout/interval, got %+v", z)
	}
	nft := z.NormalFileTasks[0]
	if nft.BFECluster != "default-cluster" || nft.ConfTaskTimeout != 2500*time.Millisecond {
		t.Fatalf("normal task should inherit Basic: %+v", nft)
	}
}

func TestInit_Errors(t *testing.T) {
	baseBasic := `
[Basic]
BFECluster = "c1"
ConfServer = "http://api:8183"
ExtraFileServer = "http://api:8183/extra/"
`

	tests := []struct {
		name    string
		content string
		wantSub string
	}{
		{
			name:    "missing_bfe_cluster",
			content: validLoggerTOML + "\n[Basic]\nConfServer=\"http://api\"\nExtraFileServer=\"http://api/extra/\"\n[Reloaders.m]\n[[Reloaders.m.NormalFileTasks]]\nConfAPI=\"/a\"\nConfFileName=\"a.data\"\n",
			wantSub: "BFECluster",
		},
		{
			name:    "missing_conf_server",
			content: validLoggerTOML + "\n[Basic]\nBFECluster=\"c1\"\nExtraFileServer=\"http://api/extra/\"\n[Reloaders.m]\n[[Reloaders.m.NormalFileTasks]]\nConfAPI=\"/a\"\nConfFileName=\"a.data\"\n",
			wantSub: "ConfServer",
		},
		{
			name:    "missing_extra_file_server",
			content: validLoggerTOML + "\n[Basic]\nBFECluster=\"c1\"\nConfServer=\"http://api\"\n[Reloaders.m]\n[[Reloaders.m.NormalFileTasks]]\nConfAPI=\"/a\"\nConfFileName=\"a.data\"\n",
			wantSub: "ExtraFileServer",
		},
		{
			name:    "no_tasks",
			content: validLoggerTOML + baseBasic + "\n[Reloaders.m]\n",
			wantSub: "reloader m should has at least one task",
		},
		{
			name:    "invalid_jsonpath",
			content: validLoggerTOML + baseBasic + "\n[Reloaders.m]\n[[Reloaders.m.ExtraFileTasks]]\nConfAPI=\"/a\"\nConfFileName=\"a.data\"\nExtraFileJSONPaths=[\"$[\"]\n",
			wantSub: "ExtraFileJSONPaths",
		},
		{
			name:    "invalid_log_level",
			content: strings.Replace(validLoggerTOML, `LogLevel = "INFO"`, `LogLevel = "VERBOSE"`, 1) + baseBasic + "\n[Reloaders.m]\n[[Reloaders.m.NormalFileTasks]]\nConfAPI=\"/a\"\nConfFileName=\"a.data\"\n",
			wantSub: "LogLevel",
		},
		{
			name:    "invalid_rotate_when",
			content: strings.Replace(validLoggerTOML, `RotateWhen = "MIDNIGHT"`, `RotateWhen = "YEARLY"`, 1) + baseBasic + "\n[Reloaders.m]\n[[Reloaders.m.NormalFileTasks]]\nConfAPI=\"/a\"\nConfFileName=\"a.data\"\n",
			wantSub: "RotateWhen",
		},
		{
			name:    "zero_reload_interval",
			content: validLoggerTOML + baseBasic + "\nReloadIntervalMs = -5\n[Reloaders.m]\n[[Reloaders.m.NormalFileTasks]]\nConfAPI=\"/a\"\nConfFileName=\"a.data\"\n",
			wantSub: "ReloadIntervalMs",
		},
		{
			name:    "empty_reloaders",
			content: validLoggerTOML + baseBasic,
			wantSub: "Reloaders",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Init(writeConfigFile(t, tt.content))
			if err == nil || !strings.Contains(err.Error(), tt.wantSub) {
				t.Fatalf("Init() error = %v, want substring %q", err, tt.wantSub)
			}
		})
	}
}

func TestInit_NestedTaskSliceNotDived(t *testing.T) {
	// Current behavior: task slices lack `validate:"dive"`, so empty ConfFileName
	// inside NormalFileTasks passes Init() and only fails later during file store.
	baseBasic := "[Basic]\nBFECluster=\"c1\"\nConfServer=\"http://api\"\nExtraFileServer=\"http://api/extra/\"\n"
	content := validLoggerTOML + baseBasic + "\n[Reloaders.m]\n[[Reloaders.m.NormalFileTasks]]\nConfAPI=\"/a\"\n"
	cfg, err := Init(writeConfigFile(t, content))
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if got := cfg.Reloaders[0].NormalFileTasks[0].ConfFileName; got != "" {
		t.Fatalf("ConfFileName = %q, want empty", got)
	}
}
