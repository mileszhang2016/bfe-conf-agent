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

package reload_test

import (
	"fmt"
	"io/ioutil"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baidu/conf-agent/config"
	"github.com/baidu/conf-agent/integration/testutil"
	"github.com/ohler55/ojg/jp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReload_NormalFileTaskSwitchAndCleanup(t *testing.T) {
	root := t.TempDir()
	module := "mod_tls"
	confDir := filepath.Join(root, module)
	v1 := "20260101120000"
	v2 := "20260101120001"
	v3 := "20260101120002"

	confServer := testutil.NewMockConfigServer(t)
	bfeServer := testutil.NewMockBFEServer(t)
	confURL, err := url.Parse(confServer.URL())
	require.NoError(t, err)
	bfeURL, err := url.Parse(bfeServer.URL())
	require.NoError(t, err)

	testutil.InitActiveDir(t, confDir, v1, map[string][]byte{
		module + ".json": []byte(fmt.Sprintf(`{"Version":%q,"Rules":["rule_init"]}`, v1)),
		"static.conf":    []byte("static-v1"),
	})
	confServer.SetSingleConfig(module, v2)

	runner := testutil.StartReloader(t, module, confDir, confURL, bfeURL,
		testutil.WithCopyFiles([]string{"static.conf"}))

	runner.WaitForReload(t, bfeServer, 1, 5*time.Second)
	target2 := testutil.MustTarget(t, confDir)
	assert.Equal(t, confDir+"_"+v2, target2)
	assert.Equal(t, confDir+"_"+v2, bfeServer.LastReloadPath())

	assertFileContains(t, filepath.Join(confDir, module+".json"), v2)
	assertFileContains(t, filepath.Join(confDir, "static.conf"), "static-v1")
	assert.NoDirExists(t, confDir+"_"+v1, "old version dir should be removed after switch")
	assert.Equal(t, []string{module + "_" + v2}, testutil.ListVersionDirs(t, root, module))

	lastReq, ok := confServer.LastRequest(module)
	require.True(t, ok)
	assert.Equal(t, v1, lastReq.Version)
	assert.Equal(t, "default", lastReq.BFECluster)
	assert.Equal(t, "Token integration", lastReq.AuthHeader)

	// Bump to v3: v2 should be replaced and cleaned up.
	confServer.SetSingleConfig(module, v3)
	runner.WaitForReload(t, bfeServer, 2, 5*time.Second)
	runner.Stop()

	target3 := testutil.MustTarget(t, confDir)
	assert.Equal(t, confDir+"_"+v3, target3)
	assertFileContains(t, filepath.Join(target3, module+".json"), "rule_"+v3)
	assert.NoDirExists(t, confDir+"_"+v2)
	assert.Equal(t, []string{module + "_" + v3}, testutil.ListVersionDirs(t, root, module))
}

func TestReload_NoUpdateSkipsBFETrigger(t *testing.T) {
	root := t.TempDir()
	module := "mod_tls"
	confDir := filepath.Join(root, module)
	v1 := "20260101120000"

	confServer := testutil.NewMockConfigServer(t)
	bfeServer := testutil.NewMockBFEServer(t)
	confURL, err := url.Parse(confServer.URL())
	require.NoError(t, err)
	bfeURL, err := url.Parse(bfeServer.URL())
	require.NoError(t, err)

	target1 := testutil.InitActiveDir(t, confDir, v1, map[string][]byte{
		module + ".json": []byte(fmt.Sprintf(`{"Version":%q}`, v1)),
	})
	confServer.SetSingleConfig(module, v1)

	runner := testutil.StartReloader(t, module, confDir, confURL, bfeURL)
	defer runner.Stop()

	// Allow several polling cycles to run.
	time.Sleep(600 * time.Millisecond)

	assert.Equal(t, 0, bfeServer.ReloadCount(), "no reload should be triggered when version unchanged")
	assert.Equal(t, target1, testutil.MustTarget(t, confDir))
	assert.Equal(t, []string{module + "_" + v1}, testutil.ListVersionDirs(t, root, module))
}

func TestReload_BFEFailureKeepsOldVersionAndRecovers(t *testing.T) {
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
	bfeServer.SetFail(true)

	runner := testutil.StartReloader(t, module, confDir, confURL, bfeURL)

	// Wait until at least 2 failed attempts happened.
	require.Eventually(t, func() bool { return bfeServer.ReloadCount() >= 2 }, 5*time.Second, 20*time.Millisecond)
	assert.Equal(t, target1, testutil.MustTarget(t, confDir), "symlink should stay on v1 when BFE reload fails")
	assert.DirExists(t, confDir+"_"+v2, "new version dir should remain on disk for inspection")
	assertFileContains(t, filepath.Join(confDir, module+".json"), v1)

	// Recover BFE; the next poll should switch to v2 and remove v1.
	bfeServer.SetFail(false)
	runner.WaitForReload(t, bfeServer, bfeServer.ReloadCount()+1, 5*time.Second)
	runner.Stop()

	assert.Equal(t, confDir+"_"+v2, testutil.MustTarget(t, confDir))
	assertFileContains(t, filepath.Join(confDir, module+".json"), v2)
	assert.NoDirExists(t, confDir+"_"+v1)
}

func TestReload_MultiKeyFileTask(t *testing.T) {
	root := t.TempDir()
	module := "server_data_conf"
	confDir := filepath.Join(root, module)
	v1 := "20260101120000"
	v2 := "20260101120001"

	confServer := testutil.NewMockConfigServer(t)
	bfeServer := testutil.NewMockBFEServer(t)

	testutil.InitActiveDir(t, confDir, v1, map[string][]byte{
		"host_rule.data":  []byte(fmt.Sprintf(`{"Version":%q,"Hosts":["a"]}`, v1)),
		"route_rule.data": []byte(fmt.Sprintf(`{"Version":%q,"Routes":["r1"]}`, v1)),
	})
	confServer.SetMultiKeyConfig("tls_conf/server_data_conf", v2, map[string]interface{}{
		"HostTable":  map[string]interface{}{"Version": v2, "Hosts": []string{"a", "b"}},
		"RouteTable": map[string]interface{}{"Version": v2, "Routes": []string{"r1", "r2"}},
	})

	rc := &config.ReloaderConfig{
		Name:           module,
		ConfDir:        confDir,
		ReloadInterval: 200 * time.Millisecond,
		CopyFiles:      []string{"host_rule.data", "route_rule.data"},
		Trigger: config.TriggerConfig{
			BFEReloadAPI:     bfeServer.URL() + "/reload/tls_conf/server_data_conf",
			BFEReloadTimeout: 2 * time.Second,
			ConfDir:          confDir,
		},
		MultiJSONKeyFileTasks: []*config.MultiJSONKeyFileTaskConfig{
			{
				BFECluster: "default",
				ConfDir:    confDir,
				ConfAPI:    confServer.URL() + "/inner-api/v1/configs/tls_conf/server_data_conf",
				Key2ConfFile: map[string]string{
					"HostTable":  "host_rule.data",
					"RouteTable": "route_rule.data",
				},
				ConfTaskTimeout: 2 * time.Second,
			},
		},
	}

	runner := testutil.StartAgent(t, []*config.ReloaderConfig{rc}, confDir)
	runner.WaitForReload(t, bfeServer, 1, 5*time.Second)
	runner.Stop()

	target := testutil.MustTarget(t, confDir)
	assert.Equal(t, confDir+"_"+v2, target)
	assertFileContains(t, filepath.Join(target, "host_rule.data"), `"b"`)
	assertFileContains(t, filepath.Join(target, "route_rule.data"), `"r2"`)
	assert.NoDirExists(t, confDir+"_"+v1)
}

func TestReload_ExtraFileTask(t *testing.T) {
	root := t.TempDir()
	module := "tls_conf"
	confDir := filepath.Join(root, module)
	v1 := "20260101120000"
	v2 := "20260101120001"

	confServer := testutil.NewMockConfigServer(t)
	bfeServer := testutil.NewMockBFEServer(t)

	testutil.InitActiveDir(t, confDir, v1, map[string][]byte{
		"server_cert_conf.data": []byte(fmt.Sprintf(`{"Version":%q}`, v1)),
		"tls_rule_conf.data":    []byte("static-tls-rule"),
	})

	confServer.SetExtraFile(module+"/cert/server.crt", []byte("PEM-CERT"))
	confServer.SetExtraFile(module+"/cert/server.key", []byte("PEM-KEY"))
	confServer.SetConfig("protocol/server_cert_conf", v2, map[string]interface{}{
		"Version": v2,
		"Config": map[string]interface{}{
			"CertConf": map[string]interface{}{
				"default": map[string]interface{}{
					"ServerCertFile": module + "_" + v2 + "/cert/server.crt",
					"ServerKeyFile":  module + "_" + v2 + "/cert/server.key",
				},
			},
		},
	})

	rc := &config.ReloaderConfig{
		Name:           module,
		ConfDir:        confDir,
		ReloadInterval: 200 * time.Millisecond,
		CopyFiles:      []string{"tls_rule_conf.data"},
		Trigger: config.TriggerConfig{
			BFEReloadAPI:     bfeServer.URL() + "/reload/tls_conf",
			BFEReloadTimeout: 2 * time.Second,
			ConfDir:          confDir,
		},
		ExtraFileFileTasks: []*config.ExtraFileTaskConfig{
			{
				NormalFileTaskConfig: config.NormalFileTaskConfig{
					BFECluster:      "default",
					ConfDir:         confDir,
					ConfAPI:         confServer.URL() + "/inner-api/v1/configs/protocol/server_cert_conf",
					ConfFileName:    "server_cert_conf.data",
					ConfTaskTimeout: 2 * time.Second,
				},
				ExtraFileServer:      confServer.URL() + "/inner-api/v1/configs/extra_files/",
				ExtraFileTaskTimeout: 2 * time.Second,
			},
		},
	}
	exprs, err := parseJSONPaths("$.Config.CertConf.*.ServerCertFile", "$.Config.CertConf.*.ServerKeyFile")
	require.NoError(t, err)
	rc.ExtraFileFileTasks[0].JSONPaths = exprs

	runner := testutil.StartAgent(t, []*config.ReloaderConfig{rc}, confDir)
	runner.WaitForReload(t, bfeServer, 1, 5*time.Second)
	runner.Stop()

	target := testutil.MustTarget(t, confDir)
	assert.Equal(t, confDir+"_"+v2, target)
	assertFileContains(t, filepath.Join(target, "server_cert_conf.data"), v2)
	assertFileContains(t, filepath.Join(target, "cert", "server.crt"), "PEM-CERT")
	assertFileContains(t, filepath.Join(target, "cert", "server.key"), "PEM-KEY")
	assertFileContains(t, filepath.Join(target, "tls_rule_conf.data"), "static-tls-rule")
	assert.NoDirExists(t, confDir+"_"+v1)
}

func TestReload_ReloadFileSubPath(t *testing.T) {
	root := t.TempDir()
	module := "mod_ai_token_auth"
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
		"token_rule.data":        []byte(fmt.Sprintf(`{"Version":%q}`, v1)),
		"mod_ai_token_auth.conf": []byte("[mod_ai_token_auth]\n"),
	})
	confServer.SetSingleConfig(module, v2)

	runner := testutil.StartReloader(t, module, confDir, confURL, bfeURL,
		testutil.WithCopyFiles([]string{"mod_ai_token_auth.conf"}),
		testutil.WithReloadFile("token_rule.data"))
	runner.WaitForReload(t, bfeServer, 1, 5*time.Second)
	runner.Stop()

	wantPath := confDir + "_" + v2 + "/token_rule.data"
	assert.True(t, strings.HasSuffix(filepath.ToSlash(bfeServer.LastReloadPath()), "/"+v2+"/token_rule.data") ||
		bfeServer.LastReloadPath() == wantPath, "unexpected reload path: %s", bfeServer.LastReloadPath())
	assert.FileExists(t, filepath.Join(confDir, "mod_ai_token_auth.conf"))
}

func assertFileContains(t *testing.T, file, substr string) {
	t.Helper()
	bs, err := ioutil.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(bs), substr)
}

func parseJSONPaths(paths ...string) ([]jp.Expr, error) {
	out := make([]jp.Expr, 0, len(paths))
	for _, p := range paths {
		expr, err := jp.ParseString(p)
		if err != nil {
			return nil, err
		}
		out = append(out, expr)
	}
	return out, nil
}
