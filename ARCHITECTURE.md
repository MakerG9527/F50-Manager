# F50 Manager 架构

## 请求与设备边界

浏览器加载 go:embed 下的 web/dist。前端用 fetch 请求状态，用 XHR 传输单文件。Go 标准库提供 HTTP、凭据和会话管理。API 持有一个容量为 1 的通道，锁覆盖整次设备发现、列目录、核对及执行。一个进程内不会并行调用 MTP。禁止同时运行多个管理器或其他 MTP 工具。长传输时状态请求可能需要等待。

internal/storage.Driver 定义 Probe、List、Upload、Download、Mkdir 和 Delete。Mock 在私有临时目录生成两块逻辑卷，容量基数为示例值。Photo 扫描 Linux sysfs，要求恰好一个 19d2:1353。每条命令前重新比较端口。拔插后由下一次 Probe 重建端口和卷清单。失败时不自动重放写命令。无后台 USB 轮询守护进程，前台可见时每 30 秒刷新一次。

所有 gphoto2 命令用 exec.CommandContext 直接传递参数，固定 LC_ALL=C.UTF-8。TR3000 上的 C 区域设置会把中文名转成星号，导致文件无法可靠识别。容量依赖 [Storage N] 的 basedir、totalcapacity、free。按 /store_ 加 8 位十六进制字符识别动态卷。目录用 --quiet --list-folders，文件用 --parsable --list-files，均带 --no-recurse。格式依据 [2.5.32 actions.c](https://github.com/gphoto/gphoto2/blob/v2.5.32/gphoto2/actions.c) 编写，已比对 TR3000 的实际输出，其他固件需另行核对。每条查询输出上限 512 KiB，单目录最多显示 3000 项。解析错误拒绝操作。

## 多地址监听

新安装仍只绑定主地址 127.0.0.1:8090。Linux 可通过 -extra-listen 或 F50_EXTRA_LISTEN 指定逗号分隔的 私有IP:端口@接口。每个附加套接字使用 SO_BINDTODEVICE 绑定指定接口，拒绝通配地址、公网地址以及重复的地址与接口组合。可将同一 IP 分别绑定到两个不同接口。附加入口每 15 秒检查接口索引，丢失或重建后独立重试，失败重试间隔 5 秒。所有监听使用同一 HTTP 服务器、凭据、会话和串行 MTP 队列。

OpenWrt procd 从 /etc/f50-manager/extra-listen 和 /etc/f50-manager/native-host 读取可选配置。native-host 是私有 IPv4 地址，通过 -native-host 或 F50_NATIVE_HOST 指定。仅直连请求的 status 响应返回此覆盖值，判定依据为请求到达的本机套接字地址，回环客户端沿用本机 SSH 转发。

## API

统一 POST /api/ 加下表路径，要求 X-F50 头为 1。使用标准库跨源保护，不开放 CORS。除 login 外均校验 HttpOnly、SameSite=Strict 会话。单管理员、单活动会话，重新登录替换旧令牌，8 小时绝对过期，注销或重启失效。错误密码后全局等待 2 秒。凭据为随机 16 字节盐和 PBKDF2-HMAC-SHA256 派生的 32 字节结果，600000 次迭代。仅限可信管理通道，程序不终止 TLS。Cookie 不区分端口，建议给本地隧道独立主机名，避免在同一主机运行不受信任的应用。

| 路径 | 请求 | 响应 |
|---|---|---|
| login / logout | 原始 UTF-8 密码 / 空 | 204 |
| status | 空 | online、device、metrics、mock、readonly、deletion、limit、nativeHost |
| metrics | 空，不访问设备 | 进程、负载与内存快照 |
| list | 查询参数 path | items、writable |
| mkdir | path、name | 204 |
| upload | path、name，原始字节及 Content-Length | 204 |
| download | path、name、version | application/octet-stream |
| delete | path、name、version、confirm，要求启动时显式启用 | 204 |

## 数据完整性与限制

路径须从本次 Probe 的卷根开始。段长最多 160 字节，排除隐藏项、选项前缀、控制字符、斜杠、反斜杠和 Windows 非法字符。仅允许在卷根创建 F50-Manager 和在其内写入。禁止覆盖、递归删除和目录删除。真实文件的 Version 由 USB 端口与原始元数据行摘要派生，下载和删除前重新枚举且要求名称唯一。根据 [gphoto2 参数分派](https://github.com/gphoto/gphoto2/blob/v2.5.32/gphoto2/main.c#L1552-L1562)，文件名缺少点号时存在按序号解析的风险，故拒绝此类操作。版本不是内容哈希，同名同元数据替换、外部并发写入及检查与执行间的竞态无法完全排除。

上传要求 Linux /tmp 为 tmpfs 且至少可用 64 MiB。以 0700 私有目录、0600 文件暂存，写入前再核对端口、容量、同名项，正常退出请求时清理。Mock 另设约 64 MiB 总量阈值。下载使用 --stdout，经限长 Writer 到 HTTP，大小必须已知。浏览器持有下载 Blob。未验证 libgphoto2 内部缓冲和临时文件行为。16 MiB 上限和 24 MiB Go 软目标不构成对所有子进程的硬内存保证。

普通操作超时 25 秒，传输 150 秒，上传读体另限 90 秒。前端取消中断 XHR，服务端通过请求上下文终止子进程。进度与平均速率仅覆盖浏览器链路。取消或断电可能留下设备端半文件，SIGKILL 也可能留下临时目录，需人工核对，禁止自动删除设备对象。任务仅保留当前页面最近一次。

## GL.iNet 单点登录（默认关闭）

启用 `-gl-sso` 后，菜单左键或轻触文件管理，向同一私网 IPv4 的 8090 提交空表单 `POST /gl-login`。只接受与本地监听地址匹配的 Host 和该 IP 的 HTTP 80 Origin。独立 API 仍受原有跨源检查和 X-F50 头保护。

浏览器按主机共享 Cookie。服务从 Admin-Token 查找本机 gl-session 的状态表，要求 username 和 aclgroup 均为 root。固定参数调用 /bin/ubus，限时两秒，不续期、不记录结果。成功后签发原有 HttpOnly 会话，在内存绑定后台令牌摘要，303 跳转 /#files。每次授权新 API 请求重新核验，退出后台后新请求失效，已开始的传输不主动中断。退出文件管理不会注销路由器。保留原有单会话机制，新登录替换旧登录。密码登录不依赖 gl-session。

## 短信入口（可选）

`-sms-config` 读取本地配置。首行是固定 F50 私网 IPv4 和出口网卡，以 @ 分隔。后续每行是已配置额外监听的同一 IPv4、8091 端口、网卡及允许的来源网段。使用 Linux 设备绑定套接字，来源限制为 IPv4 私网 /24 或更窄。默认不开启，不自动改防火墙。`POST /api/status` 的 smsEntry 布尔字段表示当前地址和来源是否匹配配置，不表示实时可达性。

独立端口反向代理原生页面。固定上游，过滤请求头，隔离代理 Cookie，不转发 GL 管理员和文件管理 Cookie。仅对 /index.html 在 128 KiB 以内的响应添加一次性导航脚本。检测到登录页转首页后重新载入 /index.html?inbox=1#smslist，避免同页切换被尚在加载的首页覆盖。原厂界面自行认证和请求短信，管理器不主动查询、解析或记录短信和密码。代理会经手原厂流量，HTTP 仅限可信网络。短信入口与原生 8088 可能需要分别登录。原生网页可能附带其他设备管理功能，此端口不是只读短信 API。
