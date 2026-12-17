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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// ConfigData 描述单个模块在模拟 api-server 中的配置状态。
// 当 IsMultiKey 为 false 时，Data 为单对象配置；为 true 时，Data 为 map[string]interface{}。
type ConfigData struct {
	Version    string
	Data       interface{}
	StatusCode int
	Fail       bool
}

// MockConfigServer 模拟 api-server 的 InnerAPI 配置导出接口与静态扩展文件下载接口。
type MockConfigServer struct {
	server *httptest.Server

	mu        sync.RWMutex
	configs   map[string]ConfigData
	extraFile map[string][]byte
	requests  []ConfigRequest
}

// ConfigRequest 记录一次配置拉取请求的关键参数。
type ConfigRequest struct {
	Path       string
	Module     string
	Version    string
	BFECluster string
	AuthHeader string
}

// NewMockConfigServer 创建模拟 api-server。
func NewMockConfigServer(t *testing.T) *MockConfigServer {
	m := &MockConfigServer{
		configs:   make(map[string]ConfigData),
		extraFile: make(map[string][]byte),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/inner-api/v1/configs/extra_files/", m.handleExtraFile)
	mux.HandleFunc("/inner-api/v1/configs/", m.handleConfig)
	m.server = httptest.NewServer(mux)

	t.Cleanup(func() { m.server.Close() })
	return m
}

func (m *MockConfigServer) handleConfig(w http.ResponseWriter, r *http.Request) {
	module := r.URL.Path[len("/inner-api/v1/configs/"):]
	version := r.URL.Query().Get("version")
	cluster := r.URL.Query().Get("bfe_cluster")

	m.mu.Lock()
	m.requests = append(m.requests, ConfigRequest{
		Path:       r.URL.Path,
		Module:     module,
		Version:    version,
		BFECluster: cluster,
		AuthHeader: r.Header.Get("Authorization"),
	})
	cfg, ok := m.configs[module]
	m.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if !ok || cfg.Fail || cfg.StatusCode >= 400 {
		code := cfg.StatusCode
		if code < 400 {
			code = http.StatusInternalServerError
		}
		w.WriteHeader(code)
		fmt.Fprint(w, `{"ErrNum":500,"Data":null}`)
		return
	}

	if version == cfg.Version {
		fmt.Fprint(w, `{"ErrNum":200,"Data":null}`)
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ErrNum": 200,
		"Data":   cfg.Data,
	})
}

func (m *MockConfigServer) handleExtraFile(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Path[len("/inner-api/v1/configs/extra_files/"):]

	m.mu.RLock()
	content, ok := m.extraFile[key]
	m.mu.RUnlock()

	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_, _ = w.Write(content)
}

// SetConfig 设置或更新指定模块的配置。
func (m *MockConfigServer) SetConfig(module, version string, data interface{}) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.configs[module] = ConfigData{Version: version, Data: data}
}

// SetSingleConfig 设置单对象配置，自动生成 {"Version": version, "Rules": [...]}。
func (m *MockConfigServer) SetSingleConfig(module, version string) {
	m.SetConfig(module, version, map[string]interface{}{
		"Version": version,
		"Rules":   []string{"rule_" + version},
	})
}

// SetMultiKeyConfig 设置多 Key 配置，value 为各子配置对象。
func (m *MockConfigServer) SetMultiKeyConfig(module, version string, data map[string]interface{}) {
	m.SetConfig(module, version, data)
}

// SetFail 设置模块接口是否返回错误。
func (m *MockConfigServer) SetFail(module string, fail bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg := m.configs[module]
	cfg.Fail = fail
	if fail && cfg.StatusCode < 400 {
		cfg.StatusCode = http.StatusInternalServerError
	}
	if !fail && cfg.StatusCode >= 400 {
		cfg.StatusCode = 0
	}
	m.configs[module] = cfg
}

// SetExtraFile 设置可供下载的扩展文件，path 格式如 "tls_conf/cert/server.crt"。
func (m *MockConfigServer) SetExtraFile(path string, content []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.extraFile[path] = content
}

// Requests 返回已收到的配置拉取请求快照。
func (m *MockConfigServer) Requests() []ConfigRequest {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ConfigRequest, len(m.requests))
	copy(out, m.requests)
	return out
}

// LastRequest 返回指定模块最近一次拉取请求。
func (m *MockConfigServer) LastRequest(module string) (ConfigRequest, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := len(m.requests) - 1; i >= 0; i-- {
		if m.requests[i].Module == module {
			return m.requests[i], true
		}
	}
	return ConfigRequest{}, false
}

// URL 返回模拟 api-server 地址。
func (m *MockConfigServer) URL() string {
	return m.server.URL
}

// MockBFEServer 模拟 BFE Monitor 端口的 /reload/{module} 接口。
type MockBFEServer struct {
	server *httptest.Server

	mu         sync.RWMutex
	reloads    []string
	shouldFail bool
	statusCode int
}

// NewMockBFEServer 创建模拟 BFE 服务器。
func NewMockBFEServer(t *testing.T) *MockBFEServer {
	m := &MockBFEServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/reload/", m.handleReload)
	m.server = httptest.NewServer(mux)

	t.Cleanup(func() { m.server.Close() })
	return m
}

func (m *MockBFEServer) handleReload(w http.ResponseWriter, r *http.Request) {
	reloadPath := r.URL.Query().Get("path")

	m.mu.Lock()
	m.reloads = append(m.reloads, reloadPath)
	fail := m.shouldFail
	code := m.statusCode
	m.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if code >= 400 {
		w.WriteHeader(code)
		fmt.Fprint(w, `{"error":"http error"}`)
		return
	}
	if fail {
		fmt.Fprint(w, `{"error":"reload failed"}`)
		return
	}
	fmt.Fprint(w, `{"error":null}`)
}

// ReloadCount 返回收到的 reload 请求总数。
func (m *MockBFEServer) ReloadCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.reloads)
}

// LastReloadPath 返回最近一次 reload 请求的 path 参数。
func (m *MockBFEServer) LastReloadPath() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.reloads) == 0 {
		return ""
	}
	return m.reloads[len(m.reloads)-1]
}

// SetFail 设置 BFE reload 是否返回业务错误（HTTP 200 + {"error":...}）。
func (m *MockBFEServer) SetFail(fail bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.shouldFail = fail
}

// SetStatusCode 设置 BFE reload 返回的 HTTP 状态码（默认 200）。
func (m *MockBFEServer) SetStatusCode(code int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.statusCode = code
}

// URL 返回模拟 BFE 服务器地址。
func (m *MockBFEServer) URL() string {
	return m.server.URL
}
