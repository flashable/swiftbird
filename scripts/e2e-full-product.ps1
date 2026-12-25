$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
$cpPort = 18080
$ipcPort = 17899
$portalPort = 13000
$adminPort = 14173
$agentPort = 14174

$baseUrl = "http://127.0.0.1:$cpPort"
$ipcUrl = "http://127.0.0.1:$ipcPort"
$tmpDir = Join-Path $repoRoot "tmp\e2e_full"
New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null

$cpExe = Join-Path $tmpDir "control-plane.exe"
$agentExe = Join-Path $tmpDir "node-agent.exe"
$coreExe = Join-Path $tmpDir "swiftbird-core.exe"
$dbPath = Join-Path $tmpDir "full_e2e.db"
if (Test-Path $dbPath) { Remove-Item -Force $dbPath }

Write-Host "[1/8] Running Go unit/integration tests & building 3 Go binaries..."
Push-Location (Join-Path $repoRoot "services\control-plane")
go test ./...
if ($LASTEXITCODE -ne 0) { throw "control-plane tests failed" }
go build -o $cpExe .\cmd\server
Pop-Location

Push-Location (Join-Path $repoRoot "services\node-agent")
go test ./...
if ($LASTEXITCODE -ne 0) { throw "node-agent tests failed" }
go build -o $agentExe .\cmd\agent
Pop-Location

Push-Location (Join-Path $repoRoot "core\libbox-bridge")
go build -o $coreExe .\cmd\swiftbird-core
if ($LASTEXITCODE -ne 0) { throw "swiftbird-core build failed" }
Pop-Location

Write-Host "[2/8] Running Android Google Play API >= 36 & 16KB compliance audit..."
& powershell -ExecutionPolicy Bypass -File (Join-Path $repoRoot "scripts\verify-android-play-16k.ps1")
if ($LASTEXITCODE -ne 0) { throw "Android Play 16K audit failed" }

Write-Host "[3/8] Running Flutter analyze & unit/crypto tests..."
Push-Location (Join-Path $repoRoot "apps\client-flutter")
flutter analyze
if ($LASTEXITCODE -ne 0) { throw "flutter analyze failed" }
flutter test
if ($LASTEXITCODE -ne 0) { throw "flutter test failed" }
Pop-Location

$procs = @()
try {
    Write-Host "[4/8] Booting live Go services (Control Plane, Node Agent, swiftbird-core)..."
    $env:HTTP_ADDR = ":$cpPort"
    $env:DB_DRIVER = "sqlite"
    $env:SQLITE_PATH = $dbPath
    $env:REDIS_ADDR = ""
    $procs += Start-Process -FilePath $cpExe -PassThru -NoNewWindow
    $procs += Start-Process -FilePath $coreExe -ArgumentList "-addr", "127.0.0.1:$ipcPort" -PassThru -NoNewWindow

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
    $procs += Start-Process -FilePath $agentExe -PassThru -NoNewWindow

    Write-Host "[5/8] Booting live Web servers (Next.js Portal + Vite Admin + Vite Agent) & probing URLs..."
    $procs += Start-Process -FilePath "cmd.exe" -ArgumentList "/c", "cd /d `"$repoRoot\web\portal`" && npx next start -p $portalPort -H 127.0.0.1" -PassThru -WindowStyle Hidden
    $procs += Start-Process -FilePath "cmd.exe" -ArgumentList "/c", "cd /d `"$repoRoot\web\admin`" && npx vite preview --port $adminPort --host 127.0.0.1" -PassThru -WindowStyle Hidden
    $procs += Start-Process -FilePath "cmd.exe" -ArgumentList "/c", "cd /d `"$repoRoot\web\agent`" && npx vite preview --port $agentPort --host 127.0.0.1" -PassThru -WindowStyle Hidden

    $webUrls = @(
        "http://127.0.0.1:$portalPort/",
        "http://127.0.0.1:$portalPort/checkout",
        "http://127.0.0.1:$adminPort/",
        "http://127.0.0.1:$agentPort/"
    )
    foreach ($u in $webUrls) {
        $ok = $false
        for ($i = 0; $i -lt 30; $i++) {
            try {
                $r = Invoke-WebRequest -Uri $u -UseBasicParsing -TimeoutSec 3
                if ($r.StatusCode -eq 200 -and $r.Content.Length -gt 200) {
                    Write-Host "  [HTTP 200 OK] $u ($($r.Content.Length) bytes)"
                    $ok = $true
                    break
                }
            } catch {}
            Start-Sleep -Milliseconds 400
        }
        if (-not $ok) { throw "Web URL probe failed: $u" }
    }

    Write-Host "[6/8] Probing Control Plane monitoring, failover manifest & 5-platform releases..."
    $metrics = (Invoke-WebRequest -Uri "$baseUrl/metrics" -UseBasicParsing).Content
    if ($metrics -notmatch "swiftbird_online_nodes") { throw "Prometheus metrics missing" }
    $mf = Invoke-RestMethod -Uri "$baseUrl/api/v1/failover-manifest"
    if (-not $mf.signature) { throw "Failover manifest missing Ed25519 signature" }
    $rels = Invoke-RestMethod -Uri "$baseUrl/api/v1/releases/latest"
    if ($rels.releases.Count -lt 5) { throw "Expected 5 platform releases, got $($rels.releases.Count)" }

    Write-Host "[7/8] Executing full commercial E2E (Referral -> Coupon -> Stripe + Apple Refund -> Agent Withdrawal -> Ticket -> Encrypted Tunnel -> Kick)..."
    $buyer = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/auth/register" -ContentType "application/json" -Body (@{
        email = "e2ebuyer@swiftbird.local"
        password = "Password123"
        invite_code = "AGENT001"
        device_uid = "win-full-e2e-01"
        platform = "windows"
    } | ConvertTo-Json)
    $buyerH = @{ Authorization = "Bearer $($buyer.token)" }

    $cv = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/coupons/validate" -ContentType "application/json" -Body (@{
        code = "WELCOME20"; plan_id = 3
    } | ConvertTo-Json)
    if ($cv.final_cents -ne 17440) { throw "Expected WELCOME20 final_cents=17440, got $($cv.final_cents)" }

    $ord1 = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/orders" -Headers $buyerH -ContentType "application/json" -Body (@{
        plan_id = 3; channel = "stripe"; coupon_code = "WELCOME20"
    } | ConvertTo-Json)
    Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/webhooks/stripe" -ContentType "application/json" -Body (@{
        id = "evt_full_001"; type = "checkout.session.completed"; order_no = $ord1.order.order_no; amount_cents = $ord1.order.amount_cents
    } | ConvertTo-Json) | Out-Null

    $ord2 = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/orders" -Headers $buyerH -ContentType "application/json" -Body (@{
        plan_id = 1; channel = "apple_iap"
    } | ConvertTo-Json)
    Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/webhooks/apple_iap" -ContentType "application/json" -Body (@{
        order_no = $ord2.order.order_no; transaction_id = "IAP-9991"; notification_type = "SUBSCRIBED"; signed_payload = "a.b.c"; amount_cents = $ord2.order.amount_cents
    } | ConvertTo-Json) | Out-Null
    Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/webhooks/apple_iap" -ContentType "application/json" -Body (@{
        order_no = $ord2.order.order_no; transaction_id = "IAP-9991"; notification_type = "REFUND"; amount_cents = $ord2.order.amount_cents
    } | ConvertTo-Json) | Out-Null

    $admin = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/auth/login" -ContentType "application/json" -Body (@{
        email = "admin@swiftbird.local"; password = "Admin@123456"
    } | ConvertTo-Json)
    $adminH = @{ Authorization = "Bearer $($admin.token)" }

    Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/admin/commissions/settle" -Headers $adminH -ContentType "application/json" -Body (@{ force_all = $true } | ConvertTo-Json) | Out-Null

    $agent = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/auth/login" -ContentType "application/json" -Body (@{
        email = "agent@swiftbird.local"; password = "Agent@123456"
    } | ConvertTo-Json)
    $agentH = @{ Authorization = "Bearer $($agent.token)" }

    $ov = Invoke-RestMethod -Uri "$baseUrl/api/v1/agent-portal/overview" -Headers $agentH
    if ($ov.available_cents -ne 4360 -or $ov.clawed_back_cents -ne 700) {
        throw "Commission math mismatch: avail=$($ov.available_cents) clawed=$($ov.clawed_back_cents)"
    }
    $wd = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/agent-portal/withdrawals" -Headers $agentH -ContentType "application/json" -Body (@{
        amount_cents = 2000; payout_method = "usdt_trc20"; payout_account = "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb"
    } | ConvertTo-Json)
    Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/admin/withdrawals/$($wd.withdrawal.id)/review" -Headers $adminH -ContentType "application/json" -Body (@{
        decision = "paid"; note = "e2e_paid"
    } | ConvertTo-Json) | Out-Null

    $tk = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/tickets" -Headers $buyerH -ContentType "application/json" -Body (@{
        subject = "线路延迟咨询"; category = "connection"; message = "测试工单内容"
    } | ConvertTo-Json)
    Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/admin/tickets/$($tk.ticket.id)/replies" -Headers $adminH -ContentType "application/json" -Body (@{
        message = "已处理"; status = "answered"
    } | ConvertTo-Json) | Out-Null

    # Encrypted tunnel acquire + swiftbird-core in-memory decrypt + admin live kick
    $kp = Invoke-RestMethod -Uri "$ipcUrl/keypair"
    $acq = Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/connect/acquire" -Headers $buyerH -ContentType "application/json" -Body (@{
        node_uid = "node-local-dev-01"; routing_mode = "smart"; proxy_mode = "system_proxy";
        device_uid = "win-full-e2e-01"; device_name = "E2E-Win"; platform = "windows"; client_ephemeral_pub = $kp.public_key
    } | ConvertTo-Json)
    $boot = Invoke-RestMethod -Uri "$baseUrl/api/v1/bootstrap"
    $started = Invoke-RestMethod -Method Post -Uri "$ipcUrl/start" -ContentType "application/json" -Body (@{
        session_id = $acq.session_id; mode = $acq.proxy_mode; client_priv_key = $kp.private_key;
        signing_pub_key = $boot.config_signing_pub_key; envelope = $acq.envelope
    } | ConvertTo-Json -Depth 10)
    if (-not $started.running) { throw "swiftbird-core failed to start" }

    Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/admin/online-sessions/kick" -Headers $adminH -ContentType "application/json" -Body (@{
        user_id = $buyer.user.id; device_uid = "win-full-e2e-01"
    } | ConvertTo-Json) | Out-Null

    $got410 = $false
    try {
        Invoke-RestMethod -Method Post -Uri "$baseUrl/api/v1/connect/heartbeat" -Headers $buyerH -ContentType "application/json" -Body (@{
            device_uid = "win-full-e2e-01"; session_id = $acq.session_id
        } | ConvertTo-Json) | Out-Null
    } catch {
        if ($_.Exception.Response.StatusCode.value__ -eq 410) { $got410 = $true }
    }
    if (-not $got410) { throw "Expected HTTP 410 Gone after admin kick" }

    Invoke-RestMethod -Method Post -Uri "$ipcUrl/stop" | Out-Null
    Write-Host "[8/8] ALL FULL-PRODUCT E2E CHECKS PASSED SUCCESSFULLY!"
}
finally {
    foreach ($p in $procs) {
        if ($p -and -not $p.HasExited) {
            try { taskkill /PID $p.Id /T /F 2>&1 | Out-Null } catch {}
        }
    }
    Start-Sleep -Milliseconds 400
    if (Test-Path $tmpDir) { Remove-Item -Recurse -Force $tmpDir -ErrorAction SilentlyContinue }
}
