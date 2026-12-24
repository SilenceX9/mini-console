# 把这台 Windows 电脑的负载报给 mini-console。只读系统计数器，不需要驱动，不接受任何下发命令。
#   $env:CONSOLE_URL='http://…'; $env:CONSOLE_TOKEN='…'
#   powershell -ExecutionPolicy Bypass -File mini-device.ps1 -Id pc -Name 台式机 -Install     后台上报，开机自启
#   powershell -ExecutionPolicy Bypass -File mini-device.ps1 -Uninstall                      停止并删掉
# 其他参数：-Every 几秒报一次（默认 3）；-Alert 断开时控制台告警；不加 -Install 就在当前窗口运行，关窗即停。
# 每个核心是性能核还是能效核自动识别；N 卡读占用、温度、功耗、显存（直接调 nvml.dll，不反复起 nvidia-smi）。
# 这个文件必须带 BOM：Windows 自带的 PowerShell 5.1 没有 BOM 会按 GBK 读，中文注释会把代码弄坏。
param([string]$Id = '', [string]$Name = '', [ValidateRange(1, 3600)][int]$Every = 3, [switch]$Alert, [switch]$Install, [switch]$Uninstall, [string]$Config = '')
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$dir = Join-Path $env:LOCALAPPDATA 'mini-device'
$task = 'MiniDevice'

function Stop-Device {
  if (Get-ScheduledTask -TaskName $task -ErrorAction SilentlyContinue) {
    Stop-ScheduledTask -TaskName $task -ErrorAction SilentlyContinue
    Unregister-ScheduledTask -TaskName $task -Confirm:$false
  }
  # 停任务只结束外层的 conhost，里面的 powershell 会留下来继续上报，要自己结束
  $mark = '*' + (Join-Path $dir 'config.json') + '*'
  Get-CimInstance Win32_Process -Filter "Name='powershell.exe' OR Name='conhost.exe'" | Where-Object { $_.ProcessId -ne $PID -and $_.CommandLine -like $mark } |
    ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
}
if ($Uninstall) {
  Stop-Device
  foreach ($f in 'device.ps1', 'config.json', 'log.txt') { Remove-Item (Join-Path $dir $f) -Force -ErrorAction SilentlyContinue }
  Remove-Item $dir -ErrorAction SilentlyContinue
  Write-Host '已停止并取消开机自启'
  return
}

if ($Config) {
  $c = [IO.File]::ReadAllText($Config) | ConvertFrom-Json
  $Id = $c.id; $Name = $c.name; $Every = $c.every; $Alert = [bool]$c.alert; $url = $c.url; $token = $c.token
} else { $url = "$env:CONSOLE_URL".TrimEnd('/'); $token = $env:CONSOLE_TOKEN }
if ($Id -cnotmatch '^[a-z0-9][a-z0-9_-]{0,39}$') { throw '-Id 只能用小写字母、数字、- 和 _' }
if (-not $url -or -not $token) { throw '先设 CONSOLE_URL 和 CONSOLE_TOKEN' }

Add-Type -TypeDefinition @"
using System; using System.IO; using System.Runtime.InteropServices; using System.Text; using System.Net.NetworkInformation; using Microsoft.Win32.SafeHandles;
public static class MiniDev {
  [DllImport("ntdll.dll")] static extern int NtQuerySystemInformation(int c, IntPtr p, int n, out int r);
  [DllImport("kernel32.dll")] static extern bool GlobalMemoryStatusEx(IntPtr p);
  [DllImport("kernel32.dll")] static extern bool GetLogicalProcessorInformationEx(int rel, IntPtr p, ref int n);
  [DllImport("kernel32.dll", CharSet = CharSet.Unicode)] static extern SafeFileHandle CreateFile(string n, uint a, uint s, IntPtr sec, uint d, uint f, IntPtr t);
  [DllImport("kernel32.dll")] static extern bool DeviceIoControl(SafeFileHandle h, uint c, IntPtr i, int ni, IntPtr o, int no, out int r, IntPtr v);
  [DllImport("nvml.dll")] static extern int nvmlInit_v2();
  [DllImport("nvml.dll")] static extern int nvmlDeviceGetHandleByIndex_v2(uint i, out IntPtr h);
  [DllImport("nvml.dll")] static extern int nvmlDeviceGetName(IntPtr h, StringBuilder b, uint n);
  [DllImport("nvml.dll")] static extern int nvmlDeviceGetUtilizationRates(IntPtr h, uint[] u);
  [DllImport("nvml.dll")] static extern int nvmlDeviceGetTemperature(IntPtr h, int s, out uint t);
  [DllImport("nvml.dll")] static extern int nvmlDeviceGetPowerUsage(IntPtr h, out uint mw);
  [DllImport("nvml.dll")] static extern int nvmlDeviceGetMemoryInfo(IntPtr h, ulong[] m);
  // 每个核心两个累计值：空闲、总共
  public static long[] Cpu(int n) {
    int sz = 48 * n, r; IntPtr p = Marshal.AllocHGlobal(sz); long[] o = new long[n * 2];
    try {
      if (NtQuerySystemInformation(8, p, sz, out r) != 0) return null;
      for (int i = 0; i < n; i++) { o[i * 2] = Marshal.ReadInt64(p, i * 48); o[i * 2 + 1] = Marshal.ReadInt64(p, i * 48 + 8) + Marshal.ReadInt64(p, i * 48 + 16); }
      return o;
    } finally { Marshal.FreeHGlobal(p); }
  }
  public static long[] Mem() { // 总量、可用
    IntPtr p = Marshal.AllocHGlobal(64);
    try { Marshal.WriteInt32(p, 64); return GlobalMemoryStatusEx(p) ? new long[] { Marshal.ReadInt64(p, 8), Marshal.ReadInt64(p, 16) } : null; }
    finally { Marshal.FreeHGlobal(p); }
  }
  // 大小核：效率等级高的是性能核。只有一种核时返回空
  public static string Types(int n) {
    int len = 0; GetLogicalProcessorInformationEx(0, IntPtr.Zero, ref len); if (len <= 0) return "";
    IntPtr p = Marshal.AllocHGlobal(len);
    try {
      if (!GetLogicalProcessorInformationEx(0, p, ref len)) return "";
      int[] cls = new int[n]; int hi = 0, lo = 255;
      for (int at = 0; at < len; at += Marshal.ReadInt32(p, at + 4)) {
        int c = Marshal.ReadByte(p, at + 9); long mask = Marshal.ReadInt64(p, at + 32); int grp = Marshal.ReadInt16(p, at + 40);
        for (int b = 0; b < 64; b++) if ((mask >> b & 1) == 1 && grp * 64 + b < n) cls[grp * 64 + b] = c;
        if (c > hi) hi = c; if (c < lo) lo = c;
      }
      if (hi == lo) return "";
      StringBuilder s = new StringBuilder(); foreach (int c in cls) s.Append(c == hi ? 'P' : 'E'); return s.ToString();
    } finally { Marshal.FreeHGlobal(p); }
  }
  public static long[] Disk() { // 累计读、写
    long rd = 0, wr = 0; int r; IntPtr p = Marshal.AllocHGlobal(256);
    try {
      for (int i = 0; i < 16; i++) using (SafeFileHandle h = CreateFile("\\\\.\\PhysicalDrive" + i, 0, 3, IntPtr.Zero, 3, 0, IntPtr.Zero))
        if (!h.IsInvalid && DeviceIoControl(h, 0x70020, IntPtr.Zero, 0, p, 256, out r, IntPtr.Zero)) { rd += Marshal.ReadInt64(p); wr += Marshal.ReadInt64(p, 8); }
      return new long[] { rd, wr };
    } finally { Marshal.FreeHGlobal(p); }
  }
  public static long[] Net() { // 累计收、发；只算真网卡，代理和虚拟机的网卡会重复计
    long rx = 0, tx = 0;
    foreach (NetworkInterface n in NetworkInterface.GetAllNetworkInterfaces()) {
      if (n.OperationalStatus != OperationalStatus.Up || n.NetworkInterfaceType != NetworkInterfaceType.Ethernet && n.NetworkInterfaceType != NetworkInterfaceType.GigabitEthernet && n.NetworkInterfaceType != NetworkInterfaceType.Wireless80211) continue;
      string d = n.Description.ToLowerInvariant(); bool skip = false;
      foreach (string k in new string[] { "virtual", "hyper-v", "vmware", "tap-", "wintun", "tunnel", "bluetooth", "npcap", "loopback" }) if (d.Contains(k)) skip = true;
      if (skip) continue;
      IPv4InterfaceStatistics s = n.GetIPv4Statistics(); rx += s.BytesReceived; tx += s.BytesSent;
    }
    return new long[] { rx, tx };
  }
  static IntPtr gpu;
  public static string GpuName() {
    try { StringBuilder b = new StringBuilder(96); if (nvmlInit_v2() == 0 && nvmlDeviceGetHandleByIndex_v2(0, out gpu) == 0 && nvmlDeviceGetName(gpu, b, 96) == 0) return b.ToString(); } catch (Exception) { }
    gpu = IntPtr.Zero; return "";
  }
  public static double[] Gpu() { // 占用 %、温度、瓦、显存已用 MB、显存总量 MB；读不到为 -1
    double[] o = { -1, -1, -1, -1, -1 }; uint v; uint[] u = new uint[2]; ulong[] m = new ulong[3];
    if (gpu == IntPtr.Zero) return o;
    if (nvmlDeviceGetUtilizationRates(gpu, u) == 0) o[0] = u[0];
    if (nvmlDeviceGetTemperature(gpu, 0, out v) == 0) o[1] = v;
    if (nvmlDeviceGetPowerUsage(gpu, out v) == 0) o[2] = v / 1000.0;
    if (nvmlDeviceGetMemoryInfo(gpu, m) == 0) { o[3] = m[2] / 1048576.0; o[4] = m[0] / 1048576.0; }
    return o;
  }
}
"@

$cores = [Environment]::ProcessorCount
$chip = "$((Get-ItemProperty 'HKLM:\HARDWARE\DESCRIPTION\System\CentralProcessor\0').ProcessorNameString)".Trim()
$memGB = [math]::Ceiling([MiniDev]::Mem()[0] / 1GB / 2) * 2
$types = [MiniDev]::Types($cores)
$gpuName = [MiniDev]::GpuName()
$gpuMem = if ($gpuName) { [MiniDev]::Gpu()[4] } else { -1 }
if (-not $Name) { $Name = $env:COMPUTERNAME }

function Send-Report($load, $gpu, $io) {
  $dev = @{ chip = $chip; cores = $cores; types = $types; mem_gb = $memGB }
  if ($load) { $dev.load = $load }
  if ($io) { $dev.net_in = $io[0]; $dev.net_out = $io[1]; $dev.disk_read = $io[2]; $dev.disk_write = $io[3] }
  $m = [MiniDev]::Mem()
  $body = @{ id = $Id; name = $Name; every = $(if ($Alert) { $Every } else { 0 }); mem = [math]::Round(($m[0] - $m[1]) / 1MB); device = $dev }
  if ($gpuName) {
    $dev.gpu_cores = 16; $dev.discrete = $true; $dev.gpu_name = $gpuName -replace '^NVIDIA (GeForce )?', ''
    if ($gpuMem -gt 0) { $dev.gpu_mem_gb = [math]::Round($gpuMem / 1024) }
    if ($gpu -and $gpu[0] -ge 0) { $body.gpu = [math]::Round($gpu[0], 1) }
    if ($gpu -and $gpu[1] -gt 0) { $dev.temp = $gpu[1]; $dev.temp_of = '显卡' } # Windows 不装驱动读不到 CPU 温度
    if ($gpu -and $gpu[2] -ge 0) { $dev.gpu_watts = [math]::Round($gpu[2], 1) }
    if ($gpu -and $gpu[3] -ge 0) { $dev.gpu_mem = [math]::Round($gpu[3]) }
  }
  $p = @{ Method = 'Post'; Uri = "$url/api/v1/report"; Headers = @{ Authorization = "Bearer $token" }; ContentType = 'application/json'; TimeoutSec = 5
    Body = [Text.Encoding]::UTF8.GetBytes(($body | ConvertTo-Json -Depth 5 -Compress)) }
  # 控制台在局域网或 Tailscale 里，不走系统代理
  if ($PSVersionTable.PSVersion.Major -ge 6) { $p.NoProxy = $true } else { [Net.WebRequest]::DefaultWebProxy = $null }
  Invoke-RestMethod @p | Out-Null
}

if ($Install) {
  try { Send-Report $null $(if ($gpuName) { [MiniDev]::Gpu() }) $null } catch { throw "连不上控制台 $url ：$($_.Exception.Message)" }
  Stop-Device
  New-Item -ItemType Directory -Force $dir | Out-Null
  $me = Join-Path $dir 'device.ps1'; $cfg = Join-Path $dir 'config.json'
  if ($PSCommandPath -ne $me) { Copy-Item $PSCommandPath $me -Force }
  [IO.File]::WriteAllText($cfg, (@{ id = $Id; name = $Name; every = $Every; alert = [bool]$Alert; url = $url; token = $token } | ConvertTo-Json), (New-Object Text.UTF8Encoding $true))
  $ps = "powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File `"$me`" -Config `"$cfg`""
  $user = [Security.Principal.WindowsIdentity]::GetCurrent().Name
  $set = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1) -MultipleInstances IgnoreNew
  $act = New-ScheduledTaskAction -Execute 'conhost.exe' -Argument "--headless $ps" # 不弹黑窗口
  try { # 管理员：开机就跑，不用等登录
    Register-ScheduledTask -TaskName $task -Action $act -Settings $set -Trigger (New-ScheduledTaskTrigger -AtStartup) -Principal (New-ScheduledTaskPrincipal -UserId $user -LogonType S4U -RunLevel Limited) -Force | Out-Null
    $when = '开机自动启动'
  } catch { # 普通用户：登录后跑
    Register-ScheduledTask -TaskName $task -Action $act -Settings $set -Trigger (New-ScheduledTaskTrigger -AtLogOn -User $user) -Principal (New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited) -Force | Out-Null
    $when = '登录后自动启动'
  }
  Start-ScheduledTask -TaskName $task
  Write-Host "已在后台上报，$when。取消：powershell -ExecutionPolicy Bypass -File `"$me`" -Uninstall"
  return
}

function Note($s) { Write-Host $s; if ($Config) { "$(Get-Date -Format 'MM-dd HH:mm:ss') $s" | Out-File (Join-Path $dir 'log.txt') -Encoding utf8 } } # 日志只留最近一句
$old = [MiniDev]::Cpu($cores); $on = [MiniDev]::Net() + [MiniDev]::Disk(); $clock = [Diagnostics.Stopwatch]::StartNew()
$bad = $false
while (-not $Config -or (Test-Path $Config)) { # 配置被删 = 已卸载，自己退出
  $gs = @()
  for ($i = 0; $i -lt $Every; $i++) { Start-Sleep -Seconds 1; if ($gpuName) { $gs += , [MiniDev]::Gpu() } }
  try {
    $dt = $clock.Elapsed.TotalSeconds; $clock.Restart()
    $new = [MiniDev]::Cpu($cores); $nn = [MiniDev]::Net() + [MiniDev]::Disk()
    $load = @(for ($i = 0; $i -lt $cores; $i++) {
        $all = $new[$i * 2 + 1] - $old[$i * 2 + 1]
        if ($all -gt 0) { [math]::Round([math]::Max(0, [math]::Min(100, 100 * (1 - ($new[$i * 2] - $old[$i * 2]) / $all))), 1) } else { 0 } })
    $io = @(for ($i = 0; $i -lt 4; $i++) { [math]::Round([math]::Max(0, $nn[$i] - $on[$i]) / $dt) }) # 拔网卡、硬盘后累计值会变小
    $old = $new; $on = $nn
    $g = $null
    if ($gs.Count) { $g = $gs[-1]; $g[0] = ($gs | ForEach-Object { $_[0] } | Measure-Object -Average).Average }
    Send-Report $load $g $io
    if ($bad) { Note '已恢复上报' }
    $bad = $false
  } catch { if (-not $bad) { Note "上报失败，会继续重试：$($_.Exception.Message)" }; $bad = $true }
}
