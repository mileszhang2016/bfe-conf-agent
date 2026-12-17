# conf-agent 集成测试

本目录存放 `conf-agent` 的集成测试，采用**进程内集成**方式测试完整的配置下发流程。

## 测试范围

- 模拟 `api-server` InnerAPI 配置导出接口（单对象、多 Key、静态扩展文件）；
- 模拟 BFE `/reload/{module}` 热加载接口（业务错误、HTTP 500）；
- 通过 `agent.Agent` 启动真实 `Reloader` 轮询；
- 验证三类文件任务（`NormalFileTask`、`MultiKeyFileTask`、`ExtraFileTask`）、`CopyFiles` 静态文件继承、`ReloadFile` 子路径热加载、符号链接切换与旧版本目录清理；
- 验证异常场景下的容错与多模块故障隔离。

## 目录结构

```text
bfe-conf-agent/test/integration/
├── go.mod / go.sum
├── README.md
├── testutil/
│   ├── mock_server.go              # mock api-server 与 BFE
│   └── runner.go                   # Agent/Reloader 启动、停止与等待辅助
└── tests/
    ├── reload/
    │   ├── reload_test.go          # 配置加载、热加载、目录切换集成测试
    │   └── design.md               # 测试场景与用例说明
    └── fault_tolerance/
        ├── fault_tolerance_test.go # 容错与多模块隔离集成测试
        └── design.md               # 测试场景与用例说明
```

## 运行方式

```bash
cd bfe-conf-agent/test/integration
go mod tidy
go test -v -count=1 ./tests/...
```

## 设计说明

`conf-agent` 没有数据库或外部中间件依赖，因此采用**进程内集成**：

- 使用 `httptest.Server` 模拟上游 `api-server` 和 BFE Monitor 端口；
- 每个用例预置初始版本目录与 `ConfDir` 符号链接（模拟 BFE 初始部署状态），直接驱动 `agent.Agent` 运行；
- 通过文件系统状态（符号链接目标、版本目录内容、旧目录清理）和 mock 服务收到的请求参数进行断言。

这种方式覆盖了 `prober → file_store → trigger → update` 的完整链路，同时无需编译外部二进制或准备真实 BFE 环境。

> 注意：在 Windows 上运行时，测试通过 `MSYS=winsymlinks:nativestrict` 调用 Git Bash 的 `ln -sf` 创建原生符号链接；在 Linux 上可直接运行。
