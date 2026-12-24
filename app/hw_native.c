// 直接读 macOS 内核和传感器计数器，不起子进程，不需要 root。
// IOReport / SMC / HID 传感器是非公开接口：读不到就返回 -1，页面上那一项显示「—」，不影响其他指标。
#include "hw_native.h"
#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/IOKitLib.h>
#include <IOKit/hidsystem/IOHIDEventSystemClient.h>
#include <IOKit/hidsystem/IOHIDServiceClient.h>
#include <mach/mach.h>
#include <mach/mach_time.h>
#include <net/if.h>
#include <net/if_dl.h>
#include <net/route.h>
#include <libproc.h>
#include <notify.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/sysctl.h>

#define S(x) CFSTR(x)

static int64_t dict_int(CFDictionaryRef d, CFStringRef k) {
  int64_t v = 0;
  CFTypeRef n = d ? CFDictionaryGetValue(d, k) : NULL;
  if (n && CFGetTypeID(n) == CFNumberGetTypeID()) CFNumberGetValue(n, kCFNumberSInt64Type, &v);
  return v;
}
static double now_sec(void) {
  static mach_timebase_info_data_t tb;
  if (!tb.denom) mach_timebase_info(&tb);
  return (double)mach_absolute_time() * tb.numer / tb.denom / 1e9;
}

/* ---------- 核心类型：E 能效 / M 性能 / P 超级 ---------- */
void mc_cpu_types(char *out, int n) {
  for (int i = 0; i < n; i++) {
    out[i] = '?';
    char name[16];
    snprintf(name, sizeof name, "cpu%d", i);
    io_service_t e = IOServiceGetMatchingService(0, IOServiceNameMatching(name));
    if (!e) continue;
    CFTypeRef t = IORegistryEntryCreateCFProperty(e, S("cluster-type"), NULL, 0);
    if (t && CFGetTypeID(t) == CFDataGetTypeID() && CFDataGetLength(t) > 0) out[i] = (char)CFDataGetBytePtr(t)[0];
    if (t) CFRelease(t);
    IOObjectRelease(e);
  }
}

static void read_cpu(mc_sample *s) {
  static mach_port_t host;
  if (!host) host = mach_host_self();
  natural_t n = 0;
  processor_info_array_t info = NULL;
  mach_msg_type_number_t cnt = 0;
  if (host_processor_info(host, PROCESSOR_CPU_LOAD_INFO, &n, &info, &cnt) == KERN_SUCCESS) {
    s->ncpu = n > MC_MAXCPU ? MC_MAXCPU : (int)n;
    for (int i = 0; i < s->ncpu; i++) {
      integer_t *t = info + i * CPU_STATE_MAX;
      s->busy[i] = (uint32_t)t[CPU_STATE_USER] + (uint32_t)t[CPU_STATE_SYSTEM] + (uint32_t)t[CPU_STATE_NICE];
      s->idle[i] = (uint32_t)t[CPU_STATE_IDLE];
    }
    vm_deallocate(mach_task_self(), (vm_address_t)info, cnt * sizeof(integer_t));
  }
  // 内存构成：和「活动监视器」一致，已用 = App + 联动 + 压缩
  vm_statistics64_data_t v;
  mach_msg_type_number_t c = HOST_VM_INFO64_COUNT;
  size_t l = sizeof s->mem_total;
  sysctlbyname("hw.memsize", &s->mem_total, &l, NULL, 0);
  if (host_statistics64(host, HOST_VM_INFO64, (host_info64_t)&v, &c) == KERN_SUCCESS) {
    uint64_t p = vm_kernel_page_size;
    uint64_t anon = v.internal_page_count, purge = v.purgeable_count;
    s->mem_app = (anon > purge ? anon - purge : 0) * p;
    s->mem_wired = (uint64_t)v.wire_count * p;
    s->mem_comp = (uint64_t)v.compressor_page_count * p;
    s->mem_cached = ((uint64_t)v.external_page_count + purge) * p;
    uint64_t sum = s->mem_app + s->mem_wired + s->mem_comp + s->mem_cached;
    s->mem_free = s->mem_total > sum ? s->mem_total - sum : 0;
  }
  struct xsw_usage sw;
  l = sizeof sw;
  if (!sysctlbyname("vm.swapusage", &sw, &l, NULL, 0)) s->swap_total = sw.xsu_total, s->swap_used = sw.xsu_used;
  l = sizeof s->pressure;
  sysctlbyname("kern.memorystatus_vm_pressure_level", &s->pressure, &l, NULL, 0);
  double la[1];
  s->load1 = getloadavg(la, 1) == 1 ? la[0] : -1;
}

/* ---------- 网络（只算物理网卡 en*）和磁盘 ---------- */
static void read_net(mc_sample *s) {
  int mib[6] = {CTL_NET, PF_ROUTE, 0, 0, NET_RT_IFLIST2, 0};
  size_t len = 0;
  if (sysctl(mib, 6, NULL, &len, NULL, 0) || !len) return;
  len += 4096;
  char *buf = malloc(len);
  if (!buf) return;
  if (!sysctl(mib, 6, buf, &len, NULL, 0)) {
    for (char *p = buf; p < buf + len;) {
      struct if_msghdr *h = (struct if_msghdr *)p;
      if (!h->ifm_msglen) break;
      if (h->ifm_type == RTM_IFINFO2) {
        struct if_msghdr2 *h2 = (struct if_msghdr2 *)p;
        struct sockaddr_dl *dl = (struct sockaddr_dl *)(h2 + 1);
        if (dl->sdl_nlen > 2 && !strncmp(dl->sdl_data, "en", 2)) {
          s->net_in += h2->ifm_data.ifi_ibytes;
          s->net_out += h2->ifm_data.ifi_obytes;
        }
      }
      p += h->ifm_msglen;
    }
  }
  free(buf);
}
static void read_disk(mc_sample *s) {
  io_iterator_t it;
  if (IOServiceGetMatchingServices(0, IOServiceMatching("IOBlockStorageDriver"), &it)) return;
  for (io_object_t o; (o = IOIteratorNext(it)); IOObjectRelease(o)) {
    CFTypeRef d = IORegistryEntryCreateCFProperty(o, S("Statistics"), NULL, 0);
    if (!d) continue;
    s->disk_r += dict_int(d, S("Bytes (Read)"));
    s->disk_w += dict_int(d, S("Bytes (Write)"));
    CFRelease(d);
  }
  IOObjectRelease(it);
}

/* ---------- GPU ---------- */
static void read_gpu_inst(mc_sample *s) {
  s->gpu_inst = -1;
  io_service_t e = IOServiceGetMatchingService(0, IOServiceMatching("IOAccelerator"));
  if (!e) return;
  CFTypeRef d = IORegistryEntryCreateCFProperty(e, S("PerformanceStatistics"), NULL, 0);
  if (d) {
    if (CFDictionaryContainsKey(d, S("Device Utilization %"))) s->gpu_inst = dict_int(d, S("Device Utilization %"));
    CFRelease(d);
  }
  IOObjectRelease(e);
}
int mc_gpu_procs(mc_gpuproc *out, int max) {
  int n = 0;
  io_service_t e = IOServiceGetMatchingService(0, IOServiceMatching("IOAccelerator"));
  if (!e) return 0;
  io_iterator_t it;
  if (!IORegistryEntryGetChildIterator(e, kIOServicePlane, &it)) {
    for (io_object_t o; (o = IOIteratorNext(it)); IOObjectRelease(o)) {
      CFTypeRef who = IORegistryEntryCreateCFProperty(o, S("IOUserClientCreator"), NULL, 0);
      CFTypeRef use = IORegistryEntryCreateCFProperty(o, S("AppUsage"), NULL, 0);
      char name[128];
      int pid = 0;
      if (who && use && CFGetTypeID(who) == CFStringGetTypeID() && CFGetTypeID(use) == CFArrayGetTypeID() &&
          CFStringGetCString(who, name, sizeof name, kCFStringEncodingUTF8) && sscanf(name, "pid %d", &pid) == 1) {
        uint64_t ns = 0;
        for (CFIndex i = 0; i < CFArrayGetCount(use); i++) ns += dict_int(CFArrayGetValueAtIndex(use, i), S("accumulatedGPUTime"));
        int j = 0;
        while (j < n && out[j].pid != pid) j++;
        if (j < n) out[j].ns += ns;
        else if (n < max) out[n].pid = pid, out[n++].ns = ns;
      }
      if (who) CFRelease(who);
      if (use) CFRelease(use);
    }
    IOObjectRelease(it);
  }
  IOObjectRelease(e);
  return n;
}

uint64_t mc_footprint(int pid) {
  struct rusage_info_v0 r;
  return proc_pid_rusage(pid, RUSAGE_INFO_V0, (rusage_info_t *)&r) ? 0 : r.ri_phys_footprint;
}

typedef struct IOReportSubscription *SubRef;
extern CFMutableDictionaryRef IOReportCopyChannelsInGroup(CFStringRef, CFStringRef, uint64_t, uint64_t, uint64_t);
extern void IOReportMergeChannels(CFMutableDictionaryRef, CFMutableDictionaryRef, CFTypeRef);
extern SubRef IOReportCreateSubscription(void *, CFMutableDictionaryRef, CFMutableDictionaryRef *, uint64_t, CFTypeRef);
extern CFDictionaryRef IOReportCreateSamples(SubRef, CFMutableDictionaryRef, CFTypeRef);
extern CFDictionaryRef IOReportCreateSamplesDelta(CFDictionaryRef, CFDictionaryRef, CFTypeRef);
extern int64_t IOReportSimpleGetIntegerValue(CFDictionaryRef, int);
extern CFStringRef IOReportChannelGetChannelName(CFDictionaryRef);
extern CFStringRef IOReportChannelGetUnitLabel(CFDictionaryRef);
extern int IOReportStateGetCount(CFDictionaryRef);
extern CFStringRef IOReportStateGetNameForIndex(CFDictionaryRef, int);
extern int64_t IOReportStateGetResidency(CFDictionaryRef, int);

static int has(CFStringRef s, CFStringRef sub) { return s && CFStringFind(s, sub, kCFCompareCaseInsensitive).location != kCFNotFound; }

void mc_gpu_delta(int slot, double *busy, double *watts) {
  static SubRef sub;
  static CFMutableDictionaryRef chans;
  static CFDictionaryRef prevs[MC_GPU_SLOTS];
  static double prev_ts[MC_GPU_SLOTS];
  static int dead;
  *busy = *watts = -1;
  if (dead) return;
  if (!sub) {
    CFMutableDictionaryRef g = IOReportCopyChannelsInGroup(S("GPU Stats"), S("GPU Performance States"), 0, 0, 0);
    CFMutableDictionaryRef e = IOReportCopyChannelsInGroup(S("Energy Model"), NULL, 0, 0, 0);
    if (g && e) IOReportMergeChannels(g, e, NULL);
    CFMutableDictionaryRef c = g ? g : e;
    // 只订阅要用的两项。整组能耗通道有几百个，每秒全读一遍很浪费
    CFArrayRef all = c ? CFDictionaryGetValue(c, S("IOReportChannels")) : NULL;
    if (all) {
      CFMutableArrayRef keep = CFArrayCreateMutable(0, 0, &kCFTypeArrayCallBacks);
      for (CFIndex i = 0; i < CFArrayGetCount(all); i++) {
        CFDictionaryRef ch = CFArrayGetValueAtIndex(all, i);
        CFStringRef nm = IOReportChannelGetChannelName(ch);
        if (nm && (CFEqual(nm, S("GPUPH")) || CFEqual(nm, S("GPU Energy")))) CFArrayAppendValue(keep, ch);
      }
      if (CFArrayGetCount(keep)) CFDictionarySetValue(c, S("IOReportChannels"), keep);
      CFRelease(keep);
    }
    if (c) sub = IOReportCreateSubscription(NULL, c, &chans, 0, NULL);
    if (!sub) { dead = 1; return; }
  }
  CFDictionaryRef cur = IOReportCreateSamples(sub, chans, NULL);
  double t = now_sec();
  if (!cur) return;
  CFDictionaryRef prev = prevs[slot];
  double prev_t = prev_ts[slot];
  if (prev && t > prev_t) {
    CFDictionaryRef d = IOReportCreateSamplesDelta(prev, cur, NULL);
    CFArrayRef arr = d ? CFDictionaryGetValue(d, S("IOReportChannels")) : NULL;
    for (CFIndex i = 0; arr && i < CFArrayGetCount(arr); i++) {
      CFDictionaryRef ch = CFArrayGetValueAtIndex(arr, i);
      CFStringRef name = IOReportChannelGetChannelName(ch);
      if (!name) continue;
      if (CFEqual(name, S("GPUPH"))) {
        double on = 0, all = 0;
        for (int j = 0, n = IOReportStateGetCount(ch); j < n; j++) {
          double r = IOReportStateGetResidency(ch, j);
          CFStringRef st = IOReportStateGetNameForIndex(ch, j);
          all += r;
          if (!(has(st, S("OFF")) || has(st, S("IDLE")) || has(st, S("DOWN")))) on += r;
        }
        if (all > 0) *busy = on * 100 / all;
      } else if (CFEqual(name, S("GPU Energy"))) {
        CFStringRef u = IOReportChannelGetUnitLabel(ch);
        double k = has(u, S("nJ")) ? 1e-9 : has(u, S("uJ")) ? 1e-6 : has(u, S("mJ")) ? 1e-3 : 0;
        double w = IOReportSimpleGetIntegerValue(ch, 0) * k / (t - prev_t);
        if (k > 0 && w >= 0 && w < 500) *watts = w;
      }
    }
    if (d) CFRelease(d);
  }
  if (prev) CFRelease(prev);
  prevs[slot] = cur, prev_ts[slot] = t;
}

/* ---------- 芯片上各单元的内存流量（谁在工作） ---------- */
// PMP「DCS BW」：每个单元一张「带宽 → 命中次数」直方图。单元空闲或断电时只落在最低一档（或没有计数），
// 所以减掉最低档再求平均，得到的就是它真正在搬的数据量（GB/s）。2026-12-23 在 M6 上用编码、解码、识图实测过。
static const char *UNITS[MC_UNITS] = {"AMCC", "ANE0 L0", "ANE0 L1", "ANE1 L0", "ANE1 L1", "AVE", "AVD", "SCODEC", "MSR", "JPEG", "DISP", "DISPEXT0", "DISPEXT1", "ATC0", "ATC1", "ATC2", "ATC3", "PCIE"};
#define MC_BUCKETS 64
static int unit_of(CFStringRef nm) {
  char b[64];
  if (!nm || !CFStringGetCString(nm, b, sizeof b, kCFStringEncodingUTF8)) return -1;
  for (int i = 0; i < MC_UNITS; i++) {
    size_t n = strlen(UNITS[i]);
    if (!strncmp(b, UNITS[i], n) && !strcmp(b + n, " RD+WR")) return i;
  }
  return -1;
}
void mc_units(double *out) {
  static SubRef sub;
  static CFMutableDictionaryRef chans;
  static CFDictionaryRef prev;
  static double gb[MC_UNITS][MC_BUCKETS]; // 每一档的 GB/s，只在第一次解析
  static int dead;
  for (int i = 0; i < MC_UNITS; i++) out[i] = -1;
  if (dead) return;
  if (!sub) {
    CFMutableDictionaryRef c = IOReportCopyChannelsInGroup(S("PMP"), S("DCS BW"), 0, 0, 0);
    CFArrayRef all = c ? CFDictionaryGetValue(c, S("IOReportChannels")) : NULL;
    if (all) {
      CFMutableArrayRef keep = CFArrayCreateMutable(0, 0, &kCFTypeArrayCallBacks);
      for (CFIndex i = 0; i < CFArrayGetCount(all); i++) {
        CFDictionaryRef ch = CFArrayGetValueAtIndex(all, i);
        if (unit_of(IOReportChannelGetChannelName(ch)) >= 0) CFArrayAppendValue(keep, ch);
      }
      if (CFArrayGetCount(keep)) {
        CFDictionarySetValue(c, S("IOReportChannels"), keep);
        sub = IOReportCreateSubscription(NULL, c, &chans, 0, NULL);
      }
      CFRelease(keep);
    }
    if (!sub) { dead = 1; return; }
  }
  CFDictionaryRef cur = IOReportCreateSamples(sub, chans, NULL);
  if (!cur) return;
  CFDictionaryRef d = prev ? IOReportCreateSamplesDelta(prev, cur, NULL) : NULL;
  CFArrayRef arr = d ? CFDictionaryGetValue(d, S("IOReportChannels")) : NULL;
  double sum[MC_UNITS] = {0}, cnt[MC_UNITS] = {0};
  for (CFIndex i = 0; arr && i < CFArrayGetCount(arr); i++) {
    CFDictionaryRef ch = CFArrayGetValueAtIndex(arr, i);
    int u = unit_of(IOReportChannelGetChannelName(ch)), n = IOReportStateGetCount(ch);
    if (u < 0) continue;
    if (n > MC_BUCKETS) n = MC_BUCKETS;
    for (int j = 0; j < n; j++) {
      if (!gb[u][j]) {
        char b[32];
        CFStringRef st = IOReportStateGetNameForIndex(ch, j);
        if (st && CFStringGetCString(st, b, sizeof b, kCFStringEncodingUTF8)) gb[u][j] = atof(b);
      }
      double r = IOReportStateGetResidency(ch, j);
      if (r <= 0) continue;
      sum[u] += r * (gb[u][j] - gb[u][0]), cnt[u] += r;
    }
  }
  // 单元断电的时段没有计数，用总线（AMCC）的计数当整段时间
  double full = cnt[0];
  for (int i = 0; arr && full > 0 && i < MC_UNITS; i++) out[i] = sum[i] / (cnt[i] > full ? cnt[i] : full);
  if (d) CFRelease(d);
  if (prev) CFRelease(prev);
  prev = cur;
}

/* ---------- 温度（HID 传感器） ---------- */
typedef struct __IOHIDEvent *EvRef;
extern IOHIDEventSystemClientRef IOHIDEventSystemClientCreate(CFAllocatorRef);
extern int IOHIDEventSystemClientSetMatching(IOHIDEventSystemClientRef, CFDictionaryRef);
extern EvRef IOHIDServiceClientCopyEvent(IOHIDServiceClientRef, int64_t, int32_t, int64_t);
extern double IOHIDEventGetFloatValue(EvRef, int32_t);

static void read_temp(mc_sample *s) {
  static IOHIDServiceClientRef use[64];
  static char is_ssd[64];
  static int cnt, tried;
  s->t_hot = s->t_avg = s->t_ssd = -1;
  if (!tried) {
    tried = 1;
    int page = 0xff00, usage = 5;
    CFNumberRef a = CFNumberCreate(0, kCFNumberIntType, &page), b = CFNumberCreate(0, kCFNumberIntType, &usage);
    const void *k[] = {S("PrimaryUsagePage"), S("PrimaryUsage")}, *v[] = {a, b};
    CFDictionaryRef m = CFDictionaryCreate(0, k, v, 2, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    IOHIDEventSystemClientRef c = IOHIDEventSystemClientCreate(0); // 常驻，不释放
    if (c) {
      IOHIDEventSystemClientSetMatching(c, m);
      CFArrayRef svcs = IOHIDEventSystemClientCopyServices(c); // 常驻，不释放；名字只查这一次
      for (CFIndex i = 0; svcs && i < CFArrayGetCount(svcs) && cnt < 64; i++) {
        IOHIDServiceClientRef sv = (IOHIDServiceClientRef)CFArrayGetValueAtIndex(svcs, i);
        CFTypeRef name = IOHIDServiceClientCopyProperty(sv, S("Product"));
        int die = name && has(name, S("PMU tdie")), ssd = name && has(name, S("NAND"));
        if (name) CFRelease(name);
        if (die || ssd) use[cnt] = sv, is_ssd[cnt++] = (char)ssd;
      }
    }
    CFRelease(m), CFRelease(a), CFRelease(b);
  }
  double sum = 0;
  int n = 0;
  for (int i = 0; i < cnt; i++) {
    int ssd = is_ssd[i];
    EvRef e = IOHIDServiceClientCopyEvent(use[i], 15, 0, 0);
    if (!e) continue;
    double t = IOHIDEventGetFloatValue(e, 15 << 16);
    CFRelease(e);
    if (t <= 0 || t > 150) continue;
    if (ssd) { if (t > s->t_ssd) s->t_ssd = t; continue; }
    if (t > s->t_hot) s->t_hot = t;
    sum += t, n++;
  }
  if (n) s->t_avg = sum / n;
}

/* ---------- 整机功耗和风扇（SMC） ---------- */
typedef struct { char a, b, c, d; uint16_t e; } SmcV;
typedef struct { uint16_t a, b; uint32_t c, d, e; } SmcP;
typedef struct { uint32_t size, type; char attr; } SmcI;
typedef struct { uint32_t key; SmcV v; SmcP p; SmcI i; char result, status, cmd; uint32_t data; unsigned char bytes[32]; } SmcK;

static double smc(const char *key) {
  static io_connect_t conn;
  static int tried;
  if (!tried) {
    tried = 1;
    io_iterator_t it;
    if (!IOServiceGetMatchingServices(0, IOServiceMatching("AppleSMC"), &it)) {
      for (io_object_t o; (o = IOIteratorNext(it)); IOObjectRelease(o)) {
        io_name_t n;
        if (!conn && !IORegistryEntryGetName(o, n) && !strcmp(n, "AppleSMCKeysEndpoint")) IOServiceOpen(o, mach_task_self(), 0, &conn);
      }
      IOObjectRelease(it);
    }
  }
  if (!conn) return -1;
  SmcK q = {0}, r = {0};
  size_t l = sizeof r;
  q.key = (uint32_t)key[0] << 24 | (uint32_t)key[1] << 16 | (uint32_t)key[2] << 8 | (uint32_t)key[3];
  q.cmd = 9;
  if (IOConnectCallStructMethod(conn, 2, &q, sizeof q, &r, &l) || r.result || r.i.size != 4 || r.i.type != 'flt ') return -1;
  q.i.size = 4, q.cmd = 5;
  l = sizeof r;
  if (IOConnectCallStructMethod(conn, 2, &q, sizeof q, &r, &l) || r.result) return -1;
  float f;
  memcpy(&f, r.bytes, 4);
  return f >= 0 && f < 100000 ? f : -1;
}

void mc_read(mc_sample *s, int sensors) {
  memset(s, 0, sizeof *s);
  read_cpu(s);
  read_net(s);
  read_disk(s);
  read_gpu_inst(s);
  static int tok = -2;
  if (tok == -2 && notify_register_check("com.apple.system.thermalpressurelevel", &tok) != NOTIFY_STATUS_OK) tok = -1;
  uint64_t th = 0;
  s->thermal = tok >= 0 && notify_get_state(tok, &th) == NOTIFY_STATUS_OK ? (int)th : -1;
  s->sys_w = s->fan = s->fan_max = s->t_hot = s->t_avg = s->t_ssd = -1;
  if (sensors) {
    read_temp(s);
    s->sys_w = smc("PSTR");
    s->fan = smc("F0Ac");
    s->fan_max = smc("F0Mx");
  }
}
