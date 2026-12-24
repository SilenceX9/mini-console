#include <stdint.h>
#define MC_MAXCPU 64
#define MC_UNITS 18
typedef struct {
  int ncpu;
  uint32_t busy[MC_MAXCPU], idle[MC_MAXCPU]; // 累计 tick，32 位会回绕，差值按 uint32 算
  uint64_t mem_total, mem_app, mem_wired, mem_comp, mem_cached, mem_free;
  uint64_t swap_total, swap_used;
  int pressure;        // 1 正常 2 偏紧 4 危急
  int thermal;         // 0 正常，越大降频越重；-1 未知
  double load1;
  uint64_t net_in, net_out, disk_r, disk_w;
  double gpu_inst;     // 驱动报的瞬时占用，IOReport 不可用时才用；-1 没有
  double sys_w, fan, fan_max, t_hot, t_avg, t_ssd; // -1 没有
} mc_sample;
typedef struct { int pid; uint64_t ns; } mc_gpuproc;

void mc_cpu_types(char *out, int n);
void mc_read(mc_sample *s, int sensors);
int mc_gpu_procs(mc_gpuproc *out, int max);
// 距离同一个 slot 上次调用这段时间里 GPU 的真实占用（0-100）和平均功耗（瓦）；没有为 -1。
// slot 0 给整机采样，1 给进程采样，两边的时间窗互不影响。不能同时调用，由 Go 一侧加锁。
#define MC_GPU_SLOTS 2
void mc_gpu_delta(int slot, double *busy, double *watts);
// 进程占的内存（字节，和活动监视器、top 的 MEM 同口径）；别的用户的进程读不到，返回 0
uint64_t mc_footprint(int pid);
// 距离上次调用这段时间里各单元搬的数据（GB/s），顺序见 hw_native.c 的 UNITS；没有为 -1
void mc_units(double *out);
