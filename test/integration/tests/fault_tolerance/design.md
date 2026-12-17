# conf-agent 容错与多模块隔离集成测试设计文档

## 1. 模块概述

本目录验证 `conf-agent` 在异常场景下的容错行为：缺失静态文件、上游 `api-server` 故障、BFE 返回 HTTP 500 以及多模块并行时的故障隔离。

## 2. 测试用例统计

| 场景 | 测试用例数 |
|------|-----------|
| CopyFiles 源文件缺失跳过 | 1 |
| api-server 故障恢复后自动下发 | 1 |
| BFE 返回 HTTP 500 保持当前版本 | 1 |
| 多模块故障隔离 | 1 |
| **合计** | **4** |

## 3. 测试场景详细设计

### 3.1 CA-FT-001：TestFaultTolerance_MissingCopyFileSkipped

- **前提**：激活目录 v1 含 `static.conf`，但缺少 `CopyFiles` 中声明的 `never_existed.data`。
- **步骤**：升级至 v2，触发 reload。
- **断言**：`cp -rf` 报 `No such file or directory` 时仅记录 Info 日志并跳过，reload 正常完成；`static.conf` 被复制到新版本目录。

### 3.2 CA-FT-002：TestFaultTolerance_APIServerErrorAndRecovery

- **前提**：激活目录 v1，`api-server` 初始返回 HTTP 500。
- **步骤**：
  1. 启动 Agent，等待多个轮询周期；
  2. 恢复 `api-server` 返回 v2 配置。
- **断言**：故障期间 BFE reload 次数为 0，符号链接保持 v1；恢复后自动拉取 v2 并切换符号链接。

### 3.3 CA-FT-003：TestFaultTolerance_BFEHTTP500KeepsActiveDir

- **前提**：激活目录 v1，`api-server` 返回 v2，BFE reload 接口返回 HTTP 500。
- **步骤**：启动 Agent，等待至少 1 次 reload 请求。
- **断言**：HTTP 非 200 判定为 reload 失败，不执行 `UpdateDefaultConfDir`，符号链接保持 v1。

### 3.4 CA-FT-004：TestFaultTolerance_MultiModuleIsolation

- **前提**：同一 Agent 管理 `mod_a` 和 `mod_b`；`mod_a` 的上游接口持续返回 500，`mod_b` 正常下发 v2。
- **步骤**：启动 Agent，等待 `mod_b` 完成 reload。
- **断言**：`mod_b` 成功切换至 v2 目录，`mod_a` 保持 v1 不受影响。

## 4. 版本目录管理约定

当前 `bfe-conf-agent` 在 BFE 热加载成功并切换符号链接后，会立即删除上一个版本目录（仅保留当前激活版本，无 `.conf-agent-version` 标记或多版本保留配置），因此本目录仅针对 `bfe-conf-agent` 已有代码契约设计用例。

## 5. 运行方式

```bash
cd test/integration
go test -v -count=1 ./tests/fault_tolerance/
```
