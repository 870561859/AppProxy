# 第三方组件

AppProxyGo 自有源码使用 MIT 许可证。唯一的运行时第三方组件是 [WinDivert 2.2.2](https://github.com/basil00/WinDivert/releases/tag/v2.2.2)，采用其 LGPL v3 许可选项。

WinDivert 通过独立 DLL 动态加载，`WinDivert.dll` 和 `WinDivert64.sys` 均使用官方 x64 文件。使用者可以替换兼容版本，驱动仍需满足 Windows 签名要求。发行包附带上游完整许可证及对应版本的源码 ZIP。

| 文件 | 官方 SHA-256 |
| --- | --- |
| WinDivert-2.2.2-A.zip | `63CB41763BB4B20F600B6DE04E991A9C2BE73279E317D4D82F237B150C5F3F15` |
| WinDivert-source-v2.2.2.zip | `65EC79C9E6AFA99F648A3F4D1F6DB794640B40D0B65BD438770EA503EE14ECB7` |

Windows、Win32 API 和 Go 标准库提供操作系统及语言运行能力，无额外 Go 模块依赖。

构建时使用 [rsrc v0.10.2](https://github.com/akavel/rsrc)（MIT）生成 Windows PE 图标和 manifest 资源。其生成的项目资源随源码提供，不增加运行时依赖。
