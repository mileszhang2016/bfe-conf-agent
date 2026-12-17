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

package testutil

import (
	"fmt"
	"io/ioutil"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baidu/conf-agent/agent"
	"github.com/baidu/conf-agent/config"
	"github.com/baidu/conf-agent/xfile"
)

// SetupSymlinkEnv 在 Windows Git Bash 环境下启用原生符号链接，避免 ln -sf 退化为目录复制。
func SetupSymlinkEnv(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		old, ok := os.LookupEnv("MSYS")
		_ = os.Setenv("MSYS", "winsymlinks:nativestrict")
		t.Cleanup(func() {
			if ok {
				_ = os.Setenv("MSYS", old)
			} else {
				_ = os.Unsetenv("MSYS")
			}
		})
	}
}

// InitActiveDir 模拟 BFE 初始部署：创建初始版本目录并建立 ConfDir 符号链接。
// bfe-conf-agent 的 UpdateDefaultConfDir 依赖 EvalSymlinks(ConfDir) 解析旧目录。
func InitActiveDir(t *testing.T, confDir, version string, files map[string][]byte) string {
	t.Helper()
	SetupSymlinkEnv(t)

	versionDir := confDir + "_" + version
	for name, content := range files {
		if err := xfile.FileOverwrite(filepath.Join(versionDir, name), content); err != nil {
			t.Fatalf("init active file %s fail: %v", name, err)
		}
	}
	if err := xfile.FileLink(versionDir, confDir); err != nil {
		t.Fatalf("init symlink %s -> %s fail: %v", confDir, versionDir, err)
	}
	return versionDir
}

// AgentRunner 封装集成测试中 Agent 的启动与停止。
// bfe-conf-agent 的 Agent.Stop() 非幂等，这里通过 sync.Once 保证只停止一次。
type AgentRunner struct {
	agent   *agent.Agent
	confDir string
	once    sync.Once
}

// ReloaderOption 用于自定义 ReloaderConfig。
type ReloaderOption func(*config.ReloaderConfig)

// WithCopyFiles 设置需要从激活目录复制的静态文件列表。
func WithCopyFiles(files []string) ReloaderOption {
	return func(rc *config.ReloaderConfig) {
		rc.CopyFiles = files
	}
}

// WithReloadFile 设置 BFE reload 时附加的子文件/子目录。
func WithReloadFile(file string) ReloaderOption {
	return func(rc *config.ReloaderConfig) {
		rc.Trigger.ReloadFile = file
	}
}

// WithBFEReloadAPI 覆盖默认的 BFE reload API 路径。
func WithBFEReloadAPI(api string) ReloaderOption {
	return func(rc *config.ReloaderConfig) {
		rc.Trigger.BFEReloadAPI = api
	}
}

// WithReloadInterval 设置轮询周期。
func WithReloadInterval(d time.Duration) ReloaderOption {
	return func(rc *config.ReloaderConfig) {
		rc.ReloadInterval = d
	}
}

// StartReloader 基于 mock api-server 与 mock BFE 启动一个单模块 Agent。
func StartReloader(t *testing.T, module, confDir string, confServer, bfeServer *url.URL, opts ...ReloaderOption) *AgentRunner {
	t.Helper()
	SetupSymlinkEnv(t)

	rc := &config.ReloaderConfig{
		Name:           module,
		ReloadInterval: 200 * time.Millisecond,
		ConfDir:        confDir,
		Trigger: config.TriggerConfig{
			BFEReloadAPI:     fmt.Sprintf("%s/reload/%s", bfeServer.String(), module),
			BFEReloadTimeout: 2 * time.Second,
			ConfDir:          confDir,
		},
		NormalFileTasks: []*config.NormalFileTaskConfig{
			{
				BFECluster:      "default",
				ConfDir:         confDir,
				ConfAPI:         fmt.Sprintf("%s/inner-api/v1/configs/%s", confServer.String(), module),
				ConfFileName:    fmt.Sprintf("%s.json", module),
				ConfTaskHeaders: map[string]string{"Authorization": "Token integration"},
				ConfTaskTimeout: 2 * time.Second,
			},
		},
	}

	for _, opt := range opts {
		opt(rc)
	}
	return StartAgent(t, []*config.ReloaderConfig{rc}, confDir)
}

// StartAgent 启动包含一个或多个 ReloaderConfig 的 Agent。
func StartAgent(t *testing.T, rcs []*config.ReloaderConfig, confDir string) *AgentRunner {
	t.Helper()
	ag, err := agent.New(rcs)
	if err != nil {
		t.Fatalf("agent.New fail: %v", err)
	}

	runner := &AgentRunner{agent: ag, confDir: confDir}
	go ag.Start()

	t.Cleanup(runner.Stop)
	return runner
}

// Stop 停止 Agent（幂等）。
func (r *AgentRunner) Stop() {
	r.once.Do(func() {
		if r.agent != nil {
			r.agent.Stop()
		}
	})
}

// ConfDir 返回模块配置目录。
func (r *AgentRunner) ConfDir() string {
	return r.confDir
}

// WaitForReload 等待 BFE 收到至少 minCount 次 reload，且 ConfDir 符号链接已指向有效目录。
func (r *AgentRunner) WaitForReload(t *testing.T, bfe *MockBFEServer, minCount int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if bfe.ReloadCount() >= minCount {
			if target, err := CurrentTarget(r.confDir); err == nil && target != "" {
				// 兼容 ReloadFile 子路径：reload path 可能指向版本目录或其子文件
				reloadPath := filepath.ToSlash(bfe.LastReloadPath())
				activeDir := filepath.ToSlash(target)
				if reloadPath == activeDir || strings.HasPrefix(reloadPath, activeDir+"/") {
					return
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for reload count >= %d, got %d", minCount, bfe.ReloadCount())
}

func (r *AgentRunner) mustTarget() string {
	target, err := filepath.EvalSymlinks(r.confDir)
	if err != nil {
		return ""
	}
	return target
}

// CurrentTarget 解析 ConfDir 符号链接的真实目录。
func CurrentTarget(confDir string) (string, error) {
	return filepath.EvalSymlinks(confDir)
}

// MustTarget 解析 ConfDir 符号链接的真实目录，失败则终止测试。
func MustTarget(t *testing.T, confDir string) string {
	t.Helper()
	target, err := filepath.EvalSymlinks(confDir)
	if err != nil {
		t.Fatalf("eval symlink %s fail: %v", confDir, err)
	}
	return target
}

// ListVersionDirs 列出 parentDir 下所有 {module}_* 目录。
func ListVersionDirs(t *testing.T, parentDir, module string) []string {
	t.Helper()
	entries, err := ioutil.ReadDir(parentDir)
	if err != nil {
		t.Fatalf("read dir %s fail: %v", parentDir, err)
	}
	var dirs []string
	prefix := module + "_"
	for _, e := range entries {
		if e.IsDir() && len(e.Name()) > len(prefix) && e.Name()[:len(prefix)] == prefix {
			dirs = append(dirs, e.Name())
		}
	}
	return dirs
}

// ParsePortFromURL 从 URL 中解析端口号。
func ParsePortFromURL(rawURL string) int {
	u, err := url.Parse(rawURL)
	if err != nil || u.Port() == "" {
		return 80
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil {
		return 80
	}
	return p
}
