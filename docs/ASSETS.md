# 图标和说明图片

## 应用图标

![AppProxy 图标](../assets/app-icon.png)

设计以三节点网络分支为图形元素，采用蓝紫色和薄荷绿，表达从指定应用分流到代理的网络路径。原始透明 PNG 位于 `assets/app-icon.png`，转成多分辨率 ICO 并嵌入应用 EXE。

生成方式为内置 imagegen 工具，提示词如下：

> Use case: logo-brand. Create a polished original Windows app icon for AppProxy, an open-source process-aware network proxy utility. Square 1:1 composition on genuinely transparent background. A single compact rounded-square indigo/blue tile, with a simple white three-node branching network mark: one node at left, two on right, one connecting route in fresh mint/teal. Strong geometric silhouette, flat vector-like treatment with restrained depth, generous clear spacing, elegant modern desktop-tool identity. Make it legible at 16×16 and 32×32 pixels. No text, letters, numbers, wordmark, shadows outside the tile, photorealism, extra elements, or watermark.

`tools/iconpack` 用 Go 图像标准库进行尺寸转换及 ICO 封装，并从三节点图形生成灰、橙、绿、红托盘状态图标。所有托盘图标由 Go `embed` 直接嵌入。

## 说明图片

以下 PNG 均由 `scripts/render-diagrams.ps1` 根据实际实现绘制，便于维护时更新。

- `images/traffic-routing.png` — 指定应用与其他应用的网络路径。
- `images/architecture.png` — GUI、CLI、引擎、进程追踪、协议和驱动接口。
- `images/connection-flow.png` — 从 connect/SYN 到本机监听、SOCKS5 和反向映射。
- `images/tray-lifecycle.png` — 窗口隐藏、托盘颜色、恢复与退出。
