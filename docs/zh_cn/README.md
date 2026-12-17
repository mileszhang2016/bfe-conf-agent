# conf-agent

## conf-agent 说明

`conf-agent` 是 BFE 的配置下发代理组件，负责周期性地从 `api-server` 拉取最新的 BFE 配置并触发 BFE 热加载。

## 获取和部署

查看 [api-server部署之conf-agent部署](https://github.com/bfenetworks/api-server/blob/develop/docs/zh_cn/deploy.md#confagent%E9%83%A8%E7%BD%B2)。

## 配置说明

详见 [配置说明](./config/config.md)。

## 系统设计

详见 [系统设计文档](./sys_design/summary.md)。

## 实现原理

详见 [配置加载与热加载流程](./sys_design/details/配置加载与热加载流程.md)。

## 关于BFE

- 官网：https://www.bfe-networks.net
- 书籍：[《深入理解BFE》](https://github.com/baidu/bfe-book) ：介绍网络接入的相关技术原理，说明BFE的设计思想，以及如何基于BFE搭建现代化的网络接入平台。现已开放全文阅读。
