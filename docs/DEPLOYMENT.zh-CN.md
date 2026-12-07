# S-UI 完整部署方案（中文）

核对日期：2026-12-06。适用于当前 `fayjack/s-ui` 工作区，部署路径为 **Windows 或 Linux 联网构建 → 交付版本化镜像 → Linux 单机 Compose 部署 → 宿主机 Nginx 提供公网 HTTPS**。当前使用 Let's Encrypt 公网 IP 证书，并保留 SSH 隧道访问。

公开版本已将真实服务 IP 替换为 `127.0.0.1`，实际账号和本机用户路径使用占位符。`127.0.0.1` 指当前设备本机；远程连接和公网证书签发应填写自己实际可达的公网 IP 或域名。账号凭据单独保管。

已在目标 EC2 实施单机部署。当前交付包位于工作区 `dist/20261206-2404be4-ec2-r1/`，包含镜像、源码归档、校验值、测试日志、发布记录与 SSH 隧道脚本。下文通用命令中的示例域名、SSH 用户、地址和标签仍需替换为实际值。管理员凭据独立保存在本机 SSH 目录，不进入源码或镜像。

当前代理已配置为 **Trojan + WebSocket + TLS**，复用公网 `443/tcp`：Nginx 将 `/proxy/trojan` 转发到宿主机 `127.0.0.1:10808`，Docker 映射到核心入站 `10808/tcp`。面板和订阅仍保持现有入口。日常操作见 [中文操作手册](S-UI-操作手册.zh-CN.md)，直接接入见 [最简 VPN 配置流程](VPN-最简配置流程.zh-CN.md)。

## 1. 项目核对结论

| 核对项 | 当前工作区事实及部署影响 |
| --- | --- |
| 主仓库 | `origin` 为 `https://github.com/fayjack/s-ui.git`，当前 HEAD 为 `2404be4a6a4266eb5457c6a5a8e79ae115318a66` |
| 工作区状态 | 核对时已有未提交修改，包括本地更新模式、README、忽略规则和 `compose.local.yml`；构建取当前文件，不能仅凭 HEAD 复现 |
| 应用版本 | `config/version` 为 `1.6.8`；本地修改不会自动更改面板版本号 |
| 后端 | Go，`go.mod` 指定 `1.27.3`，内置 `sing-box v1.14.4`；SQLite 通过 CGO 使用 |
| 前端 | Vue 3、Vuetify、Vite、TypeScript；子模块提交为 `461ec847b354d9c98ba80f2c74adc83eee3abade`，子模块来源仍为 `alireza0/s-ui-frontend` |
| 前后端组合 | Dockerfile 先执行 `npm ci && npm run build`，再把静态资源嵌入 Go 程序；生产机只运行一个 S-UI 容器，无须另起 Node 服务 |
| 构建工具链 | Dockerfile 使用 `node:26-alpine`、`golang:1.27-alpine`；运行层为 `alpine:3`，基础镜像尚未固定摘要 |
| 数据 | SQLite 数据库及 WAL/SHM 位于 `/app/db`；不依赖 MySQL、PostgreSQL 或 Redis |
| 默认入口 | 面板 `2095/tcp`、路径 `/app/`；订阅 `2096/tcp`、路径 `/sub/`；代理入站另行配置和映射 |
| 首次账号 | 仅全新数据库：`admin / admin`；必须在开放公网面板前修改 |
| 本地更新模式 | 当前源码支持 `SUI_UPDATE_MODE=local`，跳过上游版本检查并拒绝在线升级；需构建包含这些修改的新镜像 |
| 健康检查 | `./sui healthcheck` 读取数据库里的面板监听端口，检测 TCP 连通；不检测订阅、登录及代理核心是否正常 |

源码依据：[Dockerfile](../Dockerfile)、[go.mod](../go.mod)、[配置](../config/config.go)、[数据库初始化](../database/db.go)、[设置默认值](../service/setting.go)、[应用启动](../app/app.go)、[健康检查](../cmd/healthcheck.go)。

### 已验证与待验证

- 已核对源码、子模块、默认账号、端口、迁移入口、本地更新模式及现有 Compose 配置；`compose.local.yml` 已通过本机 Compose 解析。
- 本次配套生产配置的静态校验结果见第 12 节。
- 已启动本机 Docker `29.7.2` Linux 引擎，从当前工作区构建 `linux/amd64` 镜像；构建容器内提供 Go 和 Node 工具链。目标机使用 Docker Engine `29.10.1`、Compose `v5.8.1`。
- 已通过前端 133 项测试、Docker 构建配置下的 Go 全包测试、本地容器启动、服务器镜像校验与导入、SSH 隧道登录、管理 API 权限检查、代理核心运行与数据库备份完整性检查。
- 已验证容器重启后管理员账号、应用设置和持久化数据库正常。
- 已验证公网 IP HTTPS、外网管理员登录、Secure/HttpOnly 会话 Cookie、HTTP 跳转 HTTPS，以及证书自动续期演练。
- 已创建独立 Trojan WebSocket 用户，用官方 Mihomo 1.19.34 验证 Clash 配置、两个 HTTPS 目标访问及 UDP DNS 转发，出口为本机公网 IP。尚未进行 30–40 人并发负载验收，仍需按第 8 节验证代表性业务高峰。

### 不作为本方案入口的现有文件

`docker-compose.yml` 使用上游镜像 `alireza7/s-ui`；`install.sh`、在线升级实现仍含上游下载地址。`.github/workflows/docker.yml` 的发布目标仍为 `alireza7/s-ui` 和 `ghcr.io/alireza0/s-ui`，不能直接当作本 Fork 的发布流水线。

`build.sh` 使用需要额外 cronet 工具链的 `dev` 构建配置，`docker-build-test.sh` 还存在切换到仓库父目录的路径行为。本文统一使用仓库根目录的 Dockerfile 构建，不依赖上述脚本。若将来启用自动发布，应先调整镜像仓库、凭据和测试门禁，并单独验证多架构构建。

## 2. 部署形态与容量

```text
联网构建机：当前后端 + 已检出前端 → Dockerfile → 带唯一版本标签的镜像
                                                     ↓ save / load
Linux 服务器
  管理员 → SSH 隧道 ─────────────────→ 127.0.0.1:2095 → S-UI 面板
  浏览器 → panel.example.com:443 → Nginx ────────────→ 127.0.0.1:2095
  客户端 → sub.example.com:443   → Nginx ────────────→ 127.0.0.1:2096
  代理客户端 → 实际入站端口（TCP/UDP）─────────────────→ sing-box
  宿主机 /opt/s-ui/db   ↔ 容器 /app/db
  宿主机 /opt/s-ui/cert → 容器 /app/cert（只读）
```

推荐先完成 SSH 隧道下的初始化和测试，再按需配置 HTTPS 公网入口。生产 Compose 与本地 Compose 是独立方案，分别指定单个文件运行，不要合并二者。

以下是初始资源预算，未经压测，不代表性能承诺：

| 用途 | 起始预算 |
| --- | --- |
| 构建机 | Linux 容器引擎，建议至少 4 核、8 GiB 内存、20 GiB 可用构建空间 |
| 小规模单机运行 | 建议至少 2 核、2 GiB 内存、20 GiB 可用磁盘；按并发、规则量、统计保留时间扩容 |
| CPU 架构 | 本方案优先使用与构建环境一致的 `linux/amd64`；ARM64 等需单独构建并验收 |
| 可用性 | 单实例，升级和备份允许短暂停机；不支持两个实例共用同一个 SQLite 目录 |

不提供未经验证的高可用或零停机承诺。构建所需网络和代理业务所需网络分别准备；导入离线镜像后，DNS、规则下载、远程出站、ACME 等运行功能仍可能需要联网。

### 2.1 当前业务选型：30–40 人，一般使用

补充日期：2026-12-06。用户已确认人数约 30–40 人，使用强度暂不确定，先按一般使用配置；以下按同一服务器承载面板、订阅和代理核心预算。人数不等于同时连接数，也不能单凭人数承诺代理吞吐。

用户最终选择预算优先的 **2 vCPU、2 GiB 内存、20 GiB gp3、x86_64、单实例**，与原服务器同在 `us-east-1c`。服务器运行验收过的镜像，编译在本机完成。该配置作为轻量业务起点，尚未进行 30–40 人并发负载测试。

| 项目 | 继续使用 EC2 时的建议 |
| --- | --- |
| 实例 | `t3a.small`，2 vCPU、2 GiB 内存，按需购买 |
| 操作系统 | Ubuntu Server 24.04 LTS 标准版，x86_64，与本文安装命令一致；Amazon Linux 2023 也可运行，但安装步骤不同 |
| 存储 | 20 GiB gp3，启用 EBS 加密；Docker 日志轮转；每日北京时间约 03:30 备份数据库，保留 7 天 |
| 网络 | 可公网访问的子网；长期节点使用固定公网地址或做好域名与地址变更管理 |
| 部署 | Docker Engine + Compose，单个 S-UI 容器，SQLite 本地持久化；Nginx 提供公网 IP HTTPS，保留 SSH 隧道 |
| 入口 | SSH 限制管理来源；HTTPS 和代理入站按实际协议放行，2095/2096 保持回环发布 |

控制台已核对 `t3a.small` 美东 Linux 按需单价为 0.0188 美元/小时，按 730 小时估算，实例约 13.72 美元/月；20 GiB gp3 按 0.08 美元/GB·月约 1.60 美元，一个公网 IPv4 按 0.005 美元/小时约 3.65 美元。基础预算约 **19 美元/月**，不含出网流量、快照、税费及其他服务，也未扣减账户优惠。最终以账户账单为准。依据：[T3a 规格与价格](https://aws.amazon.com/ec2/instance-types/t3/)、[EBS 价格](https://aws.amazon.com/ebs/pricing/)、[IPv4 价格](https://aws.amazon.com/vpc/pricing/)。

本次将 CPU 积分模式设为 **Standard**。积分耗尽时会限制持续 CPU 性能；应观察 `CPUCreditBalance`、实际延迟、内存和吞吐，再决定扩容或调整实例类型。依据：[AWS CPU 积分说明](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/burstable-credits-baseline-concepts.html)。

部署参考使用 EC2；S-UI 面板与订阅后端发布到服务器 `127.0.0.1:2095/2096`，公网 Nginx 在 `443` 端口提供 HTTPS。面板地址示例为 `https://127.0.0.1/app/`，订阅入口示例为 `https://127.0.0.1/sub/`；替换服务地址后使用。备用 SSH 隧道对应本机 `127.0.0.1:12095/12096`。

上线后观察至少一个代表性的业务高峰，记录实际并发、内存、CPU 积分、网络吞吐、代理延迟和月流量趋势。内存持续接近耗尽、OOM、CPU 积分持续下降或高峰吞吐达不到需求时，再针对瓶颈扩容。区域线路是否适合用户，需在实际运营商网络测试；当前 `us-east-1` 仅沿用截图区域，并未验证访问质量。

## 3. 配套文件与端口规划

| 文件 | 用途 |
| --- | --- |
| [compose.local.yml](../compose.local.yml) | 在源码目录构建和本机试运行；完整步骤见 [README](../README.md) |
| [deploy/compose.production.yml](../deploy/compose.production.yml) | 生产机只使用已导入镜像，禁止自动拉取，持久化路径必须预先存在 |
| [deploy/production.env.example](../deploy/production.env.example) | 复制为服务器 `production.env` 后填写镜像、数据目录和宿主机端口 |
| [deploy/nginx.conf.example](../deploy/nginx.conf.example) | 宿主机 Nginx HTTPS 配置，域名与证书路径需替换 |

| 入口 | 默认发布位置 | 云安全组/防火墙策略 |
| --- | --- | --- |
| SSH | 服务器实际 SSH 端口 | 仅管理来源放行；按服务器现有设置操作 |
| 管理面板 | `127.0.0.1:2095/tcp` | 不直接开放公网；SSH 隧道或 HTTPS 反代 |
| 订阅后端 | `127.0.0.1:2096/tcp` | 不直接开放公网；客户端需要时使用 HTTPS 反代 |
| HTTP | Nginx `80/tcp` | 选用 HTTP-01 签发时放行，保留续期挑战路径 |
| HTTPS | Nginx `443/tcp` | 按需放行；面板可用 Nginx 白名单限制管理来源 |
| 代理入站 | 按实际端口和协议 | 同步添加 Docker 映射、云安全组和主机规则 |

模板默认只监听 IPv4 回环端口和 Nginx IPv4 入口；未配置 IPv6 时不要发布指向该服务的 AAAA 记录。Docker 发布端口的过滤需结合 Docker 网络规则核查，不能仅凭 UFW 页面判断可达范围，参见 [Docker 官方防火墙说明](https://docs.docker.com/engine/install/ubuntu/#firewall-limitations)。

## 4. 联网构建与交付

### 4.1 检查源码与构建环境

在 Windows PowerShell 中执行：

```powershell
Set-Location 'D:\Projects\s-ui'
git status --short --branch
git rev-parse HEAD
git -C frontend rev-parse HEAD
Test-Path frontend/package.json
Test-Path frontend/package-lock.json
docker version
docker compose version
```

启动 Docker Desktop 并选择 Linux 引擎，直到 `docker version` 同时显示 Client 和 Server。前端文件缺失时，联网执行 `git submodule update --init --recursive`；不要使用 `--remote` 无审核地升级前端。

当前工作区尚有未提交改动，新机器重新克隆未必包含它们。发布前应将审核后的改动提交到自己的仓库，或归档完整工作区和前端源码；不要执行强制重置覆盖现有修改。

### 4.2 构建带唯一标签的镜像

下面标签仅为示例。每次构建更换 `r1` 或完整标签，不复用已有发布标签。镜像仓库名只是本地标签，执行这些命令不会推送镜像。

```powershell
$Release = '20261205-2404be4-r1'
$ImageRef = "fayjack/s-ui:$Release"
$PackageDir = Join-Path (Get-Location) "dist\$Release"
New-Item -ItemType Directory -Path dist -Force | Out-Null
New-Item -ItemType Directory -Path $PackageDir -ErrorAction Stop | Out-Null

docker build --pull --tag $ImageRef .
if ($LASTEXITCODE -ne 0) { throw '镜像构建失败，停止发布' }
docker image inspect $ImageRef --format '{{.Id}} {{.Os}}/{{.Architecture}}'
if ($LASTEXITCODE -ne 0) { throw '镜像检查失败' }
```

首次构建需要访问基础镜像仓库、Alpine 源、npm registry、Go 模块代理和校验服务；具体工具链与依赖版本以构建日志为准，版本不可用时先排查，不能据本文认定一定可下载。无需在宿主机另外安装 Go 和 Node。

Dockerfile 从 Go 模块缓存获取 `libcronet.so`，受 `go.mod`、`go.sum` 约束，但该库是预编译依赖；本方案并非所有组件从源码编译。基础镜像标签、系统包及前端随机资源名也使相同源码不保证逐字节重现，应长期保存验收过的镜像。

如目标不是当前引擎的架构，改用经过验证的 Buildx 目标，例如 `docker buildx build --platform linux/arm64 --load -t 镜像标签 .`。涉及 CGO 和 cronet，不能只修改运行配置的 `platform` 就认为完成跨架构适配。

### 4.3 构建机试运行

可先按 [本机指南](../README.md) 完成 `compose.local.yml` 构建、初始化和测试。要测试刚生成的发布镜像，可使用生产模板在一个全新的测试目录启动：

```powershell
$TestDir = Join-Path (Get-Location) "dist\test-$Release"
New-Item -ItemType Directory -Path "$TestDir\db" -Force | Out-Null
New-Item -ItemType Directory -Path "$TestDir\cert" -Force | Out-Null
Copy-Item deploy/compose.production.yml "$TestDir\compose.production.yml"
@(
  "SUI_IMAGE=$ImageRef"
  ('SUI_DATA_DIR=' + ($TestDir -replace '\\','/'))
  'SUI_PANEL_PORT=12095'
  'SUI_SUB_PORT=12096'
) | Set-Content -LiteralPath "$TestDir\production.env" -Encoding utf8

docker compose -p sui-release-test --env-file "$TestDir\production.env" -f "$TestDir\compose.production.yml" config --quiet
if ($LASTEXITCODE -ne 0) { throw '测试配置解析失败' }
docker compose -p sui-release-test --env-file "$TestDir\production.env" -f "$TestDir\compose.production.yml" up -d --no-build --pull never --wait --wait-timeout 180
if ($LASTEXITCODE -ne 0) { throw '试运行未就绪，请先检查日志' }
```

打开 `http://127.0.0.1:12095/app/`，验证界面、登录、保存设置与重启。该测试数据单独保存在 `dist/test-版本/db`，不能作为生产初始化数据。测试结束使用同样的 `-p`、`--env-file`、`-f` 参数执行 `down`。

### 4.4 导出交付包并记录来源

确认构建和试运行通过后执行：

```powershell
docker image save -o "$PackageDir\s-ui-image.tar" $ImageRef
if ($LASTEXITCODE -ne 0) { throw '镜像导出失败' }
Copy-Item deploy/compose.production.yml $PackageDir
Copy-Item deploy/production.env.example $PackageDir
Copy-Item deploy/nginx.conf.example $PackageDir
$Hash = (Get-FileHash "$PackageDir\s-ui-image.tar" -Algorithm SHA256).Hash.ToLowerInvariant()
"$Hash  s-ui-image.tar" | Set-Content "$PackageDir\SHA256SUMS" -Encoding ascii
@(
  "release=$Release"
  "image=$ImageRef"
  "backend=$(git rev-parse HEAD)"
  "frontend=$(git -C frontend rev-parse HEAD)"
  "image_details=$(docker image inspect $ImageRef --format '{{.Id}} {{.Os}}/{{.Architecture}}')"
) | Set-Content "$PackageDir\release.txt" -Encoding utf8
git diff --binary --output="$PackageDir\working-tree.patch"
```

`working-tree.patch` 不包含未跟踪文件及前端子模块内部修改；应在受控位置另存完整源码，或以已提交的主仓库和子模块提交交付。不能把补丁当作完整源码备份。

将包复制到服务器，例如：

```powershell
scp -r $PackageDir SSH_USER@SERVER_IP:~/
```

目标机预装 Docker/Compose 后，只需包里的镜像和配置；通过可信渠道核对 SHA256。`docker save` 不包含数据库、证书和容器临时修改。镜像安装可以离线完成，Docker 安装、HTTP-01 证书签发和依赖网络的业务需另行准备。

## 5. Linux 服务器准备与首次启动

### 5.1 Docker 环境

以全新、独立的 Ubuntu 24.04 LTS 服务器为命令示例；其他系统按其官方安装页调整。已有容器业务的服务器先确认引擎、网络和端口冲突。安装方式参照 [Docker 官方 Ubuntu 指南](https://docs.docker.com/engine/install/ubuntu/)，完成官方 APT 源配置后安装：

```bash
sudo apt update
sudo apt install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo systemctl enable --now docker
sudo docker version
sudo docker compose version
```

后续服务器命令示例在 `sudo -i` 进入的 root Bash 中执行。若使用普通运维账号，按服务器权限策略增加 sudo。不要将 Windows PowerShell 命令原样粘贴到 Linux Shell。

### 5.2 建目录、校验、导入

下面的 `/home/SSH_USER/20261205-2404be4-r1` 替换为实际上传目录；后续 `/opt/s-ui` 为固定部署路径。

```bash
sudo -i
set -euo pipefail
cd /home/SSH_USER/20261205-2404be4-r1
sha256sum -c SHA256SUMS
docker image load -i s-ui-image.tar
docker image inspect fayjack/s-ui:20261205-2404be4-r1 --format '{{.Id}} {{.Os}}/{{.Architecture}}'
uname -m

install -d -m 0700 /opt/s-ui
install -d -m 0700 /opt/s-ui/db /opt/s-ui/cert /opt/s-ui/backup
# 以下复制只用于首次部署；已有实例按升级流程保留现有配置和数据库。
install -m 0600 compose.production.yml /opt/s-ui/compose.production.yml
install -m 0600 production.env.example /opt/s-ui/production.env
install -m 0600 nginx.conf.example /opt/s-ui/nginx.conf.example
install -m 0600 release.txt /opt/s-ui/release.txt
cd /opt/s-ui
```

核对 `production.env` 中的镜像与实际交付标签完全一致，数据路径必须为 Linux 绝对路径。确认镜像架构与主机一致：`x86_64` 对应 `amd64`，`aarch64` 对应 `arm64`。

为了使后续命令简洁，在当前 Bash 定义：

```bash
dc() { docker compose --env-file /opt/s-ui/production.env -f /opt/s-ui/compose.production.yml "$@"; }
dc config --quiet
dc config
dc up -d --no-build --pull never --wait --wait-timeout 180
dc ps
dc logs --tail 100 s-ui
dc exec -T s-ui ./sui -v
dc exec -T s-ui ./sui healthcheck
dc exec -T s-ui printenv SUI_UPDATE_MODE
```

每次新开服务器 Shell，先重新定义 `dc`。后续所有 `dc` 命令均指向这两个固定配置文件。`SUI_UPDATE_MODE` 预期为 `local`。`--wait` 就绪失败时查看日志，不能将“容器已创建”当作上线成功。

新建数据库自动初始化；已有数据库在启动脚本中先迁移，迁移失败时会退出，因此升级前必须保存数据库快照。模板的 bind mount 不自动创建目录，可减少挂错空目录导致误初始化的情况。

全新安装应先让应用正常启动并写入默认设置和版本记录，再设置管理员凭据。先在空目录执行 `sui admin` 会创建缺少版本设置的数据库，后续启动脚本可能将其当成旧库进行迁移。交付包中的初始化脚本已按正确顺序执行。

### 5.3 已有本地实例迁到生产目录

如果原来已经使用仓库中的 `compose.local.yml`，在执行上节首次 `up` **之前**处理旧数据：

1. 记录原部署目录、镜像 ID、Compose 配置并导出原镜像，停止旧实例，保存完整 `db/`、`cert/` 快照。
2. 确认 `/opt/s-ui/db` 尚未初始化；从旧快照复制数据库目录内的全部文件到 `/opt/s-ui/db/`，复制证书到 `/opt/s-ui/cert/`，保留权限。不要让复制结果变成 `/opt/s-ui/db/db/`。
3. 把旧实例的入站端口、监听设置、所需权限和证书容器路径逐项合入新生产配置。已有数据库继续使用原账号和设置，不能按默认账号、默认端口猜测。
4. 确认旧实例已经停止，再以新生产配置启动并验收；失败时停止新实例，恢复旧镜像与切换前快照后重启旧实例。
5. 验收通过后再移除旧容器；旧数据和回滚镜像保留至观察期结束。两个项目名不同不代表可以同时监听相同端口，也不能同时挂载同一个 SQLite 目录。

如果目标目录已经产生新的数据库，先停服务并另存现状，再决定恢复来源，不要直接合并两份数据库目录。

## 6. 首次初始化与代理入站

在自己的电脑开启隧道，保留该终端：

```bash
ssh -N -L 12095:127.0.0.1:2095 -L 12096:127.0.0.1:2096 SSH_USER@SERVER_IP
```

访问 `http://127.0.0.1:12095/app/`。已有数据库使用原账号；全新数据库使用 `admin / admin` 登录，立即修改用户名及强密码。

管理员以 `PANEL_ADMIN` 为占位符，实际账号和强密码由部署者单独设置。可保存在本机受限文件中，例如 `C:\Users\YOUR_USER\.ssh\s-ui-prod-admin.json`；公开仓库不包含该文件。

按以下顺序初始化：

1. 面板设置的 `timeLocation` 改为 `Asia/Shanghai`。数据库默认是 `Asia/Tehran`，容器 `TZ` 不会覆盖面板调度时区。
2. 容器内 `webListen`、`subListen` 保持空值或 `0.0.0.0`，端口保持 `2095`、`2096`。回环限制由宿主机端口发布实现；不要在容器内绑定 `127.0.0.1`。
3. 保留 `/app/` 和 `/sub/`。按需配置出站、DNS、路由、客户端和入站，先用少量客户端验证。
4. 选用第 7 节宿主机 TLS 终止时，面板和订阅的证书/私钥字段均留空；公网 HTTPS 由 Nginx 提供。
5. 反代后将 `subURI` 明确设为 `https://sub.example.com/sub/`，保留末尾 `/`。源码会直接拼接客户端标识；不能只填域名，也不能依赖内网端口自动推断公网 URL。
6. 当前前端的“重启应用”跳转在 `webURI` 非空时会根据内部监听参数重新组装地址，反代场景可能跳到 HTTP/2095。建议 `webURI` 暂留空；重启后必要时手工回到公网 `/app/` 地址。此为现有前端行为，本次没有修改业务代码。
7. 设置完成后重启应用并复核，确认维护模式关闭、代理核心启动成功；核心启动失败时面板仍可能正常运行。

### 代理端口示例

如果某个入站实际监听 `8443`，在 `/opt/s-ui/compose.production.yml` 的 `ports` 下增加其所需协议：

```yaml
      - "8443:8443/tcp"
      - "8443:8443/udp"
```

然后 `dc config --quiet`、`dc up -d --no-build --pull never --wait --wait-timeout 180`，并开放对应云安全组和主机网络规则。只有协议需要 UDP 时才加 UDP；Nginx 的 HTTP 反代不替代代理 TCP/UDP 端口映射。

若 Nginx 使用 `443/tcp`，代理入站不能同时占用相同宿主机 IP 的 `443/tcp`。可给代理换端口、使用另一个 IP，或单独设计并验证分流。订阅域名用于下载配置，代理节点地址应填写真实可达的节点域名/IP 与入站端口。

代理 TLS 证书放入 `/opt/s-ui/cert`，面板填写 `/app/cert/fullchain.pem`、`/app/cert/privkey.pem`。模板将证书目录只读挂载，签发续期由宿主机完成；更新后按应用证书加载行为重载或重启并验证。不要把仅供宿主机使用的证书符号链接直接放进容器，链接目标可能不在挂载目录内。

TUN、透明代理等功能需要额外网络设计，可能需 `/dev/net/tun` 和 `NET_ADMIN`；基础模板未启用。不要以 `privileged: true` 作为通用排错方法。当前镜像默认 root；普通高端口场景可评估 `SUI_UID`/`SUI_GID` 降权，但须先验证数据库、证书权限和所用功能。

## 7. 可选：域名、HTTPS 与自动续期

### 本次公网 IP HTTPS 交付

面板地址示例为 `https://127.0.0.1/app/`，使用时替换为自己的实际服务地址。Nginx 配置在 `/etc/nginx/conf.d/s-ui-ip.conf`，配置副本位于私有交付包的 `public-https/` 目录。

证书由 Let's Encrypt 签发，包含该公网 IPv4 的 SAN，使用 `shortlived` 配置。Certbot `5.10.0` 使用已固定摘要的官方容器镜像，通过 HTTP-01 webroot 验证；`/etc/letsencrypt` 保存在宿主机。已启用 `sui-ip-cert-renew.timer`，每天检查两次续期，成功后测试并重载 Nginx；续期演练已通过。依据：[Let's Encrypt 的 Certbot IP 证书说明](https://letsencrypt.org/2026/03/11/shorter-certs-certbot)。

```bash
systemctl list-timers sui-ip-cert-renew.timer --all
systemctl status sui-ip-cert-renew.service
journalctl -u sui-ip-cert-renew.service --no-pager
nginx -t
```

当前公网 IPv4 为 EC2 自动分配地址。停止实例后再启动可能导致地址变化；若变化，需要为新 IP 签发证书，更新 Nginx、面板/订阅入口及本机访问记录。

### 使用自有域名时的通用配置

本节假设 Nginx 运行在同一宿主机，两个域名直接解析到该服务器 IPv4，80/443 可达，没有额外 CDN 或上层反代。Nginx 若在容器内运行，应改用共享 Docker 网络；不能照抄 `127.0.0.1` 指向另一个容器。

### 7.1 安装并准备 HTTP 验证入口

以下在 root Bash 中执行。将所有 `panel.example.com`、`sub.example.com` 替换为自有域名；邮箱也需替换。已有 Nginx 站点先保存配置，避免相同 `server_name` 冲突。

```bash
apt update
apt install -y nginx certbot
install -d -m 0755 /var/www/letsencrypt/.well-known/acme-challenge
cat > /etc/nginx/conf.d/s-ui.conf <<'NGINX'
server {
    listen 80;
    server_name panel.example.com sub.example.com;
    location ^~ /.well-known/acme-challenge/ {
        root /var/www/letsencrypt;
        default_type text/plain;
        try_files $uri =404;
    }
    location / { return 404; }
}
NGINX
nginx -t
systemctl enable --now nginx
systemctl reload nginx
```

首次签发前只加载上面的 HTTP 配置，不能提前加载引用尚不存在证书的 HTTPS 模板。从外部确认两个域名的 HTTP 验证路径均能访问后，再申请包含两个域名的证书。

```bash
certbot certonly --webroot -w /var/www/letsencrypt \
  --cert-name panel.example.com \
  -d panel.example.com -d sub.example.com \
  --email admin@example.com --agree-tos --non-interactive
certbot certificates
```

`webroot` 模式使用 HTTP-01，验证目录和域名应一致。无法开放 80 时，改用有自动化能力的 DNS-01 提供方插件，并单独保存其凭据及续期方案。依据：[Certbot 官方使用指南](https://eff-certbot.readthedocs.io/en/stable/using.html#webroot)。

### 7.2 启用最终 HTTPS 配置

编辑 `/opt/s-ui/nginx.conf.example`，替换域名及 `/etc/letsencrypt/live/panel.example.com/` 路径；若修改过宿主机 2095/2096 端口，同步修改 `proxy_pass`。证书名称通过 `--cert-name` 固定，上例两个域名共用一张证书。

```bash
cp -a /etc/nginx/conf.d/s-ui.conf /opt/s-ui/backup/nginx-before-https.conf
install -m 0644 /opt/s-ui/nginx.conf.example /etc/nginx/conf.d/s-ui.conf
nginx -t
systemctl reload nginx
```

模板保留 `/app/`、`/sub/` 原始路径，传递实际 Host 和 HTTPS 协议头，避免后端登录来源检查及 Cookie 判断出错；两个服务不应配置全站缓存。`proxy_pass` 不带 URI 时保留原始请求路径，依据：[Nginx 官方反向代理文档](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_pass)。

需要限制面板访问时，在 `/app/` 的 location 中启用模板内的 IP 白名单，先确认自己的实际出口地址，并保留 SSH 管理通道。订阅端点服务客户端，不套用面板管理员白名单。

### 7.3 续期与加载新证书

```bash
install -d -m 0755 /etc/letsencrypt/renewal-hooks/deploy
cat > /etc/letsencrypt/renewal-hooks/deploy/reload-s-ui-nginx <<'HOOK'
#!/bin/sh
set -e
nginx -t
systemctl reload nginx
HOOK
chmod 0755 /etc/letsencrypt/renewal-hooks/deploy/reload-s-ui-nginx
systemctl enable --now certbot.timer
systemctl list-timers --all | grep certbot
certbot renew --dry-run
```

确认安装包实际提供并启用了该 timer；若无此单元，应按所用 Certbot 安装方式配置计划任务，不能当作已经自动续期。续期成功后的部署钩子负责重载 Nginx，依据：[Certbot 续期文档](https://eff-certbot.readthedocs.io/en/stable/using.html#renewing-certificates)。此钩子只处理 Nginx，代理核心自用的证书需另行同步和验证。

## 8. 上线验收与完成标准

任何一项失败都应先排查，再扩大客户端使用范围。

| 验收项 | 操作与通过标准 |
| --- | --- |
| 镜像来源 | `dc images`、`docker image inspect` 与发布记录的镜像 ID、标签、架构一致 |
| 容器 | `dc ps` 显示运行且 healthy，无持续重启；`dc logs --tail 200 s-ui` 无迁移或核心启动错误 |
| 本地模式 | `dc exec -T s-ui printenv SUI_UPDATE_MODE` 输出 `local`；面板不提供上游在线升级 |
| 首次凭据 | 新管理员凭据可登录；默认凭据已修改 |
| 页面与 API | 登录、退出、保存设置、重启后重新登录均正常，静态资源无 404 |
| 时区 | 面板时区为 `Asia/Shanghai`，调度边界与业务预期一致 |
| HTTPS（如启用） | 外部执行 `curl -I https://panel.example.com/app/login`，证书域名、链和有效期正确；不使用 `-k` 跳过校验 |
| 订阅 | 面板生成完整个人链接，公网前缀为 HTTPS/443；实际客户端能拉取并导入，不能只测试 `/sub/` 根路径 |
| 代理 | 实际客户端分别测试所用 TCP/UDP、DNS、出站连通、流量统计及到期/配额行为 |
| 端口隔离 | 从外部无法直接访问服务器 2095/2096，只有预期 SSH、HTTPS 和代理入站端口开放 |
| 持久化 | 重建容器后账号和入站仍在；验证期间已有数据库备份 |
| 重启恢复 | 在维护窗口进行服务器重启，确认 Docker、容器及 Nginx 自动恢复 |
| 灾难恢复 | 在隔离实例完成一次备份恢复演练；不得与生产同时绑定相同公网入站 |

订阅链接和数据库包含敏感信息，验收记录中不粘贴完整个人链接、密码或数据库内容。健康检查仅表示面板端口在监听；源码允许核心启动失败后面板继续运行，因此实际代理测试必做。

## 9. 运维、备份与恢复目标

```bash
dc ps
dc logs --tail 100 -f s-ui
dc restart s-ui
dc stop s-ui
dc start s-ui
docker stats --no-stream
df -h /opt/s-ui
```

修改 Compose、镜像标签或环境变量后使用 `dc up -d --no-build --pull never --wait --wait-timeout 180`，单纯 `restart` 不会应用这些变更。`dc down` 删除容器和项目网络，绑定到宿主机的 `db`、`cert` 保留；不删除数据目录。

生产模板将容器 JSON 日志限制为每文件 10 MiB、最多 3 个文件；Nginx 日志轮转由宿主机管理。监测磁盘余量、容器重启、unhealthy、核心启动错误、证书到期和备份失败。Compose 的重启策略不能保证仅因 unhealthy 就自动恢复，需运维介入或另行实现监控处置。

建议初始保留策略：每日备份保留 7 份、每周备份保留 4 份，升级前额外备份；至少一份加密保存到异机。每天一份备份对应最坏约 24 小时的数据损失窗口，升级前快照可缩短该窗口。恢复时间需通过实际演练测量，不能预先保证。

### 9.1 停机完整备份（升级前必须）

在维护窗口执行，使用新的时间戳目录；任何命令失败就停止后续更新。

```bash
set -euo pipefail
dc() { docker compose --env-file /opt/s-ui/production.env -f /opt/s-ui/compose.production.yml "$@"; }
Snapshot="/opt/s-ui/backup/$(date +%Y%m%d-%H%M%S)"
mkdir -m 0700 "$Snapshot"
dc stop s-ui
# 即使复制失败也尝试恢复旧服务；失败的备份不可用于升级。
trap 'dc start s-ui' EXIT
cp -a /opt/s-ui/db /opt/s-ui/cert "$Snapshot/"
cp -a /opt/s-ui/compose.production.yml /opt/s-ui/production.env /opt/s-ui/release.txt "$Snapshot/"
dc config > "$Snapshot/compose.resolved.yml"
dc images > "$Snapshot/images.txt"
# 开启 HTTPS 的实例还需备份完整证书状态（包括符号链接目标）。
if [ -d /etc/letsencrypt ]; then cp -a /etc/letsencrypt "$Snapshot/letsencrypt"; fi
if [ -f /etc/nginx/conf.d/s-ui.conf ]; then cp -a /etc/nginx/conf.d/s-ui.conf "$Snapshot/nginx.conf"; fi
dc start s-ui
trap - EXIT
printf '备份目录：%s\n' "$Snapshot"
```

上例是独立的 root Bash 会话操作；不要在已有其他 EXIT trap 的脚本中直接拼接。复制完整停机目录能覆盖 WAL/SHM；不能在服务运行时只复制主 `s-ui.db` 文件作为完整快照。备份包含敏感凭据，限制访问并验证可读性。

### 9.2 日常在线数据库备份

可以使用面板备份，或在容器内生成后复制到受控目录：

```bash
set -euo pipefail
BackupName="db-$(date +%Y%m%d-%H%M%S-%N).db"
BackupFile="/opt/s-ui/backup/$BackupName"
test ! -e "$BackupFile"
dc exec -T s-ui ./sui backup -output "/tmp/$BackupName"
dc cp "s-ui:/tmp/$BackupName" "$BackupFile"
test -s "$BackupFile"
chmod 0600 "$BackupFile"
dc exec -T s-ui rm "/tmp/$BackupName"
```

需先确认日志包含 `backup saved to`；该命令部分错误分支只打印失败信息，不能单靠退出码判断成功。示例每次使用唯一输出路径，避免误复制旧文件。在线备份不含证书和 Compose，不能替代升级前完整快照；配置每日任务时还需保存执行日志、检查失败并落实异机备份。

## 10. 升级与回滚

### 10.1 升级顺序

1. 在构建机审核代码、构建新标签、试运行，交付镜像和校验记录；保留旧镜像及旧包。
2. 在服务器校验 SHA256 并导入新镜像。导入期间旧服务可继续工作，不要先覆盖运行配置。
3. 记录当前镜像 ID，比较新旧 Compose、端口、挂载、环境和版本说明，确认数据库迁移风险。
4. 按第 9.1 节做完整停机快照；正式切换前再次停止旧服务。为了精确回滚，快照后到切换期间尽量不做配置修改；严格要求时保持停机完成切换。
5. 仅将 `/opt/s-ui/production.env` 的 `SUI_IMAGE` 改成已导入的新标签，保留数据目录。若配置模板有变，逐项合并，不直接覆盖。
6. `dc config --quiet`，然后 `dc up -d --no-build --pull never --wait --wait-timeout 180`；按第 8 节验收。
7. 通过后保存新 `release.txt`，保留上一版镜像和匹配快照至观察期结束。失败时按下一节回滚。

这套单实例方案存在服务中断；不要运行 `docker compose pull`、面板在线升级或默认 `docker-compose.yml` 替代上述流程。离线更新同样执行校验、导入、备份和切换步骤。

### 10.2 回滚：旧镜像与对应数据一起恢复

新版本可能已迁移数据库，单独切换旧镜像不足以保证兼容。恢复将丢失快照之后的配置、统计与其他数据。以下操作仅在维护窗口执行，先把两个示例路径替换为实际快照和故障留存目录：

```bash
set -euo pipefail
dc() { docker compose --env-file /opt/s-ui/production.env -f /opt/s-ui/compose.production.yml "$@"; }
Snapshot=/opt/s-ui/backup/20261205-120000
Failed=/opt/s-ui/backup/failed-20261205-123000
test -s "$Snapshot/db/s-ui.db"
test -s "$Snapshot/production.env"
test -s "$Snapshot/compose.production.yml"
test -s "$Snapshot/release.txt"
test -d "$Snapshot/cert"
test ! -e "$Failed"
# 先用快照配置解析并核对旧镜像引用，再确认该镜像本机存在。
docker compose --env-file "$Snapshot/production.env" -f "$Snapshot/compose.production.yml" config --images
# 按上一步输出替换下面标签。
docker image inspect fayjack/s-ui:20261205-2404be4-r1 > /dev/null
mkdir -m 0700 "$Failed"
dc stop s-ui
cp -a /opt/s-ui/compose.production.yml /opt/s-ui/production.env /opt/s-ui/release.txt "$Failed/"
mv /opt/s-ui/db "$Failed/db"
mv /opt/s-ui/cert "$Failed/cert"
cp -a "$Snapshot/db" /opt/s-ui/db
cp -a "$Snapshot/cert" /opt/s-ui/cert
cp -a "$Snapshot/compose.production.yml" "$Snapshot/production.env" "$Snapshot/release.txt" /opt/s-ui/
dc config --quiet
dc up -d --no-build --pull never --wait --wait-timeout 180
dc logs --tail 100 s-ui
dc exec -T s-ui ./sui healthcheck
```

保留故障数据供排查。Nginx 配置和宿主机证书若也发生变化，应先留存现状，再按实际需要恢复匹配配置，`nginx -t` 成功后重载；不要用旧证书覆盖仍然有效的新证书。重新执行登录、订阅和实际代理验收。

### 10.3 异机恢复

先准备相同 CPU 架构的 Docker 主机，导入旧镜像，恢复固定路径下的 Compose、环境、`db`、`cert`，必要时恢复 Nginx 和完整 `/etc/letsencrypt`。核对 UID/GID、端口、防火墙、域名解析及节点公网地址；隔离验收通过后再切换 DNS 或客户端。恢复过程中不能让两套实例竞争同一端口或误发相同生产配置。

## 11. 常见问题

| 现象 | 排查与处理 |
| --- | --- |
| Windows Docker 管道不存在 | 启动 Docker Desktop 的 Linux 引擎，确认 Server 可用再构建 |
| `bind source path does not exist` | 按 `production.env` 创建正确的绝对路径；先核对路径，不要改成自动创建掩盖拼写错误 |
| 构建失败或工具链版本不存在 | 保留完整日志，检查镜像标签、依赖版本、网络、代理、磁盘和内存；不得跳过 TLS 校验 |
| `exec format error` | 核对镜像与目标主机架构，使用匹配构建，不只改 Compose `platform` |
| 公网无法访问 2095 | 这是默认回环发布方式；使用 SSH 隧道或 HTTPS 域名 |
| Nginx 502 | 检查容器健康状态、宿主机映射、`proxy_pass` 端口和后端是否意外启用 TLS |
| 反代登录 403/循环退出 | 检查 Host、Origin、`X-Forwarded-Proto`，清理旧站点 Cookie 后重试；不要关闭来源检查 |
| 资源或 API 404 | 检查 `/app/` 是否保留，`proxy_pass` 是否错误追加 `/`；路径修改需联动前端入口和反代 |
| 订阅地址是 HTTP 或带 2096 | 显式设置 `subURI=https://sub.example.com/sub/`，重新生成完整订阅链接 |
| 时间/流量重置点不对 | 核对面板 `timeLocation`，仅修改容器 TZ 不足以生效 |
| healthy 但代理不通 | 查看核心日志、维护模式、出站与 DNS、入站 TCP/UDP 映射和云安全组；健康检查只测面板 |
| 修改源码后没有变化 | 重新构建唯一标签并切换镜像，重启容器不会编译源码 |
| 改面板端口后失联 | 同步修改容器端口映射和反代；尽量只改宿主机发布端口 |
| 数据库锁/目录权限错误 | 检查重复实例、挂载与 UID/GID；避免共享网络盘和运行中直接覆盖数据库 |
| 续期失败 | 检查 timer、HTTP 验证路径、域名 A/AAAA、80 入站、CA 日志及部署钩子 |

## 12. 本次方案校验记录

本节仅记录部署文件的静态检查，不代表应用已上线：

- `compose.local.yml`：本机 `docker compose config --quiet` 通过。
- `deploy/compose.production.yml`：示例环境解析通过；核对了回环端口、持久化挂载、只读证书、本地更新模式、日志轮转与文件句柄限制；确认缺少 `SUI_IMAGE` 或 `SUI_DATA_DIR` 时拒绝解析，宿主机端口覆盖和 Windows 绝对路径解析符合预期。
- 文档：仓库相对文件链接存在、Markdown 代码块闭合、PowerShell 示例语法通过；Bash 示例仅做语法解析，不执行部署。`git diff --check` 通过。
- 未进行镜像构建、Go/前端测试、容器及 Nginx 运行验证；当前 Docker 引擎不可用，生产域名、目标服务器及证书也未提供。

服务交付时应补存：主仓库与前端提交、未提交变更记录、镜像 ID/架构、镜像文件 SHA256、实际 Compose/环境文件、验收记录，以及可用的旧镜像和匹配备份。Compose 参数插值和 `--env-file` 行为参照 [Docker 官方文档](https://docs.docker.com/compose/how-tos/environment-variables/variable-interpolation/)。
