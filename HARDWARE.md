# 硬件与实机验证

## 已验证的组合

| 组件 | 实测条件 |
| --- | --- |
| 路由器 | Cudy TR3000 256MB v1，OpenWrt 25.12.7，Linux 6.12.122，aarch64 |
| USB | ZTE F50，VID:PID `19d2:1353`，协商速率 5000 Mbps |
| 接口 | CDC Ethernet 控制和数据接口、MTP 接口；网络与存储共用物理 USB 连接 |
| 主机依赖 | gphoto2 2.5.32、libgphoto2、libgphoto2-port、libgphoto2-drivers-ptp2、libusb-1.0-0 |
| 存储 | 约 23 GiB 内置共享空间和约 59 GiB 可移动存储；路径与容量在运行时读取 |

设备必须支持 MTP。CLI 可能将 F50 显示为 USB PTP Class Camera。接口名、USB 设备号和存储编号可能变化。不要硬编码端口，不要对复合设备执行 USB reset 或解除 CDC 驱动绑定。GL.iNet Beryl 7 和 Raspberry Pi 5 尚未单独验收。

## 如何核对兼容性

在停止 Manager 和其他 MTP 客户端后执行 `gphoto2 --auto-detect`，确认 USB ID 和当前端口。将下列命令中的 PORT 替换为本次检测的 usb:总线号,设备号，ROOT 替换为 storage-info 返回的 basedir。不要公开包含个人信息的文件名或 USB 序列号。

```sh
LC_ALL=C.UTF-8 gphoto2 --port PORT --storage-info
LC_ALL=C.UTF-8 gphoto2 --port PORT --folder ROOT --no-recurse --quiet --list-folders
LC_ALL=C.UTF-8 gphoto2 --port PORT --folder ROOT --no-recurse --parsable --list-files
```

如果中文文件名出现星号，检查固件的 UTF-8 支持。若上传被拒绝，先检查目录是否在 `F50-Manager/` 内、文件是否同名、单文件大小、设备剩余空间以及 /tmp 的挂载类型。

## 实测结果

下表为早期开发版本在上述设备上经 SSH 隧道的单次端到端耗时，包含设备发现与 HTTP 开销，受缓存影响。每项都对比了原文件和下载文件的 SHA256。它们不代表 USB 总线或存储介质的极限速度。

| 存储 | 样本 | 上传 | 下载 | SHA256 |
| --- | ---: | ---: | ---: | --- |
| 内部 | 1 MiB | 0.77 s | 0.48 s | 一致 |
| 内部 | 16 MiB | 2.45 s | 1.45 s | 一致 |
| TF 卡 | 1 MiB | 1.52 s | 0.45 s | 一致 |
| TF 卡 | 16 MiB | 14.18 s | 2.39 s | 一致 |

- 两卷均验证了中文与空格文件名、重复名称保护、超限请求拒绝和上传接收中断后的恢复。内部存储另做了约 90 秒停传测试。暂存文件正常清理。
- 只读浏览后管理进程 RSS 约 8 MiB，短时传输测试高水位约 12 MiB。测量不包含 gPhoto2 子进程，不能视为长期上限。
- USB 重新插入后，重新启动管理器可以发现变化的端口并校验两卷样本。未验证同一进程在真实拔插过程中的恢复。
- 已验证 OpenWrt procd 安装、启用、服务重启、回环访问和 LAN 直连。客户端可打开多地址管理页，WireGuard 独立路径仍需针对实际网络核验。

## GL-MT3600BE 实测

固件 4.9.2，ARM64，fw3，USB 协商 5000 Mbps。原厂软件源 gPhoto2 2.5.26 缺少 `--parsable`。本机为管理器单独使用 OpenWrt 24.10 aarch64_cortex-a53 的 2.5.28 命令行程序，在 procd 的 PATH 中优先指定其目录，沿用设备的 libgphoto2 与 ptp2 驱动。升级启动脚本时需保留该 PATH。2.5.28 的 FILESIZE 数值前可能有空格，需使用包含兼容修复的构建。

实测通过 LAN 登录、两卷各 4 KiB 上传及逐字节回读、原生后台入口和 WireGuard 手机访问。传输后进程 RSS 约 12.4 MiB。已启用 procd 自启，未对整机断电复测。该组合的非 ASCII 文件名和长期稳定性待验证。

## 复测

默认 `go test ./...` 与 `scripts/smoke.ps1` 不操作真实硬件。后者会在 Windows 启动一个临时 Mock 实例并校验 1 MiB 文件。

**以下脚本会写入真实设备。** 先备份数据，确保只有一个专用测试服务，删除关闭，两块存储都已挂载。将测试服务经 SSH 转发至本机 127.0.0.1:18094。脚本从标准输入读取独立的临时管理器密码，建议使用隐藏输入，切勿传入 SSH 密码。

| Node.js 脚本参数 | 行为 |
| --- | --- |
| `node scripts/verify-storage.mjs --write-test-files` | 在各卷新建随机子目录，保留 1 MiB 和 16 MiB 随机样本 |
| `node scripts/verify-storage.mjs --recovery-test` | 模拟接收中断与超时，每卷留下一个 64 KiB 恢复样本 |

测试脚本不会自动删除样本。执行期间不要拔线。低空间和设备替换只进行模拟测试。

## 待验证

- 运行中热拔插以及 MTP 已经开始写入时的中断处理。
- 更多固件、单卷、systemd、整机重启、升级回滚和卸载。
- 长期资源稳定性和 gPhoto2 子进程峰值。可将 `scripts/monitor-24h.sh` 放到独立的私有 tmpfs 目录执行，每五分钟采集一次，重启会清空记录。

## MT3600BE 4.9.2 单点登录验证

- 本地通过菜单空表单测试、Vue 构建、Go 测试、vet 及 Linux ARM64 编译。模拟会话覆盖非管理员、错误来源、令牌不匹配和会话撤销。
- 实机使用局域网电脑分别访问 LAN 地址和 WireGuard 地址，后者点击菜单时使用 390 像素视口。登录原厂后台后直接访问 8090 仍显示密码框。菜单 POST /gl-login 返回 303，新标签页状态请求 200，显示两个存储入口，未出现密码框。移除测试浏览器的后台 Cookie 后 /api/metrics 返回 401。管理器进程一次 VmRSS 采样为 10716 KiB。
- 待验证手机经蜂窝网络走 WireGuard、原厂后台退出按钮联动和整机重启。未访问短信内容。

## MT3600BE 4.9.2 短信入口

- 原厂登录成功后的普通跳转指向 #home。单独保留 8088 转发，在 8091 提供可选原厂页面代理。设备出口绑定 USB 网络接口。
- 已通过本地代理测试、菜单测试、Vue 构建、Go 测试、vet 和 ARM64 编译。实机菜单校验通过，保留三条原有 8088 转发。新增一条仅限 WireGuard 指定网段和本机隧道地址的 TCP 8091 输入规则，核对运行时和持久配置。
- 局域网电脑分别访问 LAN 地址及隧道地址，均显示原厂密码输入框。浏览器隔离原厂业务脚本后模拟 #login → #home，两次均回到 #smslist。未输入密码、未读取短信。用户实测首版地址为 #smslist，但仍显示首页。
- 修订版采用单次整页加载。两地址浏览器模拟认证后，已确认新文档替换模拟首页内容。用户实机确认首次登录 F50 后自动进入短信列表，无需再次点击。手机蜂窝网络经 WireGuard 访问和重启后恢复仍待验证。
