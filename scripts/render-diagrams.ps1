# Creates the documentation's editable-by-code implementation diagrams.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$root = Split-Path -Parent $PSScriptRoot
$output = Join-Path $root 'docs\images'
New-Item -ItemType Directory -Path $output -Force | Out-Null

function Colour([string]$hex) { [Drawing.ColorTranslator]::FromHtml($hex) }
$palette = @{
    bg='#F3F6FB'; card='#FFFFFF'; navy='#162138'; text='#263751'; muted='#62738B'
    line='#DCE5F1'; blue='#3758DC'; teal='#16A38B'; green='#109362'; amber='#BD7917'; red='#BF3F4B'
}

function Text($g, [string]$text, [float]$x, [float]$y, [float]$w, [float]$h, [int]$size, [string]$fill, [bool]$bold=$false, [string]$align='Near') {
    $style=if($bold){[Drawing.FontStyle]::Bold}else{[Drawing.FontStyle]::Regular}
    $font=[Drawing.Font]::new('Microsoft YaHei UI',$size,$style,[Drawing.GraphicsUnit]::Pixel)
    $brush=[Drawing.SolidBrush]::new((Colour $fill));$format=[Drawing.StringFormat]::new()
    $format.Alignment=[Drawing.StringAlignment]::$align;$format.LineAlignment=[Drawing.StringAlignment]::Near
    try{$g.DrawString($text,$font,$brush,[Drawing.RectangleF]::new($x,$y,$w,$h),$format)}finally{$font.Dispose();$brush.Dispose();$format.Dispose()}
}
function Card($g,[float]$x,[float]$y,[float]$w,[float]$h,[string]$fill=$palette.card,[string]$stroke=$palette.line,[int]$radius=24){
    $path=[Drawing.Drawing2D.GraphicsPath]::new();$diam=$radius*2
    $path.AddArc($x,$y,$diam,$diam,180,90);$path.AddArc($x+$w-$diam,$y,$diam,$diam,270,90)
    $path.AddArc($x+$w-$diam,$y+$h-$diam,$diam,$diam,0,90);$path.AddArc($x,$y+$h-$diam,$diam,$diam,90,90);$path.CloseFigure()
    $brush=[Drawing.SolidBrush]::new((Colour $fill));$pen=[Drawing.Pen]::new((Colour $stroke),2)
    try{$g.FillPath($brush,$path);$g.DrawPath($pen,$path)}finally{$brush.Dispose();$pen.Dispose();$path.Dispose()}
}
function Arrow($g,[float]$x1,[float]$y1,[float]$x2,[float]$y2,[string]$stroke=$palette.blue,[float]$width=4){
    $pen=[Drawing.Pen]::new((Colour $stroke),$width);$cap=[Drawing.Drawing2D.AdjustableArrowCap]::new(5,6,$true);$pen.CustomEndCap=$cap
    try{$g.DrawLine($pen,$x1,$y1,$x2,$y2)}finally{$pen.Dispose();$cap.Dispose()}
}
function Line($g,[float]$x1,[float]$y1,[float]$x2,[float]$y2,[string]$stroke=$palette.blue,[float]$width=4){
    $pen=[Drawing.Pen]::new((Colour $stroke),$width);try{$g.DrawLine($pen,$x1,$y1,$x2,$y2)}finally{$pen.Dispose()}
}
function Diagram([string]$name,[string]$title,[string]$subtitle,[int]$height,[scriptblock]$render){
    $bitmap=[Drawing.Bitmap]::new(1440,$height,[Drawing.Imaging.PixelFormat]::Format32bppArgb)
    $g=[Drawing.Graphics]::FromImage($bitmap);$g.SmoothingMode=[Drawing.Drawing2D.SmoothingMode]::AntiAlias;$g.TextRenderingHint=[Drawing.Text.TextRenderingHint]::AntiAliasGridFit
    try{
        $g.Clear((Colour $palette.bg));Text $g $title 60 42 1320 58 43 $palette.navy $true;Text $g $subtitle 62 112 1310 64 23 $palette.muted
        & $render $g
        $bitmap.Save((Join-Path $output $name),[Drawing.Imaging.ImageFormat]::Png)
    }finally{$g.Dispose();$bitmap.Dispose()}
}
function Box($g,$x,$y,$w,$h,$title,$body,$accent=$palette.blue){
    Card $g $x $y $w $h;Text $g $title ($x+24) ($y+22) ($w-48) 40 26 $accent $true
    Text $g $body ($x+24) ($y+72) ($w-48) ($h-80) 21 $palette.text
}

Diagram 'traffic-routing.png' '只让指定进程走代理' '系统代理与上游 TUN 可以关闭，本地 SOCKS5 服务继续监听。' 760 {
    param($g)
    Box $g 60 205 280 180 '已选进程树' "主程序`n子进程及孙进程"
    Box $g 415 205 285 180 'AppProxy' "PID / EXE 规则`n重定向新建 TCP"
    Box $g 775 205 275 180 'SOCKS5 服务' "127.0.0.1:7890`n上游规则及节点" $palette.teal
    Box $g 1125 205 255 180 '网络服务' "目标站点`n代理出口" $palette.green
    Arrow $g 340 292 411 292;Arrow $g 700 292 771 292;Arrow $g 1050 292 1121 292
    Text $g '代理流量' 63 177 300 25 19 $palette.blue $true
    Box $g 60 465 280 165 '其他进程' "浏览器、IM、办公软件`n原有网络路径" $palette.muted
    Box $g 415 465 285 165 'AppProxy' "未命中规则`n数据包原样回注" $palette.muted
    Box $g 1125 465 255 165 '网络服务' "继续原有路径" $palette.muted
    Arrow $g 340 546 411 546 $palette.muted;Arrow $g 700 546 1121 546 $palette.muted
    Text $g '直连流量' 63 437 300 26 19 $palette.muted $true
    Text $g '服务范围：本机 IPv4/TCP 新连接。上游代理规则最终决定实际出口。' 62 686 1310 38 22 $palette.muted
}

Diagram 'architecture.png' '分层架构' 'UI 与 CLI 使用同一 Go 代理内核，网络驱动负责捕获与回注。' 885 {
    param($g)
    Box $g 254 179 405 116 'Win32 GUI' '窗口、规则、托盘与统计'
    Box $g 781 179 405 116 'CLI' '无窗口命令行入口'
    Arrow $g 457 295 457 341;Arrow $g 983 295 983 341
    Card $g 254 345 932 118 $palette.navy $palette.navy
    Text $g 'engine.Session' 283 368 860 45 30 '#FFFFFF' $true
    Text $g '生命周期 · 配置验证 · 代理会话 · 连接统计' 283 412 860 35 22 '#CDD8ED'
    $cw=307;$xs=@(60,398,736,1074)
    $names=@('process','engine/routes','socks5 + tlsname','windivert')
    $desc=@("PID、EXE、进程句柄`n子孙进程追踪", "流四元组、虚拟端口`n双向地址映射", "握手、域名识别`n双向流转发", "Socket 事件、批量`n收包与回注")
    Line $g 720 463 720 504 $palette.blue 3;Line $g 213.5 504 1227.5 504 $palette.blue 3
    for($i=0;$i -lt 4;$i++){
        $cx=$xs[$i]+$cw/2;Arrow $g $cx 504 $cx 540 $palette.blue 3
        Box $g $xs[$i] 544 $cw 158 $names[$i] $desc[$i]
    }
    Arrow $g 1227.5 702 1227.5 748 $palette.blue 3
    Card $g 499 752 882 83 '#E8ECF9' '#CCD7F4'
    Text $g 'WinDivert64.sys  →  Windows 网络栈' 529 777 835 54 25 $palette.blue $true
}

Diagram 'connection-flow.png' '一次 TCP 连接如何被代理' 'WinDivert 提供进程事件和数据包接口，应用层代理协议由 Go 实现。' 800 {
    param($g)
    $boxes=@(
        @(60,190,'应用发起连接',"socket connect`n捕获 PID 与目的四元组"),
        @(520,190,'匹配进程规则',"判断 EXE / PID`n跟踪已选子孙进程"),
        @(980,190,'改写首个 SYN',"记录原始目的地址`n映射到本机临时监听端口"),
        @(980,480,'接受本机流',"按虚拟四元组找到`n原始目的 IP / 端口"),
        @(520,480,'连接 SOCKS5',"可见 TLS SNI 可选`n上游完成 CONNECT"),
        @(60,480,'双向流转发',"保持原始加密数据`n上传、下载与连接统计")
    )
    foreach($box in $boxes){Box $g $box[0] $box[1] 400 180 $box[2] $box[3]}
    Arrow $g 460 280 516 280;Arrow $g 920 280 976 280;Arrow $g 1180 370 1180 476
    Arrow $g 980 570 924 570;Arrow $g 520 570 464 570
    Text $g '未选进程的包原样回注。收包与回注使用 WinDivert 批处理，每批最多 32 个包。' 60 715 1320 52 23 $palette.muted
}

Diagram 'tray-lifecycle.png' '托盘与代理状态' '点击窗口关闭按钮只隐藏界面，托盘菜单提供启动、停止和真正退出。' 730 {
    param($g)
    $names=@('已停止','启动中 / 停止中','代理运行中','启动或运行失败');$colors=@('#64748B',$palette.amber,$palette.green,$palette.red)
    for($i=0;$i -lt 4;$i++){
        $x=60+$i*335
        Card $g $x 205 315 135
        Card $g ($x+28) 234 54 54 $colors[$i] $colors[$i] 14
        Text $g $names[$i] ($x+100) 246 195 70 23 $palette.text $true
    }
    Box $g 60 435 360 155 '关闭窗口' "隐藏到系统托盘`n代理会话继续运行"
    Box $g 540 435 360 155 '恢复窗口' "点击托盘图标`n查看状态与连接日志"
    Box $g 1020 435 360 155 '退出 AppProxy' "停止代理、关闭句柄`n移除系统托盘图标" $palette.red
    Arrow $g 420 511 536 511;Arrow $g 900 511 1016 511
    Text $g '运行状态为绿色；停止为灰色；过渡状态为橙色；失败为红色。' 62 650 1320 42 22 $palette.muted
}
