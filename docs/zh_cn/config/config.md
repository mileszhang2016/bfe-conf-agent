# 配置说明

- 配置文件使用 `toml` 数据格式，默认路径为 `./conf/conf-agent.toml`（可通过启动参数 `-c` 和 `-cf` 指定）。
- 配置分为 3 部分：
    - `Logger`：日志相关，必填，启动时按照配置初始化文件日志对象。
    - `Basic`：基础配置，作为 `Reloader` 配置的缺省配置。当 `Reloader` 未配置对应字段时，会使用 `Basic` 配置填充。建议配置好 `Basic`，仅在需要个性化配置时覆盖 `Reloader` 字段。
    - `Reloaders`：reload 任务列表，每个 key 对应一个 BFE 配置模块。

## 1 Logger 配置

| Key | 数据类型 | 含义 | 必填 | 默认值 | 说明 |
| - | - | - | - | - | - |
| LogDir | string | 日志文件目录 | Y | - | |
| LogName | string | 日志文件名 | Y | - | |
| LogLevel | string | 日志等级 | Y | - | 可选：DEBUG、TRACE、INFO、WARNING、ERROR、CRITICAL |
| RotateWhen | string | 日志文件切割策略 | Y | - | 可选：M（每分钟）、H（每小时）、D（每天）、MIDNIGHT（午夜切割） |
| BackupCount | int | 日志文件保留数量 | Y | - | 必须大于等于 1 |
| Format | string | 日志消息格式 | Y | - | 例如 `[%D %T] [%L] [%S] %M` |
| StdOut | bool | 日志内容是否同时输出到控制台 | N | false | |

## 2 Basic 配置

| Key | 数据类型 | 含义 | 必填 | 默认值 | 说明 |
| - | - | - | - | - | - |
| BFECluster | string | 当前所在的 BFE 集群名 | Y | - | 拉取配置时作为 `bfe_cluster` 查询参数传给 `api-server` |
| BFEConfDir | string | BFE 配置根目录 | N | /home/work/bfe/conf | 各模块未指定 `ConfDir` 时，使用 `{BFEConfDir}/{模块名}` |
| BFEMonitorPort | int | BFE Monitor 端口号 | N | 8421 | 触发 BFE 热加载时访问 `http://127.0.0.1:{BFEMonitorPort}` |
| BFEReloadTimeoutMs | int | BFE reload 请求超时（毫秒） | N | 1500 | 必须大于等于 1 |
| ReloadIntervalMs | int | 配置拉取时间间隔（毫秒） | N | 10000 | 必须大于等于 1 |
| ConfServer | string | `api-server` 服务地址，用来拉取配置 | Y | - | 例如 `http://127.0.0.1:8183` |
| ConfTaskHeaders | map\<string\>string | 配置请求 Header | N | - | `api-server` 会对请求鉴权，通常需要设置 `Authorization` 头，[通过 Dashboard 获取 Token](https://github.com/bfenetworks/dashboard/blob/develop/docs/zh-cn/user-guide/system-view/user-management.md#token%E7%AE%A1%E7%90%86) |
| ConfTaskTimeoutMs | int | 配置拉取超时（毫秒） | N | 2500 | 必须大于等于 1 |
| ExtraFileServer | string | 静态扩展文件服务地址前缀，用来拉取证书等扩展文件 | Y | - | 例如 `http://127.0.0.1:8183/inner-api/v1/configs/extra_files/` |
| ExtraFileTaskHeaders | map\<string\>string | 静态文件请求 Header | N | - | 同 `ConfTaskHeaders`，通常需要设置 `Authorization` 头 |
| ExtraFileTaskTimeoutMs | int | 静态文件拉取超时（毫秒） | N | 2500 | 必须大于等于 1 |

## 3 Reloaders 配置

`Reloaders` 是 `map<string>Reloader` 数据类型，key 为模块名（如 `tls_conf`、`server_data_conf`、`mod_ai_token_auth`），value 为该模块的详细配置。

每个 Reloader 的配置如下：

| Key | 数据类型 | 含义 | 必填 | 默认值 | 说明 |
| - | - | - | - | - | - |
| BFECluster | string | 该模块所属的 BFE 集群名 | N | 同 Basic.BFECluster | 若未设置则继承 `Basic.BFECluster` |
| ConfDir | string | 模块配置本地正式目录（符号链接路径） | N | {BFEConfDir}/{模块名} | 版本目录为 `{ConfDir}_{version}`，BFE 通过 `{ConfDir}` 访问最新配置 |
| BFEReloadAPI | string | BFE reload API 路径 | N | /reload/{模块名} | 见 [数据面 reload](https://www.bfe-networks.net/zh_cn/operation/reload/)，如 `/reload/gslb_data_conf` |
| BFEReloadTimeoutMs | int | BFE reload 超时设置（毫秒） | N | 同 Basic.BFEReloadTimeoutMs | 若未设置使用 `Basic` 配置 |
| ReloadIntervalMs | int | 拉取时间间隔（毫秒） | N | 同 Basic.ReloadIntervalMs | 若未设置使用 `Basic` 配置 |
| ReloadFile | string | BFE reload 时指定的子文件/子目录 | N | - | 若设置，BFE reload URL 的 `path` 参数会追加 `/{ReloadFile}`，常用于只需加载某个子配置的场景 |
| CopyFiles | []string | 需要保留的文件/目录列表 | N | - | 某些 BFE 冷启动必需、但不通过 `api-server` 导出的静态配置，会从当前 `{ConfDir}` 复制到新版临时目录 |
| NormalFileTasks | []NormalFileTask | 普通配置文件任务列表 | N | - | 详见 3.1 |
| MultiKeyFileTasks | []MultiKeyFileTask | 多 Key 配置文件任务列表 | N | - | 详见 3.2 |
| ExtraFileTasks | []ExtraFileTask | 带扩展文件的配置文件任务列表 | N | - | 详见 3.3 |

文件任务的定义如下：

- **NormalFileTask**：一个配置导出 API 对应一个本地配置文件。
- **MultiKeyFileTask**：一个配置导出 API 对应多个本地配置文件。API 返回多个配置文件的内容，每个 key 映射为一个本地配置文件。
- **ExtraFileTask**：与 `NormalFileTask` 类似，但需要进一步解析主配置内容，提取其依赖的扩展文件路径并下载到本地。

一个 Reloader 可以定义多种类型的任务，每种类型也可以有多个任务；三类任务合计**必须至少定义一个**，否则启动校验失败。

### 3.1 Reloader.NormalFileTasks

| Key | 数据类型 | 含义 | 必填 | 默认值 | 说明 |
| - | - | - | - | - | - |
| ConfAPI | string | `api-server` 配置导出 API 路径 | Y | - | 与 `ConfServer` 拼接为完整 URL |
| ConfFileName | string | 本地保存的文件名 | Y | - | 最终文件名为：`{ConfDir}_{version}/{ConfFileName}` |
| ConfServer | string | `api-server` 服务地址 | N | 同 Basic.ConfServer | 若未设置使用 `Basic` 配置 |
| ConfTaskHeaders | map\<string\>string | 配置请求 Header | N | 同 Basic.ConfTaskHeaders | 若未设置使用 `Basic` 配置 |
| ConfTaskTimeoutMs | int | 配置拉取超时（毫秒） | N | 同 Basic.ConfTaskTimeoutMs | 若未设置使用 `Basic` 配置 |

### 3.2 Reloader.MultiKeyFileTasks

| Key | 数据类型 | 含义 | 必填 | 默认值 | 说明 |
| - | - | - | - | - | - |
| ConfAPI | string | `api-server` 配置导出 API 路径 | Y | - | 与 `ConfServer` 拼接为完整 URL |
| Key2ConfFile | map\<string\>string | 返回 JSON 中的 key 与本地文件名的映射 | Y | - | 最终文件名为：`{ConfDir}_{version}/{ConfFileName}` |
| ConfServer | string | `api-server` 服务地址 | N | 同 Basic.ConfServer | 若未设置使用 `Basic` 配置 |
| ConfTaskHeaders | map\<string\>string | 配置请求 Header | N | 同 Basic.ConfTaskHeaders | 若未设置使用 `Basic` 配置 |
| ConfTaskTimeoutMs | int | 配置拉取超时（毫秒） | N | 同 Basic.ConfTaskTimeoutMs | 若未设置使用 `Basic` 配置 |

### 3.3 Reloader.ExtraFileTasks

`ExtraFileTask` 内嵌 `NormalFileTask` 的全部字段，并额外支持以下字段：

| Key | 数据类型 | 含义 | 必填 | 默认值 | 说明 |
| - | - | - | - | - | - |
| ExtraFileJSONPaths | []string | 提取扩展文件路径的 JsonPath 列表 | N | - | 见 [JsonPath 语法](https://goessner.net/articles/JsonPath/)，主配置引用了扩展文件时需要配置 |
| ConfAPI | string | `api-server` 配置导出 API 路径 | Y | - | 同 `NormalFileTask.ConfAPI` |
| ConfFileName | string | 本地保存的主配置文件名 | Y | - | 同 `NormalFileTask.ConfFileName` |
| ConfServer | string | `api-server` 服务地址 | N | 同 Basic.ConfServer | 若未设置使用 `Basic` 配置 |
| ConfTaskHeaders | map\<string\>string | 配置请求 Header | N | 同 Basic.ConfTaskHeaders | 若未设置使用 `Basic` 配置 |
| ConfTaskTimeoutMs | int | 配置拉取超时（毫秒） | N | 同 Basic.ConfTaskTimeoutMs | 若未设置使用 `Basic` 配置 |
| ExtraFileServer | string | 扩展文件服务地址前缀 | N | 同 Basic.ExtraFileServer | 若未设置使用 `Basic` 配置 |
| ExtraFileTaskHeaders | map\<string\>string | 扩展文件请求 Header | N | 同 Basic.ExtraFileTaskHeaders | 若未设置使用 `Basic` 配置 |
| ExtraFileTaskTimeoutMs | int | 扩展文件拉取超时（毫秒） | N | 同 Basic.ExtraFileTaskTimeoutMs | 若未设置使用 `Basic` 配置 |

## 4 完整配置示例

以下示例与仓库中的 `conf/conf-agent.toml` 保持一致，覆盖了 `MultiKeyFileTask`、`NormalFileTask` 和 `ExtraFileTask` 三类用法：

```toml
[Logger]
LogDir      = "./log/"
LogName     = "conf_agent"
LogLevel    = "INFO"
RotateWhen  = "MIDNIGHT"
BackupCount = 2
Format      = "[%D %T] [%L] [%S] %M"
StdOut      = false

[Basic]
BFECluster              = "{BFECluster}"
BFEConfDir              = "/home/work/bfe/conf"
BFEMonitorPort          = 8421
BFEReloadTimeoutMs      = 1500

ReloadIntervalMs        = 5000

ConfServer              = "http://127.0.0.1:8183"
# Token 获取参考 https://github.com/bfenetworks/dashboard/blob/develop/docs/zh-cn/user-guide/system-view/user-management.md#token%E7%AE%A1%E7%90%86
ConfTaskHeaders         = {"Authorization" = "Token {Token}"}
ConfTaskTimeoutMs       = 1500

ExtraFileServer         = "http://127.0.0.1:8183/inner-api/v1/configs/extra_files/"
ExtraFileTaskHeaders    = {"Authorization" = "Token {Token}"}
ExtraFileTaskTimeoutMs  = 1500

# server_data_conf 模块：MultiKeyFileTask 示例
[Reloaders.server_data_conf]
CopyFiles       = ["cluster_conf.data", "host_rule.data", "name_conf.data", "route_rule.data", "vip_rule.data"]
[[Reloaders.server_data_conf.MultiKeyFileTasks]]
ConfAPI         = "/inner-api/v1/configs/tls_conf/server_data_conf"
Key2ConfFile    = {"HostTable" = "host_rule.data", "RouteTable" = "route_rule.data", "ClusterConf" = "cluster_conf.data"}

# cluster_conf 模块：多个 NormalFileTask 示例，BFE reload 接口为 /reload/gslb_data_conf
[Reloaders.cluster_conf]
BFEReloadAPI    = "/reload/gslb_data_conf"
CopyFiles       = ["cluster_table.data", "gslb.data"]
[[Reloaders.cluster_conf.NormalFileTasks]]
ConfAPI         = "/inner-api/v1/configs/gslb_data/cluster_table"
ConfFileName    = "cluster_table.data"
[[Reloaders.cluster_conf.NormalFileTasks]]
ConfAPI         = "/inner-api/v1/configs/gslb_data/gslb"
ConfFileName    = "gslb.data"

# mod_ai_token_auth 模块：通过 ReloadFile 仅热加载 token_rule.data 子配置
[Reloaders.mod_ai_token_auth]
BFEReloadAPI    = "/reload/mod_ai_token_auth"
ReloadFile      = "token_rule.data"
CopyFiles       = ["token_rule.data", "mod_ai_token_auth.conf"]
[[Reloaders.mod_ai_token_auth.NormalFileTasks]]
ConfAPI         = "/inner-api/v1/configs/mod-api-key"
ConfFileName    = "token_rule.data"

# tls_conf 模块：ExtraFileTask 示例，自动下载服务端证书与私钥
[Reloaders.tls_conf]
CopyFiles      = ["client_ca", "client_crl", "server_cert_conf.data", "session_ticket_key.data", "tls_rule_conf.data"]
[[Reloaders.tls_conf.ExtraFileTasks]]
ConfAPI             = "/inner-api/v1/configs/protocol/server_cert_conf"
ConfFileName        = "server_cert_conf.data"
ExtraFileJSONPaths  = ["$.Config.CertConf.*.ServerCertFile", "$.Config.CertConf.*.ServerKeyFile"]
```
