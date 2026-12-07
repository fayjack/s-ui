# S-UI 本地构建、安装与更新指南

本指南适用于 `fayjack/s-ui` 的本地 Docker 流程：使用当前检出的后端和前端源码构建镜像，在本机启动，或将镜像导出后复制到服务器安装、更新。

本流程使用 [compose.local.yml](compose.local.yml)，不下载上游 S-UI 发布包，也不使用上游应用镜像。原上游说明保存在 [README.upstream.md](README.upstream.md)，许可证见 [LICENSE](LICENSE)。

公开文档使用示例地址和账号占位符，实际部署信息单独保管。`127.0.0.1` 代表当前设备本机；远程使用时将服务地址示例替换为自己的服务器地址，后端回环监听配置按说明保留。

**生产部署请先阅读 [完整中文部署方案](docs/DEPLOYMENT.zh-CN.md)**：包含项目核对结论、服务器准备、版本化镜像交付、HTTPS、初始化、验收、备份、升级与回滚。配套配置位于 [deploy/](deploy/)，本 README 保留本机操作步骤。

日常使用请阅读 [S-UI 中文操作手册](docs/S-UI-操作手册.zh-CN.md)；需要直接连接或给同事开通账号，请阅读 [最简 VPN 配置流程](docs/VPN-最简配置流程.zh-CN.md)。文档按当前 EC2、Trojan WebSocket 与公网 HTTPS 配置编写。

中国电信网页访问的诊断、BBR 与连接复用设置及实测结果见 [代理速度优化记录](docs/PROXY-PERFORMANCE.zh-CN.md)。

> 当前验证状态（2026-12-06）：已完成 Docker 镜像构建、前端 133 项测试、Docker 构建配置下的 Go 全包测试、本机和 EC2 容器启动、数据库持久化、可信公网 HTTPS 与管理员登录验收；已用独立 Mihomo 客户端验证 Trojan WebSocket 的 HTTPS 出网和 UDP DNS 转发。尚未进行 30–40 人并发负载验收，详见部署方案与操作手册。

## 目录

1. [本地流程的范围](#1-本地流程的范围)
2. [目录与环境准备](#2-目录与环境准备)
3. [首次构建与启动](#3-首次构建与启动)
4. [首次登录与远程访问](#4-首次登录与远程访问)
5. [端口、证书和数据](#5-端口证书和数据)
6. [日常管理](#6-日常管理)
7. [备份](#7-备份)
8. [本地更新](#8-本地更新)
9. [离线安装与更新](#9-离线安装与更新)
10. [回滚与恢复](#10-回滚与恢复)
11. [源码、子模块与依赖](#11-源码子模块与依赖)
12. [故障排查](#12-故障排查)
13. [停止与移除](#13-停止与移除)

## 1. 本地流程的范围

```text
本地后端源码 + 本地 frontend 文件
                ↓
       Docker 联网构建镜像
                ↓
       fayjack/s-ui:local
          ↙             ↘
    本机部署         导出镜像文件
                         ↓
                 离线主机导入、部署
```

| 项目 | 本流程的行为 |
| --- | --- |
| 后端、前端 | 使用本地检出的源码 |
| S-UI 应用镜像 | 自行构建为 `fayjack/s-ui:local` |
| 安装和更新 | 使用本地镜像创建或替换容器 |
| 面板在线更新 | 设置 `SUI_UPDATE_MODE=local`，不向 GitHub 检查版本，拒绝在线升级 |
| 首次构建 | 仍需联网下载基础镜像、系统包、npm 和 Go 依赖 |
| 离线目标主机 | 预装 Docker/Compose 后，可导入镜像部署，无须源码、Go 或 Node |
| 程序运行 | DNS、代理、远程规则及证书等功能仍可能访问网络 |

**离线安装不等于离线编译。** 当前没有打包完整的离线编译工具链及依赖仓库，仅保存源码不能保证断网重建。自行编译也不能替代源码和依赖审计。

本文不使用原来的 `install.sh`、`s-ui update` 或 `docker-compose.yml`，这些文件仍保留上游在线安装行为。所有 Compose 命令都显式指定 `-f compose.local.yml`。

## 2. 目录与环境准备

### 2.1 进入仓库

当前 Windows 工作目录：

```powershell
Set-Location 'D:\Projects\s-ui'
```

后续命令均在仓库根目录执行。Linux 服务器可使用自己的目录，例如 `/opt/s-ui-local`。更新时应保持部署目录不变，否则相对路径对应的数据目录也会改变。

```text
s-ui/
├─ compose.local.yml       本地构建、部署配置
├─ Dockerfile              前后端多阶段构建
├─ entrypoint.sh           容器启动和数据库迁移
├─ frontend/               已检出的前端子模块
├─ go.mod / go.sum         Go 依赖版本和校验信息
├─ service/                包含本地更新模式的后端实现
├─ db/                     首次启动后生成的数据库目录
├─ cert/                   自行放置的证书和私钥
├─ backup/                 自行创建的备份目录
└─ s-ui-local.tar          可选的离线镜像文件
```

不要提交数据库、备份、私钥或镜像包。`db/`、`backup/` 和 `s-ui-local*.tar` 已有 Git 忽略规则；`cert/` 及其他命名的敏感文件应另行检查忽略规则。

### 2.2 Docker 环境

- Windows：安装并启动 Docker Desktop，使用 Linux 容器引擎。
- Linux：安装并启动 Docker Engine，提供 Docker Compose v2。
- 当前用户需有访问 Docker 引擎的权限。
- 首次构建机需能访问镜像仓库、Alpine 软件源、npm 和 Go 模块下载服务。
- 为依赖、编译缓存和镜像预留充足磁盘空间。

```sh
docker version
docker compose version
docker info
```

`docker version` 应能显示 Server 信息；仅有 Client 不代表引擎可用。宿主机不必安装 Go、Node 或 npm，这些工具在构建容器中运行。

### 2.3 确认源码完整

```sh
git status --short --branch
git rev-parse HEAD
git -C frontend rev-parse HEAD
```

应存在 `frontend/package.json` 和 `frontend/package-lock.json`。前端缺失时，在可联网环境执行：

```sh
git submodule update --init --recursive
```

该命令获取主仓库记录的子模块提交。不要用 `--remote` 自动追踪上游最新代码，除非已经审核过变更。

**本地改动不代表已经推送到 GitHub。** 换机器重新克隆前，确认远端包含 `compose.local.yml`，以及 `service/update.go`、`service/upgrade.go` 中的本地模式逻辑；否则应传输完整本地源码，或直接使用本机导出的镜像。

## 3. 首次构建与启动

### 3.1 校验配置

```sh
docker compose -f compose.local.yml config
```

确认输出包含本地镜像 `fayjack/s-ui:local`、`pull_policy: never`、环境变量 `SUI_UPDATE_MODE: local`，以及 `/app/db`、`/app/cert` 挂载。

### 3.2 构建镜像

```sh
docker compose -f compose.local.yml build
```

构建过程安装前端依赖、编译前端、下载 Go 模块并编译后端。Dockerfile 中的 `libcronet.so` 来自 `go.mod` 指定的模块，并通过 Go 模块校验机制获取；它属于预编译依赖，不是所有组件都从源码编译。

查看结果：

```sh
docker image inspect fayjack/s-ui:local --format '{{.Id}} {{.Os}}/{{.Architecture}}'
```

### 3.3 启动

```sh
docker compose -f compose.local.yml up -d --no-build --pull never
docker compose -f compose.local.yml ps
docker compose -f compose.local.yml logs --tail 100 s-ui
```

`--no-build` 禁止启动时重新构建，`--pull never` 禁止拉取应用镜像。本地镜像不存在时，应先构建或导入。

已有数据库时，启动脚本会先执行迁移。首次初始化及健康检查需要一定时间；出现持续重启时，先查看日志。

## 4. 首次登录与远程访问

默认地址：

```text
面板：http://127.0.0.1:2095/app/
订阅服务前缀：http://127.0.0.1:2096/sub/
```

订阅前缀不是完整的个人订阅链接，实际链接应由面板生成。

**全新数据库默认用户名和密码均为 `admin`。** 先通过本机或 SSH 隧道登录并修改管理员凭据，再配置其他访问方式。本流程不经过原安装脚本，因此不会执行其中生成随机账号的分支。已有数据库继续使用已有账号。

首次登录后还需在面板设置中将时区改为 `Asia/Shanghai`。数据库中的默认 `timeLocation` 是 `Asia/Tehran`；Compose 的 `TZ` 不会覆盖该设置，流量重置等调度使用面板保存的时区。

### 远程服务器使用 SSH 隧道

默认端口仅发布到服务器的 `127.0.0.1`，不能直接通过公网 IP 访问。在自己的电脑上执行，替换 SSH 用户和服务器地址：

```sh
ssh -N -L 12095:127.0.0.1:2095 -L 12096:127.0.0.1:2096 SSH_USER@SERVER_IP
```

保持终端运行，在自己电脑浏览器打开 `http://127.0.0.1:12095/app/`。

长期访问可自行配置反向代理和 HTTPS。如果反向代理在另一个容器中，其 `127.0.0.1` 不是宿主机，应通过共享 Docker 网络等方式连接。

## 5. 端口、证书和数据

### 5.1 面板和订阅端口

当前配置：

```yaml
ports:
  - "127.0.0.1:2095:2095"
  - "127.0.0.1:2096:2096"
```

格式为 `宿主机监听地址:宿主机端口:容器端口`。例如只修改宿主机面板端口：

```yaml
  - "127.0.0.1:12095:2095"
```

若在面板内修改程序监听端口，还要同步修改映射最右侧的容器端口。容器内程序应使用适当的通配监听地址；若绑定到容器内回环地址，Docker 发布端口可能无法访问。

修改 Compose 后应用配置：

```sh
docker compose -f compose.local.yml up -d --no-build --pull never
```

### 5.2 代理入站端口

默认只映射面板和订阅端口。创建代理入站后，需按实际监听端口及 TCP/UDP 协议增加映射。例如入站使用 `8443` 时：

```yaml
  - "8443:8443/tcp"
  - "8443:8443/udp"
```

未指定宿主机地址通常会对所有接口发布，还需配置主机防火墙和云安全组。TUN 等功能可能额外需要 `/dev/net/tun` 和 `NET_ADMIN` 权限，当前 Compose 没有启用。

### 5.3 证书

将已有证书放入宿主机目录：

```text
cert/fullchain.pem
cert/privkey.pem
```

面板填写容器内路径：

```text
证书：/app/cert/fullchain.pem
私钥：/app/cert/privkey.pem
```

证书和私钥应成对设置。`cert/` 以只读方式挂载，签发和续期在宿主机或外部系统完成，本流程不会自动申请证书。启用面板 TLS 后改用 HTTPS，并使用与证书匹配的域名。

### 5.4 持久化数据及运行权限

`./db:/app/db` 保存 SQLite 数据库及可能存在的 WAL/SHM 文件。更换容器不会删除该宿主机目录。不要让两个实例同时使用同一数据库目录，也不要将运行中的单个 `s-ui.db` 文件复制出来当作完整备份。

当前容器默认以 root 运行。如需设置 `SUI_UID`/`SUI_GID` 降权，应先确认目录权限和入站功能；低端口和 TUN 可能需要额外能力。

## 6. 日常管理

```sh
# 状态
docker compose -f compose.local.yml ps

# 持续查看日志，按 Ctrl+C 退出日志跟踪
docker compose -f compose.local.yml logs --tail 100 -f s-ui

# 应用版本
docker compose -f compose.local.yml exec -T s-ui ./sui -v

# 健康检查，只检查面板端口，不代表代理功能已经通过测试
docker compose -f compose.local.yml exec -T s-ui ./sui healthcheck

# 确认本地模式，预期输出 local
docker compose -f compose.local.yml exec -T s-ui printenv SUI_UPDATE_MODE

# 重启、停止、启动已存在的容器
docker compose -f compose.local.yml restart s-ui
docker compose -f compose.local.yml stop s-ui
docker compose -f compose.local.yml start s-ui
```

修改 Compose 环境变量、端口或镜像后，使用 `up -d --no-build --pull never` 应用变更；单独 `restart` 不会应用新的容器配置。

`SUI_UPDATE_MODE=local` 只控制 S-UI 在线版本检查和升级，不是网络隔离开关。其他出站访问需单独通过网络策略管理。

## 7. 备份

更新前至少保存旧镜像、数据库目录、Compose 配置和证书，并记录备份时间。备份可能包含管理员、代理凭据等敏感信息，应限制访问。

### 7.1 停机备份

先停止容器，再复制整个 `db/`。以下名称仅为示例，每次备份应使用新目录，避免覆盖之前的备份。

Windows PowerShell：

```powershell
docker compose -f compose.local.yml stop s-ui
New-Item -ItemType Directory -Path '.\backup\before-update-001'
Copy-Item -LiteralPath '.\db' -Destination '.\backup\before-update-001\db' -Recurse
Copy-Item -LiteralPath '.\compose.local.yml' -Destination '.\backup\before-update-001\compose.local.yml'
if (Test-Path -LiteralPath '.\cert') {
    Copy-Item -LiteralPath '.\cert' -Destination '.\backup\before-update-001\cert' -Recurse
}
docker compose -f compose.local.yml start s-ui
```

Linux Shell：

```sh
docker compose -f compose.local.yml stop s-ui
mkdir -p backup/before-update-001
sudo cp -a db backup/before-update-001/db
cp -a compose.local.yml backup/before-update-001/compose.local.yml
if [ -d cert ]; then sudo cp -a cert backup/before-update-001/cert; fi
docker compose -f compose.local.yml start s-ui
```

确认停止和复制均成功后再继续更新；备份失败时应先处理原因。Linux 数据目录可能归 root 所有，示例使用 `sudo cp -a` 保留属性。

### 7.2 在线逻辑备份

可使用面板数据库备份功能，或先在容器内生成备份，再原样复制到宿主机：

```sh
docker compose -f compose.local.yml exec -T s-ui ./sui backup -output /tmp/s-ui-backup.db
docker compose -f compose.local.yml cp s-ui:/tmp/s-ui-backup.db ./s-ui-backup.db
```

确认输出显示成功且文件非空，再移入受控的备份目录。在线逻辑备份不包含证书，也不一定包含整个停机目录快照中的所有文件；升级回滚优先保留完整停机备份。

不要使用 PowerShell 的文本重定向 `>` 保存二进制数据库输出，以免不同版本下出现编码或内容问题。

## 8. 本地更新

本地更新指审核代码后重新构建、替换镜像，不使用面板在线升级或 `s-ui update`。

### 8.1 保存旧版本及数据

```sh
git rev-parse HEAD
git -C frontend rev-parse HEAD
docker image inspect fayjack/s-ui:local --format '{{.Id}}'
docker image tag fayjack/s-ui:local fayjack/s-ui:before-update-001
```

每次更新使用新的回滚标签，再按第 7 节完成停机数据备份。镜像标签只保存程序，不备份挂载的数据库。

### 8.2 准备并审核代码

人工修改本地代码，或同步自己已经审核的提交。更新前检查 `git status`，保存现有修改，不要强制重置覆盖未保存的本地工作。

如果主仓库记录的前端提交变化，在可联网机器执行：

```sh
git submodule update --init --recursive
```

### 8.3 构建并替换

```sh
docker compose -f compose.local.yml build
docker compose -f compose.local.yml up -d --no-build --pull never
docker compose -f compose.local.yml ps
docker compose -f compose.local.yml logs --tail 100 s-ui
docker compose -f compose.local.yml exec -T s-ui ./sui healthcheck
```

构建成功后才执行 `up`。旧容器通常可以在构建期间继续运行，替换时会有短暂中断。新容器启动时可能迁移数据库；验证登录、订阅和代理入站均正常后，再清理旧镜像和备份。

版本号来自 `config/version`；同一版本号下的本地改动可能不会改变面板版本显示，应结合 Git 提交和镜像 ID 区分构建。构建缓存不保证能够断网重建。

## 9. 离线安装与更新

### 9.1 联网构建机导出

先完成构建、启动和功能验证，再导出。镜像 Linux CPU 架构需与目标机匹配，本指南不保证任意架构交叉构建可用。

```sh
docker image inspect fayjack/s-ui:local --format '{{.Os}}/{{.Architecture}}'
docker image save -o s-ui-local.tar fayjack/s-ui:local
```

`docker image save` 保存镜像及其层，不包含数据库、证书和容器临时改动。不要用 `docker export` 代替。

Windows 计算摘要：

```powershell
Get-FileHash -LiteralPath .\s-ui-local.tar -Algorithm SHA256
```

Linux 计算摘要：

```sh
sha256sum s-ui-local.tar
```

传输 `s-ui-local.tar` 和 `compose.local.yml`；迁移旧实例时还要传输已备份的 `db/`、`cert/`。通过可信渠道传递摘要，在目标机重新计算并比较。校验和本身不能证明发布者身份。

### 9.2 离线主机导入、启动

目标主机预先安装并启动 Docker/Compose。将文件放入固定部署目录，进入该目录后执行：

```sh
docker image load -i s-ui-local.tar
docker image inspect fayjack/s-ui:local --format '{{.Id}} {{.Os}}/{{.Architecture}}'
docker compose -f compose.local.yml up -d --no-build --pull never
docker compose -f compose.local.yml ps
docker compose -f compose.local.yml logs --tail 100 s-ui
```

配置虽保留 `build:`，但显式指定 `--no-build --pull never` 时，只使用已导入镜像，不需要 Dockerfile、前端源码、Go 或 Node。不要在离线目标机运行 `build`、`pull` 或带 `--build` 的启动命令。

### 9.3 离线更新旧实例

1. 保持原部署目录及数据挂载位置不变。
2. 比较镜像文件摘要，保留旧镜像标签。
3. 备份数据库、Compose 配置和证书。
4. 执行 `docker image load -i s-ui-local.tar`。
5. 执行 `docker compose -f compose.local.yml up -d --no-build --pull never`。
6. 检查日志、登录、订阅和代理功能。

如需更换新代码对应的 Compose 文件，先比较端口、环境变量和挂载路径，避免覆盖原部署设置。

## 10. 回滚与恢复

回滚镜像不一定能回滚数据库格式。若新版本已迁移或写入数据库，应使用与旧版本匹配的更新前备份。恢复会丢失备份时点之后的修改和统计。

示例使用前文的 `before-update-001`。先确认数据库备份和旧镜像标签存在，且 `backup/db.failed-update-001` 尚不存在，再停止服务。

Windows PowerShell：

```powershell
docker compose -f compose.local.yml stop s-ui
Move-Item -LiteralPath '.\db' -Destination '.\backup\db.failed-update-001'
Copy-Item -LiteralPath '.\backup\before-update-001\db' -Destination '.\db' -Recurse
Copy-Item -LiteralPath '.\backup\before-update-001\compose.local.yml' -Destination '.\compose.local.yml' -Force
docker image tag fayjack/s-ui:before-update-001 fayjack/s-ui:local
docker compose -f compose.local.yml up -d --no-build --pull never --force-recreate
```

Linux Shell：

```sh
docker compose -f compose.local.yml stop s-ui
sudo mv db backup/db.failed-update-001
sudo cp -a backup/before-update-001/db db
cp -a backup/before-update-001/compose.local.yml compose.local.yml
docker image tag fayjack/s-ui:before-update-001 fayjack/s-ui:local
docker compose -f compose.local.yml up -d --no-build --pull never --force-recreate
```

保留失败版本的数据库便于排查。如果证书也发生过变更，按同样方式保留现状并恢复匹配证书。恢复后重新检查日志、健康状态及业务功能。

## 11. 源码、子模块与依赖

- 主仓库来源：`https://github.com/fayjack/s-ui`。
- 前端仍是子模块，`.gitmodules` 指向 `alireza0/s-ui-frontend`。普通镜像构建只读取已检出的本地文件，不自动更新子模块。
- Fork 主仓库不会同时 Fork 前端。若需独立维护前端，应另建自己的前端仓库，再修改子模块来源和提交记录。
- 前端通过 `npm ci` 和 `frontend/package-lock.json` 安装依赖。
- Go 依赖通过 `go.mod`、`go.sum` 获取；基础镜像、Alpine 包和 Go 工具链也属于构建供应链。
- `github.com/alireza0/s-ui` 是 Go 模块导入路径，保留它不等于运行时下载上游应用，不要全局替换该路径来更改安装来源。

基础镜像使用标签，系统包也可能变化，因此相同源码不保证重建出逐字节相同的镜像。长期可重复构建还需固定基础镜像摘要、包和工具链，并保存构建记录和依赖。

源码交付应保留项目许可证和原有版权信息。源码备份需包含前端文件；只保存主仓库里的子模块指针，不等于保存前端源码。

## 12. 故障排查

| 现象 | 检查及处理 |
| --- | --- |
| 引擎连接失败、`dockerDesktopLinuxEngine` 管道不存在 | 启动 Docker Desktop 的 Linux 引擎，再检查 `docker version` |
| Docker 权限错误 | 检查当前用户对引擎的访问权限，Linux 按主机管理策略处理 |
| `frontend/package.json` 缺失 | 联网初始化子模块，或复制完整前端目录 |
| npm、Go、Alpine 下载失败 | 首次构建需要网络；按日志检查源、DNS、代理及版本是否存在，不要关闭证书校验 |
| 本地镜像不存在 | 先构建或 `docker image load`，不要在离线机执行 `pull` |
| `exec format error` | 镜像 CPU 架构可能不匹配目标主机 |
| 端口被占用 | 更换宿主机端口或处理冲突服务；容器端口仍需与程序设置匹配 |
| 公网 IP 打不开面板 | 默认只发布回环地址，使用 SSH 隧道或反向代理 |
| 容器 healthy 但无法访问 | 健康检查只检查程序端口，核对发布端口、路径、HTTP/HTTPS 及容器内监听地址 |
| 改端口后打不开 | 同步核对面板设置、Compose 映射和浏览器地址 |
| 容器不断重启 | 查看日志，检查迁移、证书、配置和目录权限，不要删除数据库试错 |
| 证书找不到 | 使用 `/app/cert/...` 路径，确保证书和私钥均存在且可读 |
| 本地模式仍显示上游更新 | 检查环境变量和实际镜像，旧的上游镜像不包含本 Fork 的本地模式代码 |
| 改代码后行为没变化 | 需要重新 build 并 up，单独 restart 不会编译源码 |
| 更新后需回退 | 使用旧镜像和配套数据库备份，参见第 10 节 |

常用诊断命令：

```sh
docker compose -f compose.local.yml images
docker compose -f compose.local.yml config
docker compose -f compose.local.yml exec -T s-ui printenv SUI_UPDATE_MODE
docker compose -f compose.local.yml logs --tail 200 s-ui
```

## 13. 停止与移除

临时停止，保留容器：

```sh
docker compose -f compose.local.yml stop s-ui
```

移除该 Compose 项目的容器和网络：

```sh
docker compose -f compose.local.yml down
```

宿主机挂载的 `db/`、`cert/` 和备份仍保留，镜像也不会因此删除。确认不再使用、且已保留所需回滚版本后，可单独移除本地应用镜像：

```sh
docker image rm fayjack/s-ui:local
```

数据删除属于单独操作，本文不提供一键清库命令。长期保存应保留可用镜像、匹配的数据备份、部署配置和校验记录。
