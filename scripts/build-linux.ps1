#requires -Version 7.0
<#
.SYNOPSIS
    交叉编译打包 xpilot 的 Linux 版本，输出可执行文件与发行压缩包。

.DESCRIPTION
    用法:
        pwsh -File scripts/build-linux.ps1                    # 默认构建 amd64 + arm64
        pwsh -File scripts/build-linux.ps1 -Arch amd64        # 只构建一个架构
        pwsh -File scripts/build-linux.ps1 -Clean             # 先清掉输出目录里的旧产物
        pwsh -File scripts/build-linux.ps1 -OutputDir dist    # 自定义输出目录（默认 build\dist）
        pwsh -File scripts/build-linux.ps1 -DryRun            # 只打印要做什么，不实际执行

    产物（输出目录下）:
        xpilot-linux-amd64              裸 ELF，直接 scp 到服务器就能跑
        xpilot-linux-arm64
        xpilot-linux-amd64.tar.gz       发行包：xpilot（0755）+ README.txt
        xpilot-linux-arm64.tar.gz
        SHA256SUMS                      上面这些文件的 SHA256 校验和

    说明:
        - 纯 Go 交叉编译，不需要 Docker / WSL / Linux 机器
        - CGO_ENABLED=0：静态链接，不依赖目标机的 glibc 版本
        - 不加 -H=windowsgui：那是 PE 的 GUI 子系统标记，对 ELF 没有意义
        - tar 包的权限位由 tools/mktar 写入：Windows 自带的 tar 打包不带可执行位，
          传到 Linux 上还得手动 chmod +x
        - -Clean 只删本脚本自己产出的那几个文件（xpilot-linux-* 与 SHA256SUMS），
          不会整目录递归清空，避免误删你自己放在输出目录里的东西
#>

[CmdletBinding()]
param(
    [ValidateSet('amd64', 'arm64', 'all')]
    [string]$Arch = 'all',
    [switch]$Clean,
    [string]$OutputDir = "build\dist",
    [switch]$DryRun
)

$ErrorActionPreference = 'Stop'

# 2026-12-19：用户要求去掉 server 入口，xpilot 现在只保留 Wails v3 桌面版；
# 本脚本（Linux 无 GUI 构建）已停用，保留文件仅为历史参考。
throw "server 版已移除：请使用 scripts/build-local.ps1 构建 Windows 桌面版。"

$root = Split-Path $PSScriptRoot -Parent

function Write-Step($t) { Write-Host "`n==> $t" -ForegroundColor Cyan }
function Write-Ok($t)   { Write-Host $t -ForegroundColor Green }
function Write-Warn($t) { Write-Host $t -ForegroundColor Yellow }

function Require-Command($cmd) {
    if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) {
        throw "未找到命令: $cmd，请先安装并加入 PATH"
    }
}

# --- go 环境还原 ------------------------------------------------------------
# 交叉编译要临时改 GOOS/GOARCH/CGO_ENABLED，用完必须还原：
# 否则同一个 PowerShell 会话里后续所有 go 命令都会继续去构建 Linux 目标。
$envBackup = @{}
foreach ($k in @('GOOS', 'GOARCH', 'CGO_ENABLED')) {
    $envBackup[$k] = [Environment]::GetEnvironmentVariable($k, 'Process')
}
function Restore-GoEnv {
    foreach ($k in $envBackup.Keys) {
        [Environment]::SetEnvironmentVariable($k, $envBackup[$k], 'Process')
    }
}

# --- 产物校验 ---------------------------------------------------------------
# 检查产物确实是目标架构的 ELF：魔数 0x7F 'E' 'L' 'F'，
# 再看 e_machine（ELF 头偏移 18，小端）是不是该架构的机器类型。
# 这一步能挡住"GOARCH 没生效"这种最常见的交叉编译翻车。
function Assert-ELF([string]$path, [string]$arch) {
    $expected = @{ 'amd64' = 0x3E; 'arm64' = 0xB7 }[$arch]  # EM_X86_64 / EM_AARCH64
    $fs = [System.IO.File]::OpenRead($path)
    try {
        $hdr = New-Object byte[] 20
        if ($fs.Read($hdr, 0, 20) -lt 20) { throw "文件太短，不是有效的 ELF: $path" }
    } finally {
        $fs.Close()
    }
    if ($hdr[0] -ne 0x7F -or $hdr[1] -ne 0x45 -or $hdr[2] -ne 0x4C -or $hdr[3] -ne 0x46) {
        throw "产物不是 ELF 文件（魔数不对）: $path"
    }
    $machine = [BitConverter]::ToUInt16($hdr, 18)
    if ($machine -ne $expected) {
        throw "产物架构不对: e_machine=$machine，应为 $expected（$arch）: $path"
    }
}

# --- preflight --------------------------------------------------------------
Write-Step "检查构建环境"
$knownToolDirs = @(
    "D:\application\golang\go\bin",
    "$env:USERPROFILE\go\bin",
    "$env:LOCALAPPDATA\Programs\Go\bin"
) | Where-Object { $_ -and (Test-Path -LiteralPath $_) }

$pathEntries = @($env:Path -split ';' | Where-Object { $_ } | ForEach-Object { $_.TrimEnd('\') })
$added = @()
foreach ($d in $knownToolDirs) {
    $norm = $d.TrimEnd('\')
    if ($pathEntries -notcontains $norm) {
        $env:Path = "$d;$env:Path"
        $added += $d
    }
}
if ($added.Count -gt 0) {
    Write-Warn "已自动追加 PATH: $($added -join '; ')"
}

Require-Command go
Write-Host "  $(& go version)"

$archs = if ($Arch -eq 'all') { @('amd64', 'arm64') } else { @($Arch) }
Write-Host "目标架构: $($archs -join ', ')"

# --- 输出目录 ---------------------------------------------------------------
$outDir = if ([System.IO.Path]::IsPathRooted($OutputDir)) { $OutputDir } else { Join-Path $root $OutputDir }

if ($Clean) {
    Write-Step "清理旧产物: $outDir"
    if (-not $DryRun -and (Test-Path -LiteralPath $outDir)) {
        # 只删本脚本产出的文件，不整目录清空
        Get-ChildItem -LiteralPath $outDir -File -ErrorAction SilentlyContinue |
            Where-Object { $_.Name -like 'xpilot-linux-*' -or $_.Name -eq 'SHA256SUMS' } |
            ForEach-Object { Remove-Item -LiteralPath $_.FullName -Force }
    }
}

if (-not (Test-Path -LiteralPath $outDir)) {
    if ($DryRun) {
        Write-Host "  (DRYRUN) 创建目录: $outDir"
    } else {
        New-Item -ItemType Directory -Path $outDir -Force | Out-Null
    }
}
Write-Host "输出目录: $outDir"

# --- 交叉编译 ---------------------------------------------------------------
# 用脚本专属临时 GOCACHE，绕开宿主机 GOCACHE 里可能残留的版本不匹配问题
$scriptCache = Join-Path $env:TEMP "go-build-xpilot-linux"
if (-not $DryRun) {
    if (Test-Path -LiteralPath $scriptCache) {
        Remove-Item -LiteralPath $scriptCache -Recurse -Force -ErrorAction SilentlyContinue
    }
    New-Item -ItemType Directory -Path $scriptCache -Force | Out-Null
    $env:GOCACHE = $scriptCache
    Write-Host "  临时 GOCACHE: $scriptCache"
}

foreach ($a in $archs) {
    Write-Step "交叉编译 linux/$a"
    $binName = "xpilot-linux-$a"
    $binPath = Join-Path $outDir $binName
# 注意：
    #   - 不能加 -H=windowsgui，那是 PE 的 GUI 子系统标记，对 ELF 无意义；
    #   - 必须加 -tags server：排除 Wails v3 桌面运行时（WebView2/GTK），
    #     服务器与容器里没有 GUI 依赖也能跑。
    $ldflags = "-s -w"

    if ($DryRun) {
        Write-Host "  (DRYRUN) GOOS=linux GOARCH=$a CGO_ENABLED=0 go build -tags server -trimpath -ldflags '$ldflags' -o '$binPath' ."
        continue
    }

    $env:GOOS = 'linux'
    $env:GOARCH = $a
    $env:CGO_ENABLED = '0'
    Push-Location $root
    try {
        & go build -tags server -trimpath -ldflags $ldflags -o $binPath .
        if ($LASTEXITCODE -ne 0) { throw "go build (linux/$a) 失败 (exit=$LASTEXITCODE)" }
    } finally {
        Pop-Location
    }

    Assert-ELF $binPath $a
    $sizeMB = [math]::Round((Get-Item -LiteralPath $binPath).Length / 1MB, 2)
    Write-Ok "  ✓ $binName  ($sizeMB MB, ELF 与架构校验通过)"
}

# 打包 tar.gz 用的是宿主平台编译出来的 mktar，必须先把 GOOS/GOARCH 还原
Restore-GoEnv

# --- 打包发行包 -------------------------------------------------------------
# tar 包里放两个文件：xpilot（0755，可执行）与 README.txt（0644，部署说明）。
$stageRoot = Join-Path $env:TEMP ("xpilot-pkg-" + [guid]::NewGuid().ToString('N'))
$readmeSrc = Join-Path $PSScriptRoot 'README-linux.txt'
$diagSrc = Join-Path $PSScriptRoot 'diagnose-linux.sh'

foreach ($a in $archs) {
    $binName = "xpilot-linux-$a"
    $binPath = Join-Path $outDir $binName
    if ($DryRun) { continue }
    if (-not (Test-Path -LiteralPath $binPath)) { continue }

    Write-Step "打包 $binName.tar.gz"
    $stage = Join-Path $stageRoot $a
    New-Item -ItemType Directory -Path $stage -Force | Out-Null
    Copy-Item -LiteralPath $binPath -Destination (Join-Path $stage 'xpilot') -Force
    Copy-Item -LiteralPath $readmeSrc -Destination (Join-Path $stage 'README.txt') -Force
    # 外网访问诊断脚本：服务器上跑一下就知道卡在哪一环
    Copy-Item -LiteralPath $diagSrc -Destination (Join-Path $stage 'diagnose.sh') -Force

    $archive = Join-Path $outDir "$binName.tar.gz"
    Push-Location $root
    try {
        & go run ./tools/mktar -out $archive -dir $stage -prefix $binName -exec xpilot
        if ($LASTEXITCODE -ne 0) { throw "mktar 打包失败 (exit=$LASTEXITCODE)" }
    } finally {
        Pop-Location
    }

    # 读回归档，确认可执行位真的写进去了（bsdtar 能读 archive/tar 写的包）
    if (Get-Command tar -ErrorAction SilentlyContinue) {
        $listing = (& tar -tvf $archive) -join "`n"
        if ($listing -notmatch '(?m)-rwxr-xr-x.*xpilot$') {
            throw "归档里 xpilot 没有可执行权限位（0755）: $archive"
        }
        Write-Ok "  ✓ 归档内 xpilot 权限位 0755 校验通过"
    }
    Write-Ok "  ✓ $binName.tar.gz  ($([math]::Round((Get-Item -LiteralPath $archive).Length / 1MB, 2)) MB)"
}

if (-not $DryRun -and (Test-Path -LiteralPath $stageRoot)) {
    Remove-Item -LiteralPath $stageRoot -Recurse -Force -ErrorAction SilentlyContinue
}

# --- 校验和 -----------------------------------------------------------------
if (-not $DryRun) {
    Write-Step "生成 SHA256SUMS"
    $lines = @()
    Get-ChildItem -LiteralPath $outDir -File |
        Where-Object { $_.Name -ne 'SHA256SUMS' } |
        Sort-Object Name |
        ForEach-Object {
            $h = (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLower()
            $lines += "$h  $($_.Name)"
        }
    $sumFile = Join-Path $outDir 'SHA256SUMS'
    [System.IO.File]::WriteAllLines($sumFile, $lines, (New-Object System.Text.UTF8Encoding($false)))
    Write-Ok "  ✓ $sumFile"
}

# --- summary ----------------------------------------------------------------
Write-Step "打包完成"
if (Test-Path -LiteralPath $outDir) {
    Get-ChildItem -LiteralPath $outDir -File | Sort-Object Name |
        Select-Object Name, @{n='Size(MB)';e={[math]::Round($_.Length/1MB,2)}} |
        Format-Table -AutoSize | Out-String | Write-Host
}
Write-Host "产物目录: $outDir" -ForegroundColor Green
Write-Host "部署说明: $readmeSrc" -ForegroundColor Green

Write-Step "下一步"
Write-Host "  传到 Linux 机器并解压:"
Write-Host "    scp $outDir\xpilot-linux-amd64.tar.gz user@host:/tmp/"
Write-Host "    ssh user@host 'tar xzf /tmp/xpilot-linux-amd64.tar.gz -C /opt && /opt/xpilot-linux-amd64/xpilot'"
Write-Host "  详细用法（端口、数据目录、systemd 自启、服务器接入方式）见包内 README.txt"
