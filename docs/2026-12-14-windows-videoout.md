# Windows videoout 双显卡实测

2026-12-14，Windows amd64，i5-8300H（8 逻辑核心）。GTX 1050 Ti 驱动 32.0.15.8278，UHD Graphics 630 驱动 27.20.100.8729。使用上游 libmpv 20241021、ANGLE v1.0.1。Go 交叉编译后在 Windows 上运行。

## 双显卡

- DXGI 1.1 枚举两块硬件显卡，在两块卡上分别创建独立读取设备。读取端以键 0 获取互斥锁，读取已知颜色的像素。NVIDIA → Intel → NVIDIA 两轮往返通过，包含暂停中切换、继续播放及保留旧帧。一次运行中，4 次切换从请求到读到新设备正确像素约 165–235 ms。测试轮询间隔 15 ms，样片为 64×48 四色块，不代表高分辨率切换时间。
- Intel 实际打开 NVIDIA 纹理失败后，调用 `ReportFrameError` 触发软件回退。重新指定原 LUID 后恢复硬件输出。无效 LUID、旧帧延迟上报、关闭与切换并发、无 ANGLE、模拟绑定与连续发布失败均有单独测试。
- 两路 1080p60 循环播放 120 秒，每 5 秒切换其中一台播放器，交替操作。共 24 次切换，两台分别发布 6927 和 6902 帧。切换有停顿。按唯一存储 ID 跟踪的 78 个 NT 纹理全部释放。计数只涵盖本库创建的共享纹理，不覆盖驱动内部内存。
- 30 次在 640×360、960×540、1280×720 之间循环调整大小。包含初始 64×48 共分配 12 个共享纹理。调用到确认新尺寸的中位耗时为 15.6 ms，P95 61.9 ms；旧版同条件 P95 约 62 ms。缓存减少了重复分配，未测出明显尾延迟改善。

## 单播放器稳态采样

每项使用 FFmpeg testsrc2 生成的 11 秒 H.264 视频（libx264、veryfast、CRF 25、yuv420p）。首帧到达后预热 1 秒，采样 7 秒。按发布帧数计帧率，CPU 使用进程内核与用户时间之和除以采样时长和 8 个逻辑核心。首帧从 loadfile 开始计，未计入 Open。两张卡使用相同的 mpv 解码模式 d3d11va-copy，未指定解码设备。

| 输出设备 | 视频 | 发布 fps | 进程 CPU | 通知间隔 P95 | 首帧 | mpv 掉帧增量 |
|---|---|---:|---:|---:|---:|---:|
| NVIDIA | 1080p30 | 30 | 2.7% | 34.6 ms | 153 ms | 0 |
| Intel | 1080p30 | 30 | 2.8% | 34.3 ms | 322 ms | 0 |
| NVIDIA | 1080p60 | 60 | 5.8% | 21.2 ms | 153 ms | 0 |
| Intel | 1080p60 | 60 | 5.2% | 18.0 ms | 276 ms | 0 |
| NVIDIA | 4K30 | 30 | 6.0% | 35.7 ms | 200 ms | 0 |
| Intel | 4K30 | 30 | 7.1% | 34.4 ms | 773 ms | 0 |

上述采样仅获取和释放输出帧，不含宿主 UI 合成和实际显示。每组单次短采样，不能用于推断长时间功耗或保证无掉帧。未物理拔卡、重置驱动或测试 Windows ARM64 实机。

## 复测

按 [README](../README.md) 设置 DLL 和 `MEDIAKIT_MPV_DLL`。从仓库根目录运行，测试程序放在 ANGLE DLL 旁。运行压力测试前确认 ffmpeg 可用。

```powershell
$dir = Split-Path $env:MEDIAKIT_MPV_DLL
$exe = Join-Path $dir 'videoout.test.exe'
go test -c -o $exe ./videoout
if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
& $exe '-test.v' '-test.run=^TestWindows' '-test.timeout=90s'
if ($LASTEXITCODE -ne 0) { throw 'Test failed' }
$env:MEDIAKIT_STRESS_CLIP = Join-Path $dir 'stress-1080p60.mp4'
ffmpeg -f lavfi -i testsrc2=size=1920x1080:rate=60 -t 11 -c:v libx264 -preset veryfast -crf 25 -pix_fmt yuv420p $env:MEDIAKIT_STRESS_CLIP
if ($LASTEXITCODE -ne 0) { throw 'Fixture generation failed' }
& $exe '-test.v' '-test.run=^TestWindowsDualStress$' '-test.timeout=180s'
```
