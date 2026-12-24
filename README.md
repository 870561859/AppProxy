<p align="center"><img src="assets/app-icon.png" width="108" alt="AppProxy"></p>

# AppProxy — Windows 进程代理

**Windows 进程级网络代理 · Go 原生实现 · v0.5.1**

简体中文 · [English](README.en.md)

[**Gitee 下载（国内）**](https://gitee.com/mrxieen/app-proxy/releases/tag/v0.5.1) · [**GitHub 下载**](https://github.com/870561859/AppProxy/releases/download/v0.5.1/AppProxyGo-0.5.1-x64.zip) · [使用帮助](docs/USER_GUIDE.md) · [更新记录](CHANGELOG.md) · [所有版本](https://github.com/870561859/AppProxy/releases)

AppProxy 是通用的 Windows 进程代理工具，可按需为指定程序配置代理，例如 Antigravity（反重力）、ChatGPT、Codex、VS Code、浏览器及其他桌面应用。如果应用无法顺利使用系统代理，或者你希望关闭系统代理和全局 TUN，可以通过 AppProxy 按进程选择需要代理的应用。

![AppProxy v0.5.1 实际运行界面：ChatGPT 与 VS Code 的长期规则、应用图标及实时流量趋势](docs/images/app-screenshot.png)

*用户提供的 v0.5.1 实际运行截图：ChatGPT.exe 和 Code.exe 使用长期规则，自动包含子进程；首页展示连接数、累计流量和速率趋势。*

保留本地 SOCKS5 服务，关闭 Windows 系统代理及上游 TUN，再添加需要代理的进程或 EXE。被选中的主进程及子孙进程使用指定代理，其他进程沿原有网络路径通信。

AppProxyGo 采用 Go 原生 Win32 界面和自行实现的用户态代理内核，借助已签名的 WinDivert 驱动捕获及重定向网络连接。GUI、CLI 和引擎共用同一套进程规则与转发逻辑。

![进程级分流示意](docs/images/traffic-routing.png)

## 解决的代理问题

- 按需为指定程序启用代理，适用于 Antigravity（反重力）、ChatGPT、Codex、浏览器等多种应用场景。
- 接管选中应用发出的 IPv4 TCP 新连接，减少应用因代理配置方式不同而产生的联网问题。
- 自动跟随 Electron、桌面 AI 工具及 IDE 创建的子进程和孙进程。
- 在关闭全局 TUN 时保留局域网业务、远程开发及其他应用的原有网络路径。
- 通过 TLS 域名识别将可见的服务器域名交给上游 SOCKS5 解析，缓解本地 DNS 地址异常或域名分流问题。

## 快速使用

适用于 **Windows 10/11 x64**，完整解压即可运行。AppProxy 需要你已有的 SOCKS5 服务；不提供代理节点。纯 HTTP 代理端口不适用，Clash 等客户端需使用 SOCKS5 或混合端口。

1. 确认已有 SOCKS5 服务，例如 Clash 的混合端口 `127.0.0.1:7890`，保持其监听。
2. 解压 Windows x64 发行包，打开 `AppProxyGo.exe`。启动代理需要管理员权限。
3. 在「应用代理」点击「从进程添加」，搜索名称或 PID，点击「添加应用」（默认保存为长期规则）；也可以点击「选择程序」直接添加 EXE 文件。
4. 在「代理设置」填写 SOCKS5 地址，点击右上角「启动代理」。首页显示连接与流量统计，「连接记录」可查看日志。关闭窗口可以隐藏至系统托盘，绿色托盘图标表示代理正在运行。
5. 通过托盘菜单停止代理或真正退出程序。

第一次使用？查看 [ChatGPT / VS Code 完整入门示例](docs/QUICK_START.md)。

进程列表默认显示进程树，可切换「全部」平铺视图。默认按 EXE 完整路径保存长期规则，应用重启、PID 改变后自动匹配。若只想代理当前进程，在「运行进程」勾选「仅本次进程（临时）」后添加。

## 核心能力

- 首页保留当前统计数字，并展示进程数、活动连接及上传 / 下载速率的小趋势线；每秒采样、最多保存 60 个点，无新增第三方运行依赖。
- 浅色原生界面，分为应用代理、运行进程、代理设置、连接记录四个页面，首页集中展示应用规则和流量统计。
- 支持完整 EXE 路径或 PID 规则，自动识别父子进程关系与匹配的子孙进程。
- IPv4/TCP 新连接透明代理，支持任意 TCP 端口、SOCKS5 免密或用户名密码认证。
- TLS 域名解析可将 443 端口连接的可见 SNI 交给 SOCKS5 上游解析，适用于本地 DNS 地址异常或按域名分流的场景。
- 批量收发网络包，实时统计活动连接与上传下载数据；提供代理握手、规则诊断与旧连接重连。
- 原生托盘驻留，停止灰色、过渡橙色、运行绿色、失败红色。

当前范围为本机 IPv4/TCP。UDP、QUIC、IPv6、独立系统 DNS 请求与启动前已建立的 TCP 连接具有现阶段限制，详见用户帮助和架构说明。

## 文档

| 文档 | 内容 |
| --- | --- |
| [入门示例](docs/QUICK_START.md) | 从下载、配置上游到添加长期规则，附常见问题 |
| [用户帮助](docs/USER_GUIDE.md) | 安装、规则、关闭系统代理与 TUN、托盘和诊断 |
| [代码原理与架构](docs/ARCHITECTURE.md) | 分层模块、进程追踪、连接重定向、SOCKS5、性能和限制 |
| [构建与测试](docs/BUILD_AND_TEST.md) | 从源码构建、离线依赖、回归测试、真实网络测试 |
| [视觉资产](docs/ASSETS.md) | 应用图标、托盘图标、架构图片及生成方式 |

![AppProxyGo 代码分层](docs/images/architecture.png)

## 源码结构

```text
AppProxyGo/
├── cmd/
│   ├── appproxy/        Windows GUI 入口、manifest 和 PE 资源
│   └── appproxyctl/     命令行入口
├── internal/
│   ├── ui/             原生控件、主题、进程视图、配置与托盘
│   ├── engine/         代理会话、数据包映射、转发与诊断
│   ├── process/        Windows 进程枚举及进程树追踪
│   ├── socks5/         SOCKS5 握手与流转发
│   └── windivert/      驱动 API 与连接归属查询
├── assets/            图标设计源文件
├── tools/iconpack/    标准库 ICO 打包工具
├── scripts/           构建、资源生成、说明图生成
├── docs/              用户及开发文档、原理图片
├── vendor/            已固定版本的 WinDivert 压缩包（离线构建）
├── go.mod
└── LICENSE
```

## 构建

适用 Windows 10/11 x64，Go 1.24 或更高版本。在项目目录执行 `.\scripts\build.ps1`。构建脚本自动获取并校验官方 WinDivert 组件。若已准备好 `vendor` 中的两个归档，可添加 `-Offline` 进行离线构建。输出位于 `dist`。

## 反馈与参与

遇到问题可提交 [GitHub Issue](https://github.com/870561859/AppProxy/issues/new/choose) 或 [Gitee Issue](https://gitee.com/mrxieen/app-proxy/issues)。请说明版本、Windows 版本、目标程序、操作步骤与错误提示，日志中请隐去敏感信息。

欢迎提交使用反馈、文档和代码改进，详见 [贡献指南](CONTRIBUTING.md)。仓库内提供 Windows 自动测试与构建工作流。

## 许可证

自有源码及项目视觉资产采用 [MIT 许可证](LICENSE)。WinDivert 2.2.2 采用上游 LGPL v3 许可选项，发行包随附其许可证和对应源码。详情见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

## ⭐ 支持一下

如果 AppProxy 帮你解决了代理或联网问题，欢迎给项目点个小星星（Star）！你的支持是我继续维护和完善项目的动力，感谢！

[前往 GitHub 点亮 Star](https://github.com/870561859/AppProxy)
