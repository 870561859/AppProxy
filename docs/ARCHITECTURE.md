# 实现原理与架构

## 1. 设计目标

AppProxyGo 使用户可以保留一个现有 SOCKS5 服务，通过选定进程树控制哪些 Windows 本机 IPv4 TCP 连接由该服务转发。它适合希望关闭全局系统代理、上游 TUN 模式，同时让个别程序使用代理的场景。

Windows 的按进程透明代理需要获取连接归属与底层数据包。WinDivert 提供已签名的内核驱动和用户态 API，Go 实现规则、会话、网络包映射、SOCKS5、统计和 UI。应用运行所需的第三方网络组件只有 WinDivert DLL 与 SYS。

![代码分层](images/architecture.png)

## 2. 源码模块

| 位置 | 职责 |
| --- | --- |
| `cmd/appproxy` | 原生 GUI 入口与 Windows manifest、图标资源 |
| `cmd/appproxyctl` | 命令行参数、进程列表及诊断入口 |
| `internal/ui/app_windows.go` | 窗口消息循环、设置、规则、连接统计与引擎操作 |
| `internal/ui/layout_windows.go` | 四个页面的控件可见性、布局和窗口尺寸适配 |
| `internal/ui/process_view.go` | 全部进程列表和父子树模型、搜索及排序 |
| `internal/ui/process_table_windows.go` | 进程表头、分列绘制、层级和选择状态展示 |
| `internal/ui/dpi_windows.go` | 按显示器 DPI 重建字体和布局 |
| `internal/ui/interaction_windows.go` | 按钮悬停、交互反馈和搜索图标 |
| `internal/ui/rules_windows.go` | 长期规则的运行进程识别与状态展示 |
| `internal/ui/icons_windows.go` | 应用图标缓存及导航图标绘制 |
| `internal/ui/trends.go` | 固定容量趋势数据、每秒采样、按实际时间间隔计算传输速率 |
| `internal/ui/trends_windows.go` | 复用 Win32 GDI 绘制统计卡片的小趋势线 |
| `internal/ui/theme_windows.go` | Win32 控件绘制、主题、统计卡片、状态颜色 |
| `internal/ui/tray_windows.go` | Shell 通知区域、后台驻留、菜单与退出生命周期 |
| `internal/ui/model.go` | JSON 设置保存与恢复 |
| `internal/engine/session_windows.go` | 配置验证、启动、停止、工作协程与统计快照 |
| `internal/engine/engine_windows.go` | Socket 事件、网络包批处理、TCP 重定向和连接处理 |
| `internal/engine/packet.go` | IPv4 TCP 头部解析与原地地址、端口改写 |
| `internal/engine/routes.go` | 原始流与代理流四元组关系、虚拟端口、生命周期 |
| `internal/engine/tlsname.go` | TLS ClientHello 解析，提取可见 SNI |
| `internal/engine/diagnostics_windows.go` | 已建立连接统计、受规则约束的旧连接重连 |
| `internal/process/process_windows.go` | Toolhelp 进程快照、创建时间核验、进程句柄与子孙跟踪 |
| `internal/socks5/socks.go` | SOCKS5 握手、认证、CONNECT 和双向流复制 |
| `internal/windivert/divert_windows.go` | DLL ABI、WinDivert 网络/Socket API、Windows TCP 归属表 |

## 3. 代理会话的启动与停止

GUI 与 CLI 调用 `engine.Start(ctx, Config)`，由 `Session` 持有代理运行资源。启动流程包括配置验证、SOCKS5 鉴权探测、目标进程追踪、创建本机临时 TCP 监听器以及打开 WinDivert Socket 与 Network 句柄。`Session.Stats()` 使用原子计数器提供连接与流量数据。

停止时取消会话的 context，关闭监听器，停止 WinDivert 收发，等待工作协程和流转发结束，然后释放句柄、DLL 和进程追踪资源。WinDivert 的过滤句柄关闭后，后续网络连接回到原有网络路径。WinDivert 驱动按需加载，驱动服务的生命周期由 Windows 和 WinDivert 管理。

![一次 TCP 连接](images/connection-flow.png)

## 4. 进程身份与子进程

1. 通过 `CreateToolhelp32Snapshot`、`Process32FirstW` 和 `Process32NextW` 枚举进程 PID、父 PID 与 EXE 名称。
2. 通过 `QueryFullProcessImageNameW` 取得完整 EXE 路径，进行不区分大小写的路径匹配。
3. PID 规则用 `GetProcessTimes` 核验进程创建时间，并保存进程句柄以降低 PID 复用造成的身份混淆。
4. 从已选进程通过父 PID 拓展子孙进程，周期性刷新。新连接发现未匹配 PID 时重新检查进程树。
5. 保持对已发现的后代的身份追踪，父进程退出时仍可识别存活的子进程。

短命的中间进程可能在两次快照之间启动、退出，这是当前基于快照追踪的边界。

## 5. 数据路径

WinDivert 的 Socket 层可以提供发起连接的 PID，Network 层提供网络包。它们的事件到达顺序可能存在竞争，AppProxyGo 首先记录 Socket 事件中的连接四元组与 PID，在首个 SYN 没有命中事件缓存时查询 Windows `GetExtendedTcpTable`。

对被选中的进程：

1. 原始 TCP 首包的本机地址、端口和远端地址、端口保存在流映射中，并为目标分配虚拟端口。
2. 将出站 TCP 数据包反射成本机入站数据包，重写 TCP 地址与端口，再调用 WinDivert 校验和函数重新计算校验值并回注。
3. 本机 TCP 监听器接受重定向的连接，根据虚拟地址与端口恢复原始目标。代理响应数据通过反向映射重新呈现为原始连接地址。
4. 对外部 TCP 443 可选读取 TLS ClientHello，提取可见 SNI。未能识别时继续使用 IP。SNI 作为 SOCKS5 的域名地址，客户端原始 TLS 字节完整转发，无需解密应用数据。
5. 使用 SOCKS5 `CONNECT` 建立上游流，Go 的协程负责双向数据转发、半关闭处理与原子流量计数。

其他进程的包以原始内容回注。回环与启用局域网直连时的私有地址连接保持原有路径。引擎自身 PID 排除，避免代理循环。

## 6. 性能与资源管理

- WinDivert Network 层使用批量 API `WinDivertRecvEx` 和 `WinDivertSendEx`，每批最多 32 个包，分摊内核和用户态切换的开销。
- 使用每流映射及直接连接缓存，避免对已建立流重复查询进程归属。
- 数据包修改原地进行，缓冲区在网络循环内复用；流转发通过 Go 标准库 TCP 和协程实现。
- 路由表为每流分配虚拟端口，在关闭或超时后回收；保留短期关闭记录处理延迟数据。
- Win32 GUI 使用原生消息循环，托盘隐藏时暂停界面进程树的周期刷新，代理引擎仍独立运行。

目前尚未提供可公开复现的持续吞吐量和延迟基准，实际性能需要结合业务网络进行测量。

## 7. 可用范围与限制

- 本机 IPv4/TCP 新连接。旧连接可以在用户明确确认后执行限定范围的重连。
- UDP/QUIC、IPv6、ICMP 与系统 DNS 服务本身的流量尚未接管。无法获取归属的 TCP 首包继续沿原路径发送，并计入诊断。
- 当本地 DNS 无法返回任何地址、TLS 没有可见 SNI，或应用坚持使用某个特别的 IP 时，域名识别具有使用限制。需要保留原始 IP 语义的场景可关闭 TLS 域名解析。
- WinDivert 当前对全局 IPv4 出站 TCP 包进行批处理。未选流量原样回注，仍存在用户态收发开销；其他 WFP/TUN 产品共存可能影响网络行为。
- SOCKS5 连接建立成功代表代理传输链路建立，应用协议或远端站点的认证结果由实际应用决定。

## 8. 参考

- [WinDivert 官方文档](https://www.reqrypt.org/windivert-doc.html)
- [SOCKS v5 规范（RFC 1928）](https://www.rfc-editor.org/rfc/rfc1928)
- [Microsoft IP Helper TCP 连接表](https://learn.microsoft.com/windows/win32/api/iphlpapi/nf-iphlpapi-getextendedtcptable)
- [Windows 通知区域 API](https://learn.microsoft.com/windows/win32/shell/notification-area)
