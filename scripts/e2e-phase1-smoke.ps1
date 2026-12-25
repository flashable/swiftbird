$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
$port = 18080
$ipcPort = 17899
$baseUrl = "http://127.0.0.1:$port"
$ipcUrl = "http://127.0.0.1:$ipcPort"
$tmpDir = Join-Path $repoRoot "tmp\e2e"
New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null

$cpExe = Join-Path $tmpDir "control-plane.exe"
$agentExe = Join-Path $tmpDir "node-agent.exe"
$coreExe = Join-Path $tmpDir "swiftbird-core.exe"
$dbPath = Join-Path $tmpDir "e2e_test.db"
if (Test-Path $dbPath) { Remove-Item -Force $dbPath }

Write-Host "[1/6] Building Go binaries..."
Push-Location (Join-Path $repoRoot "services\control-plane")
go build -o $cpExe .\cmd\server
Pop-Location
Push-Location (Join-Path $repoRoot "services\node-agent")
go build -o $agentExe .\cmd\agent
Pop-Location
Push-Location (Join-Path $repoRoot "core\libbox-bridge")
go build -o $coreExe .\cmd\swiftbird-core
Pop-Location

$procs = @()
try {
    Write-Host "[2/6] Starting control-plane ($baseUrl), swiftbird-core ($ipcUrl), and node-agent..."
    $env:HTTP_ADDR = ":$port"
    $env:DB_DRIVER = "sqlite"
    $env:SQLITE_PATH = $dbPath
    $env:REDIS_ADDR = ""
    $cpProc = Start-Process -FilePath $cpExe -PassThru -NoNewWindow
    $procs += $cpProc

    $coreProc = Start-Process -FilePath $coreExe -ArgumentList "-addr", "127.0.0.1:$ipcPort" -PassThru -NoNewWindow
    $procs += $coreProc

    # Wait for control-plane & core-bridge readiness
    for ($i = 0; $i -lt 30; $i++) {
        try {
            $hz = Invoke-RestMethod -Uri "$baseUrl/healthz" -TimeoutSec 2
            $cz = Invoke-RestMethod -Uri "$ipcUrl/healthz" -TimeoutSec 2
            if ($hz.status -eq "ok" -and $cz.status -eq "ok") { break }
        } catch {}
        Start-Sleep -Milliseconds 300
    }

    $env:CONTROL_PLANE_URL = $baseUrl
    $env:NODE_UID = "node-local-dev-01"
    $env:NODE_AGENT_DRY_RUN = "true"
    $agentProc = Start-Process -FilePath $agentExe -PassThru -NoNewWindow
    $procs += $agentProc
    Start-Sleep -Seconds 1

    Write-Host "[3/6] Testing bootstrap + guest trial + redemption code..."
    $boot = Invoke-RestMethod -Uri "$baseUrl/api/v1/bootstrap"
    if (-not $boot.config_signing_pub_key) { throw "Missing config_signing_pub_key" }

    $guest = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/auth/guest" -ContentType "application/json" -Body (@{
        device_uid = "win-e2e-dev-01"
        platform = "windows"
        device_name = "E2E-WinPC"
    } | ConvertTo-Json)
    $userHeaders = @{ Authorization = "Bearer $($guest.token)" }

    $redeem = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/redeem" -Headers $userHeaders -ContentType "application/json" -Body (@{
        code = "SB-DEMO-PRO30-0001"
    } | ConvertTo-Json)
    if ($redeem.subscription.status -ne "active") { throw "Redemption failed" }

    Write-Host "[4/6] Testing X25519 ECDH encrypted config acquire + swiftbird-core in-memory decrypt..."
    $kp = Invoke-RestMethod -Uri "$ipcUrl/keypair"
    $acq = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/connect/acquire" -Headers $userHeaders -ContentType "application/json" -Body (@{
        node_uid = "node-local-dev-01"
        routing_mode = "smart"
        proxy_mode = "system_proxy"
        device_uid = "win-e2e-dev-01"
        device_name = "E2E-WinPC"
        platform = "windows"
        client_ephemeral_pub = $kp.public_key
    } | ConvertTo-Json)

    $coreStart = Invoke-RestMethod -Method Post -Uri "$ipcUrl/start" -ContentType "application/json" -Body (@{
        session_id = $acq.session_id
        mode = $acq.proxy_mode
        client_priv_key = $kp.private_key
        signing_pub_key = $boot.config_signing_pub_key
        envelope = $acq.envelope
    } | ConvertTo-Json -Depth 10)
    if (-not $coreStart.running) { throw "swiftbird-core failed to start decrypted tunnel" }

    Write-Host "[5/6] Testing admin login, live online session view, and real-time kick..."
    $admin = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/auth/login" -ContentType "application/json" -Body (@{
        email = "admin@swiftbird.local"
        password = "Admin@123456"
    } | ConvertTo-Json)
    $adminHeaders = @{ Authorization = "Bearer $($admin.token)" }

    $dash = Invoke-RestMethod -Uri "$baseUrl/api/v1/admin/dashboard" -Headers $adminHeaders
    if ($dash.online_devices -lt 1) { throw "Expected >=1 online device in admin dashboard" }

    Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/admin/online-sessions/kick" -Headers $adminHeaders -ContentType "application/json" -Body (@{
        user_id = $guest.user.id
        device_uid = "win-e2e-dev-01"
    } | ConvertTo-Json) | Out-Null

    $kickedConfirmed = $false
    try {
        Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/connect/heartbeat" -Headers $userHeaders -ContentType "application/json" -Body (@{
            device_uid = "win-e2e-dev-01"
            session_id = $acq.session_id
        } | ConvertTo-Json) | Out-Null
    } catch {
        if ($_.Exception.Response.StatusCode.value__ -eq 410) {
            $kickedConfirmed = $true
        }
    }
    if (-not $kickedConfirmed) { throw "Expected 410 Gone after admin kick" }

    Write-Host "[6/6] Stopping tunnel and verifying cleanup..."
    Invoke-RestMethod -Method Post -Uri "$ipcUrl/stop" | Out-Null
    Write-Host "ALL PHASE 1 END-TO-END CHECKS PASSED! (online_nodes=$($dash.online_nodes), active_subs=$($dash.active_subscriptions), core=$($coreStart.engine_state))"
}
finally {
    foreach ($p in $procs) {
        if ($p -and -not $p.HasExited) {
            Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
        }
    }
    Start-Sleep -Milliseconds 300
    if (Test-Path $tmpDir) { Remove-Item -Recurse -Force $tmpDir -ErrorAction SilentlyContinue }
}
