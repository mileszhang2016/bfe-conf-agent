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

package fault_tolerance_test

import (
	"fmt"
	"io/ioutil"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/baidu/conf-agent/config"
	"github.com/baidu/conf-agent/integration/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFaultTolerance_MissingCopyFileSkipped(t *testing.T) {
	root := t.TempDir()
	module := "mod_tls"
	confDir := filepath.Join(root, module)
	v1 := "20260101120000"
	v2 := "20260101120001"

	confServer := testutil.NewMockConfigServer(t)
	bfeServer := testutil.NewMockBFEServer(t)
	confURL, err := url.Parse(confServer.URL())
	require.NoError(t, err)
	bfeURL, err := url.Parse(bfeServer.URL())
	require.NoError(t, err)

	testutil.InitActiveDir(t, confDir, v1, map[string][]byte{
		module + ".json": []byte(fmt.Sprintf(`{"Version":%q}`, v1)),
		"static.conf":    []byte("keep-me"),
	})
	confServer.SetSingleConfig(module, v2)

	runner := testutil.StartReloader(t, module, confDir, confURL, bfeURL,
		testutil.WithCopyFiles([]string{"static.conf", "never_existed.data"}))
	runner.WaitForReload(t, bfeServer, 1, 5*time.Second)
	runner.Stop()

	target := testutil.MustTarget(t, confDir)
	assert.Equal(t, confDir+"_"+v2, target)
	bs, err := ioutil.ReadFile(filepath.Join(target, "static.conf"))
	require.NoError(t, err)
	assert.Equal(t, "keep-me", string(bs))
	assert.NoFileExists(t, filepath.Join(target, "never_existed.data"))
}

func TestFaultTolerance_APIServerErrorAndRecovery(t *testing.T) {
	root := t.TempDir()
	module := "mod_tls"
	confDir := filepath.Join(root, module)
	v1 := "20260101120000"
	v2 := "20260101120001"

	confServer := testutil.NewMockConfigServer(t)
	bfeServer := testutil.NewMockBFEServer(t)
	confURL, err := url.Parse(confServer.URL())
	require.NoError(t, err)
	bfeURL, err := url.Parse(bfeServer.URL())
	require.NoError(t, err)

	target1 := testutil.InitActiveDir(t, confDir, v1, map[string][]byte{
		module + ".json": []byte(fmt.Sprintf(`{"Version":%q}`, v1)),
	})
	confServer.SetSingleConfig(module, v2)
	confServer.SetFail(module, true)

	runner := testutil.StartReloader(t, module, confDir, confURL, bfeURL)
	defer runner.Stop()

	time.Sleep(500 * time.Millisecond)
	assert.Equal(t, 0, bfeServer.ReloadCount(), "API failure must not trigger BFE reload")
	assert.Equal(t, target1, testutil.MustTarget(t, confDir))

	confServer.SetFail(module, false)
	runner.WaitForReload(t, bfeServer, 1, 5*time.Second)
	assert.Equal(t, confDir+"_"+v2, testutil.MustTarget(t, confDir))
}

func TestFaultTolerance_BFEHTTP500KeepsActiveDir(t *testing.T) {
	root := t.TempDir()
	module := "mod_tls"
	confDir := filepath.Join(root, module)
	v1 := "20260101120000"
	v2 := "20260101120001"

	confServer := testutil.NewMockConfigServer(t)
	bfeServer := testutil.NewMockBFEServer(t)
	confURL, err := url.Parse(confServer.URL())
	require.NoError(t, err)
	bfeURL, err := url.Parse(bfeServer.URL())
	require.NoError(t, err)

	target1 := testutil.InitActiveDir(t, confDir, v1, map[string][]byte{
		module + ".json": []byte(fmt.Sprintf(`{"Version":%q}`, v1)),
	})
	confServer.SetSingleConfig(module, v2)
	bfeServer.SetStatusCode(http.StatusInternalServerError)

	runner := testutil.StartReloader(t, module, confDir, confURL, bfeURL)
	defer runner.Stop()

	require.Eventually(t, func() bool { return bfeServer.ReloadCount() >= 1 }, 5*time.Second, 20*time.Millisecond)
	time.Sleep(300 * time.Millisecond)
	assert.Equal(t, target1, testutil.MustTarget(t, confDir))
	assert.ElementsMatch(t, []string{module + "_" + v1, module + "_" + v2}, testutil.ListVersionDirs(t, root, module))
}

func TestFaultTolerance_MultiModuleIsolation(t *testing.T) {
	root := t.TempDir()
	v1 := "20260101120000"
	v2 := "20260101120001"

	confServer := testutil.NewMockConfigServer(t)
	bfeServer := testutil.NewMockBFEServer(t)

	confDirA := filepath.Join(root, "mod_a")
	confDirB := filepath.Join(root, "mod_b")

	testutil.InitActiveDir(t, confDirA, v1, map[string][]byte{
		"mod_a.json": []byte(fmt.Sprintf(`{"Version":%q}`, v1)),
	})
	testutil.InitActiveDir(t, confDirB, v1, map[string][]byte{
		"mod_b.json": []byte(fmt.Sprintf(`{"Version":%q}`, v1)),
	})

	confServer.SetSingleConfig("mod_a", v2)
	confServer.SetFail("mod_a", true)
	confServer.SetSingleConfig("mod_b", v2)

	newRC := func(module, confDir string) *config.ReloaderConfig {
		return &config.ReloaderConfig{
			Name:           module,
			ConfDir:        confDir,
			ReloadInterval: 200 * time.Millisecond,
			Trigger: config.TriggerConfig{
				BFEReloadAPI:     bfeServer.URL() + "/reload/" + module,
				BFEReloadTimeout: 2 * time.Second,
				ConfDir:          confDir,
			},
			NormalFileTasks: []*config.NormalFileTaskConfig{
				{
					BFECluster:      "default",
					ConfDir:         confDir,
					ConfAPI:         confServer.URL() + "/inner-api/v1/configs/" + module,
					ConfFileName:    module + ".json",
					ConfTaskTimeout: 2 * time.Second,
				},
			},
		}
	}

	runner := testutil.StartAgent(t, []*config.ReloaderConfig{
		newRC("mod_a", confDirA),
		newRC("mod_b", confDirB),
	}, confDirB)
	defer runner.Stop()

	runner.WaitForReload(t, bfeServer, 1, 5*time.Second)
	assert.Equal(t, confDirB+"_"+v2, testutil.MustTarget(t, confDirB))
	assert.Equal(t, confDirA+"_"+v1, testutil.MustTarget(t, confDirA))
}
