# 版本记录

## v0.1.0

首次公开发布，面向通过 USB 连接中兴 F50 的 OpenWrt 和 Linux 用户。

- 设备概览显示 USB 连接、内置存储与 TF 卡容量、主机内存和运行时间。
- 通过 gPhoto2 串行浏览、创建目录、上传和下载，支持中文文件名。单文件上限 16 MiB，删除默认关闭。
- 中文界面支持深色模式、移动端布局、传输进度和取消。原生管理页面通过链接独立打开。
- 支持 Mock、只读模式、回环监听和按需配置的 LAN / WireGuard 入口。
- 提供 Linux ARM64 安装包、Windows x64 模拟体验包与 SHA256SUMS。

安装前请阅读 [部署说明](README.md) 和 [硬件验证范围](HARDWARE.md)。本版本不包含 gPhoto2，不自动配置防火墙或 WireGuard。
