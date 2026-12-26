# 贡献约定

- 在项目根目录开发。Go 1.25+，Vue 3、TypeScript、Vite。先构建 web/dist 再测试 Go，使用 scripts/build.ps1 或 sh scripts/build.sh。
- 改动存储协议时增加脱敏样本与失败测试。保持 Driver 的 Mock、Photo 行为一致，绝不根据文件序号删除。所有 MTP 请求走同一个串行入口。
- 禁止 shell 拼接、重置 USB、解绑 CDC、改动路由器网络。不要默认开启删除、公开监听或读取短信。实机部署必须得到用户明确授权。
- 不提交密码文件、临时数据、工具链和二进制。文档需区分 Mock、构建验证和实机结果。变更 API 时同步 ARCHITECTURE.md 和 HARDWARE.md。
