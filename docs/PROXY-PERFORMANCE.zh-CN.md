# S-UI 代理速度诊断与优化记录

日期：2026 年 12 月 6 日。业务侧补充：使用者主要在中国，运营商为中国电信，主要问题是打开网页和首次连接慢。服务器继续保留在原定的 AWS `us-east-1c`，公网 IP 和现有订阅地址保持不变。

公开版本已去除实际服务地址和使用者账号，本机路径中的 `YOUR_USER` 为占位符。实际订阅和凭据由管理员单独保管。

以下数据来自当前管理电脑和这台 EC2 的小规模测试，不能代表所有中国电信城市、时段和目标网站。

## 1. 诊断结果

| 检查项 | 检查时结果 | 对优化的影响 |
| --- | --- | --- |
| S-UI 容器 CPU | 约 0.23% | 本次没有 CPU 饱和迹象 |
| 服务器可用内存 | 约 1.3 GiB | 本次没有内存不足迹象 |
| 根磁盘使用率 | 约 28% | 本次没有磁盘空间不足迹象 |
| 电脑至服务器 TCP 建连 | 5 次中位约 253 ms | 握手需要多次跨洋往返 |
| TCP 建连与 TLS 完成合计 | 中位约 540 ms | 尚未包含 WebSocket、目标网站 TLS 和 HTTP 响应 |
| 服务器下载测试对象 | 5 MB 测试约 0.11 秒完成 | 当时服务器到测速端点未呈现同等慢速；不代表持续带宽上限 |
| 原拥塞控制 | CUBIC | 内核已提供 BBR 模块，可直接进行对比 |

当前更值得优化的是线路传输、握手次数和连接复用。升级 CPU 或内存不能直接消除约 250 ms 的远端往返延迟。

## 2. 已实施 BBR

已加载现有内核的 `tcp_bbr` 模块，将宿主机新建 TCP 连接的默认拥塞控制设为 BBR。Nginx 的公网 TLS/WebSocket 连接在宿主机终止，实际新连接中已观察到 BBR 生效。已有连接可继续使用建立时的算法，客户端重新连接后建立新连接。

持久化文件：

```text
/etc/modules-load.d/s-ui-bbr.conf
/etc/sysctl.d/90-s-ui-proxy-bbr.conf
```

配置值：

```text
net.ipv4.tcp_congestion_control = bbr
```

保留现有 `fq_codel` 队列及网卡多队列结构，未替换内核或重启服务器。现代内核的 BBR 可以使用 TCP 内部 pacing，无须为本次轻量负载强制更换队列，参见 [Google BBR 说明](https://github.com/google/bbr/blob/master/Documentation/bbr-quick-start.md)。

相同 Cloudflare 测试对象、单连接、每次最多 5 MB 和 20 秒，结果如下。速率按接收字节除以总耗时计算，包含本次握手等时间。

| 阶段 | 第一次 | 第二次 |
| --- | --- | --- |
| CUBIC | 4.05 Mbps，5 MB 完成 | 0.32 Mbps，20 秒时仅收到约 0.80 MB，超时 |
| BBR | 3.74 Mbps，5 MB 完成 | 6.28 Mbps，5 MB 完成 |

短时间对比中，BBR 阶段的两次测试均完成。线路波动较大，这组结果不能换算为固定的提速倍数。测试接口依据 [Cloudflare Speedtest](https://github.com/cloudflare/speedtest/blob/main/README.md)。

## 3. 已实施连接复用

当前 Trojan WebSocket 入站开启 sing-box 多路复用支持，并在 Clash 订阅中输出以下 Mihomo 配置：

```yaml
smux:
  enabled: true
  protocol: h2mux
  max-connections: 4
  min-streams: 4
  padding: false
```

服务端保留未复用连接的兼容能力。复用连接减少每个网页子请求重复建立代理 TLS/WebSocket 载体的开销；最多使用 4 条载体连接，避免所有并发请求始终挤在一条连接上。协议字段参见 [sing-box Multiplex](https://sing-box.sagernet.org/configuration/shared/multiplex/) 与 [Mihomo 通用代理字段](https://wiki.metacubex.one/config/proxies/)。

使用同一官方 Mihomo 1.19.34、同一代理节点、同一 HTTPS 204 目标进行测试。每种模式启动一个独立核心，发出 4 个独立 HTTPS 请求；目标网站的 TLS 仍由每次新启动的 curl 建立。下面的“后续中位数”仅统计第 2–4 次请求，用于观察代理载体复用。

| 模式 | 第 1 次冷启动首包 | 第 2–4 次首包中位数 |
| --- | --- | --- |
| 普通 WebSocket | 3.52 秒 | 1.33 秒 |
| WebSocket Early Data | 1.80 秒 | 1.95 秒 |
| 连接复用 | 3.11 秒 | 0.54 秒 |
| Early Data 加连接复用 | 2.04 秒 | 0.60 秒 |

最终保留“连接复用”，未保留 Early Data。原因是连接复用对后续请求的改善较清楚，而当前小样本没有证明 Early Data 带来稳定增益。

**0.54 秒是该测试中后续 HTTPS 请求的首包时间，不是完整网页加载时间，也不是冷启动保证。** 刚打开客户端后的第一条连接、长时间空闲后重新建连，以及线路重传时仍会更慢。

## 4. 使用者需要做什么

1. 在 FlClash 或 Clash Meta/Mihomo 客户端中更新原来的远程订阅。
2. 选中该配置和 `…US-East-Trojan-WS` 节点。
3. 断开后重新连接，释放旧连接并加载新配置。
4. 分别检查刚连接时的第一个网页，以及随后连续打开网页的表现。

本机 `C:\Users\YOUR_USER\.ssh\s-ui-prod-clash.yaml` 已同步更新。只有本地文件而没有远程订阅的设备，需要重新导入更新后的文件。客户端自定义覆写可能覆盖节点的 `smux` 配置，应核对最终生效配置。

本次保留原来的分流策略：私网地址直连，其余流量走代理。未改成国内网站自动直连；如果使用者经常访问国内网站，可另行选择是否增加国内直连规则，减少国内站点绕行美东。

## 5. 验证结果和剩余限制

最终配置已通过 Mihomo 语法校验；使用优化后的实际订阅验证了两个 HTTPS 目标、出口与服务器公网地址一致，以及 UDP DNS 转发。公开文档不记录实际出口地址。独立测试核心已停止，用户原有 FlClash 进程未被替换。

当前仍没有覆盖 30–40 人高峰负载，以及不同电信城市的晚高峰线路。使用者应在实际网络上记录首次打开和连续打开的表现。

如冷启动延迟仍明显影响使用，下一步应从使用者的电信网络实测更近区域或针对该运营商优化的线路，再决定是否迁移。地理距离更近不等于路由一定更好，不能只按“亚洲区域”名称判断。现阶段继续遵守原来的同区部署要求，没有新建实例或新增收费服务。

## 6. 检查与回退

检查当前宿主机算法：

```bash
sysctl net.ipv4.tcp_congestion_control
sysctl net.ipv4.tcp_available_congestion_control
```

BBR 变更前记录保存在 `/opt/s-ui/backup/proxy-speed-before-bbr.json`。如需恢复变更前的 CUBIC，在核对该记录后执行：

```bash
sudo sysctl -w net.ipv4.tcp_congestion_control=cubic
sudo rm -- /etc/sysctl.d/90-s-ui-proxy-bbr.conf /etc/modules-load.d/s-ui-bbr.conf
```

回退后重新连接客户端，使新连接采用恢复的默认值。不要为回退而强行卸载正在使用的模块。

要关闭复用，可在“入站管理”中编辑当前入站：将订阅出站参数 `out_json.multiplex.enabled` 改为 `false`，保存并更新客户端订阅；需要同时恢复服务端时，再关闭入站的 `multiplex.enabled`。不要仅关闭服务端而让客户端继续发送复用连接。

本次变更前的完整入站对象保存在管理员电脑受限目录 `dist/20261206-2404be4-ec2-r1/mihomo-verify/inbound-before-handshake-tuning.json`，数据库也已在变更前备份。
