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

package agent

import (
	"testing"
	"time"

	"github.com/baidu/conf-agent/config"
)

func TestAgent_StartAndStop(t *testing.T) {
	rcs := []*config.ReloaderConfig{
		{
			Name:           "mod_a",
			ConfDir:        t.TempDir(),
			ReloadInterval: time.Hour,
			NormalFileTasks: []*config.NormalFileTaskConfig{
				{
					BFECluster:      "c1",
					ConfDir:         t.TempDir(),
					ConfAPI:         "http://127.0.0.1:1/inner-api/v1/configs/a",
					ConfFileName:    "a.data",
					ConfTaskTimeout: time.Millisecond,
				},
			},
		},
	}

	a, err := New(rcs)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if len(a.reloaders) != 1 {
		t.Fatalf("expected 1 reloader, got %d", len(a.reloaders))
	}

	done := make(chan struct{})
	go func() {
		a.Start()
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("Start() should block until Stop() is called")
	case <-time.After(20 * time.Millisecond):
	}

	a.Stop()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Start() did not return after Stop()")
	}
}
