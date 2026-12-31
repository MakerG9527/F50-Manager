# F50 Manager

**把中兴 ZTE F50 的内置存储和 TF 卡放进同一个中文文件管理器。** 将 F50 通过 USB 连接到 OpenWrt 路由器或 Linux 主机后，就能用手机或电脑浏览、上传和下载文件。无需修改 F50 固件或获取 Root 权限。

[下载 v0.2.0](https://github.com/MakerG9527/F50-Manager/releases/tag/v0.2.0) · [硬件实测](HARDWARE.md) · [架构与 API](ARCHITECTURE.md) · [版本记录](CHANGELOG.md) · [MIT](LICENSE)

| 想做什么 | 从这里开始 |
| --- | --- |
| 没有 F50，先看看界面 | [Windows 模拟体验](#windows-模拟体验) |
| 在 ARM64 路由器上运行 | [实机安装](#实机安装) |
| 从手机、局域网或 WireGuard 访问 | [连接管理器](#连接管理器) |
| 自行编译或贡献代码 | [源码构建](#源码构建) |

## v0.2.0 新增 GL.iNet 后台集成

在 GL-MT3600BE 4.9.2 上，可将「F50 管理」加入原厂侧栏。点击「文件管理」复用路由器管理员登录状态。点击「查看短信」后，首次通过中兴认证即可进入收件箱。「原生后台」继续使用原有入口。

这些功能默认关闭。请先阅读 [菜单、单点登录和短信入口配置](deploy/gl-menu/README.md)。ARM64 包含菜单文件，不含 gPhoto2。该机原厂 gPhoto2 2.5.26 缺少 `--parsable`，实测替代方案见 [硬件记录](HARDWARE.md)。从 v0.1.0 升级时，`upgrade` 只替换程序。如需新功能，需将新版 procd 脚本的两个可选开关合并到原有启动脚本，保留自定义 PATH。

## 功能与边界

- **设备概览**　显示 USB 在线状态、协商速率、存储容量、主机负载及内存使用。前台每 30 秒自动刷新。
- **文件管理**　浏览双卷、搜索当前目录、创建文件夹、上传和下载。支持中文与空格文件名、移动端导航和深色模式。
- **传输反馈**　显示最近一次任务的浏览器侧速度和进度，区分上传完成与等待 MTP 写入。取消后请刷新核实设备上的文件。
- **部署**　Go 内嵌 Vue 3 前端，不依赖 CDN。主机需要 gPhoto2 和 USB 驱动，无需 Node.js、Python 或 Docker。
- **原生后台**　提供桌面版和手机版快捷入口。短信由 F50 原生页面处理。可选的 8091 代理会转发登录和短信流量，不主动查询或记录密码、短信正文和验证码。仅在可信网络使用。

> 单文件上传和下载上限均为 **16 MiB**，只处理带扩展名的文件。写入限每个卷根下的 `F50-Manager/` 目录，不覆盖同名文件，每卷保留至少 1 GiB。删除默认关闭。请先备份重要数据。

## Windows 模拟体验

从 [Releases](https://github.com/MakerG9527/F50-Manager/releases) 下载并解压 `f50-manager-v0.2.0-windows-amd64.zip`。在解压目录打开 PowerShell，运行：

```powershell
.\scripts\mock.ps1
```

首次按提示设置管理密码，打开 [本机控制台](http://127.0.0.1:8090/)。进入任意模拟卷的 `F50-Manager` 目录即可试传文件。按 Ctrl+C 停止。模拟数据仅在进程运行期间保留，密码校验文件 `manager.auth` 保留在解压目录。**没有默认密码。**

## 实机安装

已验证的组合为 Cudy TR3000、OpenWrt 25.12.7、Linux ARM64、gPhoto2 2.5.32 和 USB ID 为 `19d2:1353` 的 F50。其他固件、USB 模式或驱动版本请先对照 [硬件检查清单](HARDWARE.md)。

### 1. 检查主机

使用支持数据传输的 USB 线连接 F50。在目标主机执行：

```sh
uname -m
df -h /tmp
gphoto2 --version
gphoto2 --auto-detect
```

预编译包适用于 `aarch64`。缺少 gPhoto2 时，请从匹配固件的软件源安装 CLI、libgphoto2、PTP2 驱动与 libusb。上传要求 `/tmp` 是 tmpfs 且至少有 64 MiB 可用。不要同时运行其他 MTP 客户端。

### 2. 校验并安装

下载 `f50-manager-v0.2.0-linux-arm64.tar.gz` 和同版本的 `SHA256SUMS`。在可信的私有目录中核对外部摘要后解压。首次安装需要 root、交互式终端以及可写的系统分区。

```sh
grep '  f50-manager-v0.2.0-linux-arm64.tar.gz$' SHA256SUMS | sha256sum -c -
mkdir -m 700 f50-release
cd f50-release
tar -xzf ../f50-manager-v0.2.0-linux-arm64.tar.gz
sha256sum -c SHA256SUMS
sh deploy/manage.sh install
```

请在两次校验均通过后再安装。首次设置至少 12 字节的独立口令。安装脚本将程序放在 `/usr/bin/f50-manager`，凭据放在 `/etc/f50-manager/manager.auth`，启用 procd 或 systemd 服务。默认使用 root 访问 USB，**仅监听 127.0.0.1:8090**。脚本不会修改路由、DNS、防火墙或 WireGuard。

若只想临时只读试用，可跳过安装，使用 `bin/f50-manager -init -auth ./trial.auth` 从标准输入初始化凭据（请使用隐藏输入方式），再运行 `bin/f50-manager -readonly -auth ./trial.auth`。不要同时运行正式服务。

## 连接管理器

### 默认方式 · SSH 隧道

在电脑终端将 `ROUTER_IP` 替换为路由器地址，连接前核对 SSH 主机指纹。

```sh
ssh -N -L 127.0.0.1:8090:127.0.0.1:8090 root@ROUTER_IP
```

保持终端开启，浏览器访问 [http://127.0.0.1:8090/](http://127.0.0.1:8090/)。关闭隧道不会停止路由器服务。需要原生入口时，可在 SSH 命令的目标主机前加上 `-L 127.0.0.1:8088:F50_IP:80`，将 `F50_IP` 替换为原生管理地址。

### 可选方式 · LAN 和 WireGuard

OpenWrt 支持按接口绑定额外地址。在 `/etc/f50-manager/extra-listen` 写入一行配置，用实际私有地址和接口名替换占位符，按需只保留一个入口：

```text
LAN_IP:8090@LAN_INTERFACE,WG_IP:8090@WG_INTERFACE
```

重启 `/etc/init.d/f50-manager restart` 后，手机可在相应网络打开 `http://LAN_IP:8090/` 或 `http://WG_IP:8090/`。确保已有路由和入站策略允许可信客户端访问。如果原生后台已转发至另一私有地址的 8088 端口，可在 `/etc/f50-manager/native-host` 单独填写该 IPv4 地址。此配置只生成链接。

> 服务不内置 HTTPS。仅在可信网络使用 HTTP，远程访问建议走 SSH 或 WireGuard。不要把 8090 直接映射到公网。单管理员只保留一个活动会话，新设备登录会使旧会话失效。

## 维护

在解压后的发布目录执行下列命令。升级前请备份配置、停止传输并检查可用闪存。

| 操作 | 命令 | 影响 |
| --- | --- | --- |
| 升级 | `sh deploy/manage.sh upgrade` | 替换程序，保留上一版与现有凭据 |
| 回滚 | `sh deploy/manage.sh rollback` | 切换至上一版程序 |
| 卸载 | `sh deploy/manage.sh uninstall` | 停止并移除服务和程序，保留凭据 |

升级和回滚仅切换二进制文件，文件系统需支持硬链接。服务脚本或网络配置有变动时请单独检查。OpenWrt 可用 `/etc/init.d/f50-manager status`、`logread` 排查问题。

## 源码构建

开发机需要 Go 1.25+、Node.js 22.12+ 和 npm。构建脚本会安装锁定的前端依赖，执行类型检查、前端构建、Go 测试与 vet，再生成单个可执行文件。

```powershell
# Windows PowerShell
.\scripts\build.ps1
.\scripts\smoke.ps1
.\scripts\build.ps1 -Arm64
.\scripts\package.ps1
```

```sh
# Linux，按需选择当前架构或 ARM64
sh scripts/build.sh
sh scripts/arm64.sh
```

手动执行 `go test ./...` 前先运行 `npm --prefix web ci` 和 `npm --prefix web run build`，以生成 go:embed 所需的 `web/dist`。真实设备测试会写入测试文件，使用前请阅读 [测试说明](HARDWARE.md)。

## 贡献与许可

欢迎提交 Issue 或 Pull Request。报告问题时请附设备型号、固件和 gPhoto2 版本及脱敏错误信息。不要上传凭据、短信、真实文件列表、网络配置或私钥。

本项目是独立社区工具，与中兴无隶属关系。项目代码采用 [MIT 许可证](LICENSE)。第三方声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。后续计划见 [ROADMAP.md](ROADMAP.md)。
