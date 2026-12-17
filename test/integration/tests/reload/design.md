# conf-agent 配置加载与热加载集成测试设计文档

## 1. 模块概述

本目录验证 `conf-agent` 从 `api-server` 拉取配置、写入版本目录、触发 BFE 热加载到切换符号链接的完整数据流（`prober → file_store → trigger → update`）。

采用**进程内集成**方式：
- 使用 `httptest.Server` 模拟 `api-server` InnerAPI、静态扩展文件下载接口和 BFE `/reload/{module}` 接口；
- 通过 `agent.Agent` 启动真实的 `Reloader` 轮询 goroutine；
- 预置初始版本目录与 `ConfDir` 符号链接（模拟 BFE 冷启动完成后的状态），通过文件系统状态断言验证行为。

## 2. 接口列表

| 编号 | 接口名称 | 方法 | 路径 | 说明 |
|------|----------|------|------|------|
| CA-RL-1 | 获取模块配置 | GET | `/inner-api/v1/configs/{module}` | 模拟 `api-server` InnerAPI，携带 `version`、`bfe_cluster` 查询参数；版本一致返回 `Data:null` |
| CA-RL-2 | 下载扩展文件 | GET | `/inner-api/v1/configs/extra_files/{path}` | 模拟证书等扩展文件下载 |
| CA-RL-3 | 触发 BFE 热加载 | GET | `/reload/{module}` | 模拟 BFE reload，校验 `path` 参数，返回 `{"error":null}` |

## 3. 测试用例统计

| 场景 | 测试用例数 |
|------|-----------|
| 单文件配置升级与旧目录清理 | 1 |
| 版本未变化时不触发 reload | 1 |
| BFE reload 失败后保持旧版本并恢复 | 1 |
| 多 Key 配置任务（MultiKeyFileTask） | 1 |
| 带扩展文件配置任务（ExtraFileTask） | 1 |
| ReloadFile 子路径热加载 | 1 |
| **合计** | **6** |

## 4. 测试场景详细设计

### 4.1 CA-RL-001：TestReload_NormalFileTaskSwitchAndCleanup

1. 预置激活目录 `mod_tls -> mod_tls_20260101120000`，内含 `mod_tls.json` 与 `static.conf`；`CopyFiles = ["static.conf"]`。
2. `api-server` 返回版本 `20260101120001`，启动 Agent。
3. 断言 BFE 收到 1 次 reload，`path` 指向 `mod_tls_20260101120001`；符号链接切换到新目录；新配置与 `static.conf` 内容正确；旧目录 `mod_tls_20260101120000` 被删除，仅保留当前版本目录。
4. 校验 `api-server` 收到的请求参数：`version=20260101120000`、`bfe_cluster=default`、`Authorization: Token integration`。
5. 将版本升级至 `20260101120002`，断言链接再次切换，`20260101120001` 被清理。

### 4.2 CA-RL-002：TestReload_NoUpdateSkipsBFETrigger

1. 预置激活版本 `20260101120000`，`api-server` 返回相同版本。
2. 启动 Agent 并等待 3 个以上轮询周期（600ms）。
3. 断言 BFE reload 调用次数为 0，符号链接未变化，磁盘上无新增版本目录。

### 4.3 CA-RL-003：TestReload_BFEFailureKeepsOldVersionAndRecovers

1. 预置激活版本 v1，`api-server` 返回 v2，模拟 BFE 返回 `{"error":"reload failed"}`。
2. 等待至少 2 次失败重试，断言符号链接仍指向 v1，v1 配置未被修改，v2 目录保留在磁盘上。
3. 恢复 BFE 正常返回 `{"error":null}`，断言下一轮轮询自动切换至 v2 并清理 v1。

### 4.4 CA-RL-004：TestReload_MultiKeyFileTask

1. 预置 `server_data_conf` v1（含 `host_rule.data`、`route_rule.data`）。
2. 模拟接口返回 `HostTable` 与 `RouteTable` 两个 key，配置 `Key2ConfFile` 映射，BFE reload 路径自定义为 `/reload/tls_conf/server_data_conf`。
3. 断言两个本地文件均更新为 v2 内容，符号链接切换，旧目录清理。

### 4.5 CA-RL-005：TestReload_ExtraFileTask

1. 预置 `tls_conf` v1。
2. 主配置接口返回 v2，其中证书路径为 `tls_conf_20260101120001/cert/server.crt` 与 `server.key`；静态文件接口提供对应 PEM 内容。
3. 配置 `ExtraFileJSONPaths` 提取证书与私钥路径。
4. 断言新版本目录同时包含主配置、下载的 `cert/server.crt`、`cert/server.key` 以及 `CopyFiles` 复制的 `tls_rule_conf.data`。

### 4.6 CA-RL-006：TestReload_ReloadFileSubPath

1. 预置 `mod_ai_token_auth` v1，配置 `ReloadFile = "token_rule.data"`。
2. 断言 BFE reload 请求的 `path` 参数指向版本目录下的 `token_rule.data` 子文件，且 `mod_ai_token_auth.conf` 已通过 `CopyFiles` 继承。

## 5. 运行方式

```bash
cd test/integration
go test -v -count=1 ./tests/reload/
```
