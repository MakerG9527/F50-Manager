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
