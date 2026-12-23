# 构建、测试与开源发布

## 环境

- Windows 10/11 x64。
- Go 1.24 或更高版本。
- WinDivert 2.2.2 官方 x64 归档与对应源码归档（`vendor` 中）。

项目 Go 运行代码使用标准库。正常构建可直接使用随源码提供的生成资源 `cmd/appproxy/resources_windows_amd64.syso`，无需安装 C/C++、Electron 或 .NET 开发环境。

## 构建发布包

```powershell
.\scripts\build.ps1 -Offline
```

如构建环境没有提供 `vendor` 中的 ZIP，使用 `scripts\build.ps1` 在线下载并验证 SHA-256。产物包括原生窗口 `AppProxyGo.exe`、命令行工具 `AppProxyCtl.exe`、WinDivert DLL 与 SYS、许可证、WinDivert 对应源码与帮助文档。

## 测试

```powershell
go test ./...
go vet -unsafeptr=false ./...
```

Win32 同步窗口消息的 `LPARAM` 在 ABI 规定的消息中转换为结构体指针，关闭 `unsafeptr` 这一特定 vet 诊断以保留其它检查。

驱动集成测试需管理员权限，默认跳过。指定环境变量后执行：

```powershell
$env:APPPROXY_DRIVER_TEST = '1'
go test -count=1 -run '^(TestDriverChildProxy|TestCloseControlledTCP)$' -v -timeout 60s ./internal/engine
```

真实 SOCKS5/TLS 诊断使用独立测试子进程，无需登录目标网站。下面的示例要求可访问的 SOCKS5 上游，目标 IPv4 需要由你自己的网络环境查询后填入。透明测试的过滤器仅匹配指定测试地址和临时端口。

```powershell
$env:APPPROXY_REAL_PROXY = '127.0.0.1:7890'
$env:APPPROXY_REAL_HOST = 'example.com'
$env:APPPROXY_REAL_TARGET = '<测试站点的IPv4>:443'
$env:APPPROXY_REAL_TLS = '1'
$env:APPPROXY_REAL_SNI = '1'
go test -count=1 -run '^(TestDirectSOCKSTLS|TestActualSOCKSProxy)$' -v -timeout 70s ./internal/engine
```

主要回归覆盖范围：

- 进程树、父进程退出及晚发现的子进程、进程列表搜索、循环父关系处理。
- SOCKS5 握手、原始 TCP 数据转发、双向地址映射、TLS ClientHello 完整和分段解析。
- 真实 WinDivert 选中子进程数据转发、仅对测试 TCP 连接执行重连。
- 真实 SOCKS5 代理域名连接和 HTTPS 请求。

## 资源生成

`scripts/update-resources.ps1` 使用 `tools/iconpack` 生成多尺寸 ICO，然后通过固定版本的 `rsrc` 构建工具生成 PE 资源对象。此步骤仅在修改图标或 manifest 时需要。

`scripts/render-diagrams.ps1` 使用 Windows System.Drawing 生成文档的四张 PNG 原理图。

## 开源交付

项目源代码和自有图标采用 MIT 许可证，WinDivert 组件保持其 LGPL v3 许可选项。发布前保留 `LICENSE`、`THIRD_PARTY_NOTICES.md`、WinDivert 的原始许可证和对应版本完整源码。二进制和源码归档校验值位于构建脚本及第三方说明。源码目录仅包含项目内容、构建资源与文档。
