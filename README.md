# ThingsPanel 小米路由器插件

[在 ThingsPanel 资源中心查看小米路由器局域网的接入说明](https://r.thingspanel.cn/marketplace/plugins/device/xiaomi-router)

该插件通过 ThingsPanel 连接器运行时读取一台已授权小米路由器的本地 Web 信息接口。当前只支持上游 `RouterLocalProbe` 使用的两个只读接口：`init_info` 用于确认路由器 ID，`fac_info` 用于读取 2.4GHz 和 5GHz Wi-Fi 名称。插件不登录、不执行命令、不修改路由器设置，也不扫描局域网；配置的主机名/IP 是唯一访问目标。

## 配置

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `source_id` | 是 | ThingsPanel 接入点稳定且唯一的编号 |
| `host` | 是 | 你有权管理的路由器局域网主机名或 IP |
| `port` | 否 | 路由器本地 HTTP 端口，默认 80 |
| `timeout_ms` | 否 | 每次 HTTP 请求超时，默认 1500，允许 100–10000 ms |
| `router_id` | 否 | 预期的路由器 ID；设置后会拒绝 ID 不匹配的设备 |

按设备固件，本地管理页面接口可能只提供 HTTP。请求不携带凭据或令牌，客户端不跟随重定向，且仅访问所填主机。插件不会把此本地 HTTP 用作云端凭据传输。

## 采集字段

- `wifi_24_ssid`：2.4GHz SSID 文本
- `wifi_5_ssid`：5GHz SSID 文本
- `wifi_24_enabled`：SSID 非空时为数值 `1`，否则为数值 `0`
- `wifi_5_enabled`：SSID 非空时为数值 `1`，否则为数值 `0`

SSID 是否非空只是可见配置状态的判断，不代表无线电射频状态或客户端在线状态。接口返回空字符串时，上报空 SSID 和数值 `0`；接口未提供对应字段时会省略该频段的指标，避免把缺失值当成关闭。接口失败、JSON 错误或 ID 不匹配会返回错误，不会造出遥测数据。

## 本地模拟

使用 Python 3 标准库：

```sh
python3 live/sim.py
```

模拟器监听 `0.0.0.0:18080`。将 `sim-xiaomi-router` 解析到运行模拟器的主机（同机可临时用 hosts/DNS 配置），再用 `live/case.json` 的配置调用插件。模拟返回 router ID `sim-router-01` 及两个测试 SSID。该模拟仅验证接口形状，不代表真实路由器或特定固件兼容。

## 许可与来源

本项目为 GPL-3.0-only，见 [LICENSE](LICENSE) 和 [NOTICE](NOTICE)。实现参考 Feiyudevs/MiHomeHub 的 `Services/RouterLocalProbe.cs`，版本 `a73bd5937b8a4578ea0eda41739b5fb4fdfba292`；NOTICE 记录了归属及改动范围。
