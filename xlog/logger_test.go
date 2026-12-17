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

package xlog

import (
	"context"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baidu/conf-agent/config"
)

func TestRandomLogID(t *testing.T) {
	id1 := RandomLogID()
	id2 := RandomLogID()
	parts1 := strings.Split(id1, "_")
	if len(parts1) != 2 || len(parts1[1]) != 3 {
		t.Fatalf("RandomLogID() = %q, want <unixnano>_<3 digits>", id1)
	}
	if id1 == id2 {
		t.Fatalf("expected distinct log IDs, both %q", id1)
	}
}

func TestLogContextAndFormat(t *testing.T) {
	ctx := NewContext(context.Background(), "tls_conf")
	lc := getLogContext(ctx)
	if lc.ReloaderName != "tls_conf" || lc.LogID == "" {
		t.Fatalf("unexpected log context: %+v", lc)
	}

	again := NewContext(ctx, "other_module")
	if getLogContext(again).ReloaderName != "tls_conf" {
		t.Fatal("NewContext should not overwrite existing log context")
	}

	info := InfoLogFormat(ctx, "probe", "url: ", "abc")
	if !strings.Contains(info, "module[        tls_conf]") || !strings.Contains(info, "topic[probe]") || !strings.Contains(info, "info[url: abc]") {
		t.Fatalf("unexpected InfoLogFormat: %s", info)
	}

	infoNoArgs := InfoLogFormat(ctx, "reload begin")
	if strings.Contains(infoNoArgs, "info[") {
		t.Fatalf("unexpected info field: %s", infoNoArgs)
	}

	errStr := ErrLogFormat(ctx, "store", fmt.Errorf("disk full"))
	if !strings.Contains(errStr, "topic[store]") || !strings.Contains(errStr, "err[disk full]") {
		t.Fatalf("unexpected ErrLogFormat: %s", errStr)
	}

	empty := getLogContext(context.Background())
	if empty.LogID != "" || empty.ReloaderName != "" {
		t.Fatalf("expected empty context, got %+v", empty)
	}
}

func TestFakeLogger(t *testing.T) {
	fl := &fakeLogger{}
	fl.Debug("debug %d", 1)
	fl.Info("info ", 2)
	fl.Info(struct{ A int }{A: 3})
	if err := fl.Error("err %s", "x"); err != nil {
		t.Fatalf("fakeLogger.Error() = %v", err)
	}
}

func TestInit(t *testing.T) {
	old := Default
	defer func() { Default = old }()

	dir, err := ioutil.TempDir("", "conf-agent-xlog-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	cfg := &config.LoggerConfig{
		LogDir:      dir,
		LogName:     "conf_agent_test",
		LogLevel:    "INFO",
		RotateWhen:  "MIDNIGHT",
		BackupCount: 1,
		Format:      "[%D %T] [%L] [%S] %M",
		StdOut:      false,
	}
	if err := Init(cfg); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	Default.Info("hello conf-agent")
	time.Sleep(50 * time.Millisecond)

	files, err := filepath.Glob(filepath.Join(dir, "conf_agent_test*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("expected log file in %s, got %v, err %v", dir, files, err)
	}
	bs, err := ioutil.ReadFile(files[0])
	if err != nil || !strings.Contains(string(bs), "hello conf-agent") {
		t.Fatalf("log content = %q, err = %v", bs, err)
	}

	fileAsDir := filepath.Join(dir, "not_a_dir")
	if err := ioutil.WriteFile(fileAsDir, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Init(&config.LoggerConfig{
		LogDir:      fileAsDir,
		LogName:     "bad",
		LogLevel:    "INFO",
		RotateWhen:  "MIDNIGHT",
		BackupCount: 1,
		Format:      "%M",
	}); err == nil {
		t.Fatal("Init() expected error when LogDir is a file")
	}
}
