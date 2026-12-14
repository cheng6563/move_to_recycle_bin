param([string]$ManifestTool)

$ErrorActionPreference = 'Stop'
if (-not $ManifestTool) {
    $command = Get-Command mt.exe -ErrorAction SilentlyContinue
    if ($command) {
        $ManifestTool = $command.Source
    } else {
        $kits = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits/10/bin'
        $ManifestTool = Get-ChildItem -LiteralPath $kits -Directory |
            Where-Object { $_.Name -match '^\d+\.\d+\.\d+\.\d+$' } |
            Sort-Object { [version]$_.Name } -Descending |
            ForEach-Object { Join-Path $_.FullName 'x64/mt.exe' } |
            Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } |
            Select-Object -First 1
    }
}
if (-not $ManifestTool) {
    throw '需要 Windows SDK 的 mt.exe 来嵌入 UAC 清单。'
}

$previous = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location $PSScriptRoot
try {
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    go build -trimpath -o rm_win.exe .
    if ($LASTEXITCODE -ne 0) { throw '构建 Windows 回收程序失败。' }
    go build -trimpath -o recycle_mcp.exe ./cmd/recycle_mcp
    if ($LASTEXITCODE -ne 0) { throw '构建 Windows MCP 失败。' }
    foreach ($program in @('rm_win', 'recycle_mcp')) {
        & $ManifestTool -nologo -manifest "$program.manifest" "-outputresource:$program.exe;#1"
        if ($LASTEXITCODE -ne 0) { throw "嵌入 $program UAC 清单失败。" }
    }

    $env:GOOS = 'linux'
    foreach ($arch in @('amd64', 'arm64')) {
        $env:GOARCH = $arch
        go build -trimpath -o "recycle_mcp_linux_$arch" ./cmd/recycle_mcp
        if ($LASTEXITCODE -ne 0) { throw "构建 Linux MCP ($arch) 失败。" }
    }
} finally {
    Pop-Location
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $previous
}
