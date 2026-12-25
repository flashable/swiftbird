# ==============================================================================
# SwiftBird Cloudflare Pages (官网) + R2 (安装包分发) 一键发布脚本
# 用法示例：
#   .\scripts\publish-cloudflare.ps1 `
#     -ApiBase "https://api.your-domain.com" `
#     -PagesProject "swiftbird-portal" `
#     -R2Bucket "swiftbird-releases" `
#     -R2PublicBase "https://dl.your-domain.com"
# ==============================================================================
param(
  [string]$ApiBase = "",
  [string]$PagesProject = "swiftbird-portal",
  [string]$R2Bucket = "swiftbird-releases",
  [string]$R2PublicBase = "",
  [switch]$SkipPortal,
  [switch]$SkipR2
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot

Write-Host "==> 目标控制面 API: $(if ($ApiBase -eq '') { '同源 Pages Function (/api/*)' } else { $ApiBase })" -ForegroundColor Cyan

if (-not $SkipPortal) {
  Write-Host "`n[1/2] 构建官网静态包 (web/portal/out)..." -ForegroundColor Yellow
  Push-Location (Join-Path $RepoRoot "web")
  try {
    $env:NEXT_PUBLIC_API_BASE = $ApiBase
    pnpm --filter @swiftbird/portal build
    if ($LASTEXITCODE -ne 0) { throw "Portal 静态构建失败" }
  } finally {
    Pop-Location
  }

  $PortalDir = Join-Path $RepoRoot "web\portal"
  $OutDir = Join-Path $PortalDir "out"
  Write-Host "    静态目录已就绪: $OutDir" -ForegroundColor Green
  Write-Host "    正在推送至 Cloudflare Pages 项目: $PagesProject (含 functions/api 反代)..." -ForegroundColor Yellow
  Push-Location $PortalDir
  try {
    npx --yes wrangler pages deploy out --project-name $PagesProject --branch main --commit-dirty=true
    if ($LASTEXITCODE -ne 0) { throw "Cloudflare Pages 部署失败（请先运行 npx wrangler login）" }
  } finally {
    Pop-Location
  }
}

if (-not $SkipR2) {
  Write-Host "`n[2/2] 上传本地已构建安装包至 Cloudflare R2 存储桶: $R2Bucket ..." -ForegroundColor Yellow
  $ApkPath = Join-Path $RepoRoot "apps\client-flutter\build\app\outputs\flutter-apk\app-release.apk"
  $StagedApk = Join-Path $RepoRoot "services\control-plane\data\releases\SwiftBird-1.0.0-arm64.apk"
  $TargetApk = if (Test-Path $ApkPath) { $ApkPath } elseif (Test-Path $StagedApk) { $StagedApk } else { "" }

  if ($TargetApk -ne "") {
    $ObjKey = "SwiftBird-1.0.0-arm64.apk"
    $Hash = (Get-FileHash $TargetApk -Algorithm SHA256).Hash.ToLower()
    $Size = (Get-Item $TargetApk).Length
    npx wrangler r2 object put "$R2Bucket/$ObjKey" --file $TargetApk --content-type "application/vnd.android.package-archive" --remote
    if ($LASTEXITCODE -ne 0) { throw "R2 上传失败（请确认存储桶 $R2Bucket 已创建且 wrangler 已登录）" }
    Write-Host "    上传成功: $ObjKey ($Size bytes)" -ForegroundColor Green
    Write-Host "    SHA256 : $Hash" -ForegroundColor Cyan
    if ($R2PublicBase -ne "") {
      $PublicUrl = "$($R2PublicBase.TrimEnd('/'))/$ObjKey"
      Write-Host "    下载外链: $PublicUrl" -ForegroundColor Green
      Write-Host "    提示: 登录管理后台「版本发布」，将 Android 下载地址更新为上述 R2 外链即可零出站流量费分发。" -ForegroundColor Gray
    }
  } else {
    Write-Host "    未找到本地 Android APK，跳过 R2 上传。" -ForegroundColor DarkYellow
  }
}

Write-Host "`n全部完成！" -ForegroundColor Green
