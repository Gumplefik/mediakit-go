# 第三层计划：把 videoout 接进 mygo-mpv

- 日期：2026-12-12
- 状态：已确认（2026-12-12），进行中
- 前置：第二层 `videoout` 完成（main `8c1ffbf`），留给第三层的事见 [第二层报告第八节](2026-12-11-layer2-report.md)。

## 一、目标

mygo-mpv 现在用 mpv 的软件渲染（`bgr0` 写进 CVPixelBuffer），1080p 播放 CPU 约 60%。第三层把它的渲染部分换成 `videoout`：

- 平时走 HW 路径（OpenGL 渲染进 IOSurface，Metal 零拷贝显示），CPU 应明显下降；
- HW 出问题时 `videoout` 自己降级到 SW，mygo-mpv 不用管；
- 两条路都不行时，引擎进入 `Failed`，和现在渲染失败时一样。

mygo 的引擎接口（`ui/video/engine`）不变，mygo 不改，listening-mcp 不改。

## 二、现状（只读调研的结果）

**mygo 这边**
- 引擎接口：`Frame(t) (Picture, changed, ok)`、`SetWake`、`State`、`Size`、播放控制、`Close`。`Picture.Surface` 是 `SurfaceBGRA`，`Native` 是 CVPixelBufferRef，Metal 用 `CVMetalTextureCache` 包成纹理，不拷贝；CPU 渲染器调 `Picture.RGBA`。
- Metal 设备由 `MTLCreateSystemDefaultDevice` 创建一次，之后不换，也没有把设备或 `registryID` 告诉引擎的接口。

**mygo-mpv 这边**
- `mpvEngine` 自己创建 mpv 句柄（`hwdec=auto-copy` 等选项），有一个事件 goroutine 读观察的属性，一个渲染 goroutine 用软件渲染接口写进 `cv.Pool` 的缓冲，`Frame` 交出最新一帧。
- 它有自己的一套 purego 绑定（`internal/libmpv`、`cf`、`cgl`、`cv`），`libmpv.Load` 不报告最终用的是哪个文件。

**videoout 的输出正好对得上**：32BGRA、IOSurface 支持、带 Metal 兼容标记的 CVPixelBuffer，`CopyPixelBuffer` 给 +1 引用。

## 三、主要决定

1. **mygo-mpv 的渲染 goroutine 整个换成 videoout，不保留自己的软件渲染作为第三条路。**
   - videoout 的 SW 路径做的就是 mygo-mpv 现在做的事（软件渲染进 CVPixelBuffer、补 alpha），还多了旋转。两条都失败时再起一个一样的软件渲染，大概率也失败；而且一个 mpv 核心只能有一个 render context，`vid` 也已被摘掉。
   - 所以 `Open` 返回 `ErrNoRenderer` 或收到 `OnPathChange(PathNone, …)`：引擎记下错误、暂停 mpv（沿用现在的 `halt`），`State` 返回 `Failed`。
   - 这改了第二层报告里"切到 mygo-mpv 现有 CPU 路径"的说法，文档一起更新。

2. **GPU：mygo-mpv 自己取默认 Metal 设备的 `registryID`。**
   - mygo 用的是 `MTLCreateSystemDefaultDevice`，进程里再调一次拿到的是同一块 GPU。读它的 `registryID` 传给 `Options.GPURegistryID`，GL 和 Metal 就在同一块 GPU 上。
   - mygo 运行中不换设备，所以不需要 `SetGPU`。将来 mygo 支持换设备、并通知引擎时再接。

3. **libmpv 只加载一份。** mygo-mpv 的 `libmpv.Load` 记下绑定成功的路径，引擎创建时把这个路径传给 `video.LoadLibMPV`。两套绑定 dlopen 同一个文件，拿到的是同一份库。

4. **hwdec 交给 videoout。** 去掉 mygo-mpv 默认选项里的 `hwdec=auto-copy`，由 videoout 按路径设置（HW：`videotoolbox`；SW：`videotoolbox-copy`）。

5. **尺寸从帧上取。** `Picture.W/H` 用发布的缓冲的尺寸；`Size()` 先用 `videoout.Size()`，还没有帧时退回 `dwidth/dheight`。这样旋转过的视频（例如 rot90）报告的是转正后的尺寸，两条路径一致。

6. **关闭顺序**：`closing` → 事件 goroutine 退出 → `out.Close()` → `TerminateDestroy`。不用 `TerminateOnClose`，因为 `Media` 的方法要靠 `hmu` 保护句柄，销毁仍由引擎自己做。最后一帧仍按现在的方式，等 mygo 不再显示它的 surface 时再释放（`runtime.AddCleanup`）。

7. **依赖**：mygo-mpv 的 `go.mod` 加 `github.com/Gumplefik/mediakit-go`，开发时用 `replace => ../mediakit-go`（和它引用 mygo 的方式一样）。

8. **日志**：`Options.Logger` 先传 nil。mygo-mpv 现在没有日志接口，要的话另开一项。

9. **新增诊断**：`Stats` 加 `Path`（HW/SW）和降级原因，方便在应用里确认走的是哪条路。

## 四、任务

**T0 验证（原型放 scratchpad，不进仓库）**
- mygo 的 Metal 渲染器能直接显示 videoout HW 路径的缓冲（`CVMetalTextureCache` 接受、颜色和方向正确）。
- `MTLCreateSystemDefaultDevice().registryID` 和 videoout 选中的 CGL 渲染器一致。
- 用 `examples/play` 粗看一次有没有撕裂或半帧（检验 fence 对 Metal 读者是否足够）。
- 任何一项不通过就停下来报告，再改计划。

**T1 libmpv 路径**：`internal/libmpv` 记录并导出绑定的路径；引擎创建时调 `video.LoadLibMPV(path)`；测试两边报告的是同一个文件。

**T2 换渲染**：删掉 `frame_darwin.go` 里的渲染 goroutine，改用 `videoout.Open`。
- `OnFrame`：第一次把引擎标成 ready，然后调 mygo 的 wake。
- `Frame`：有新帧时 `CopyPixelBuffer`，释放上一帧，`changed=true`；`RGBA` 仍然锁缓冲读出。
- `OnPathChange(PathNone)` 和 `Open` 失败走 `fail`。
- 去掉 `hwdec=auto-copy`。

**T3 尺寸和 Stats**：按决定 5、9 实现。

**T4 测试**
- 现有测试照样通过：`engine_test`、`matrix_test`、`tracks_test`、`subtitles_test`、`frame_darwin_test`（按新实现改写）。
- 新测试：默认走 HW；强制 SW（测试开关）画面正确；运行中降级后继续出帧、`Stats.Path` 变成 SW；两条都失败时 `State` 是 `Failed`、mpv 暂停；rot90 文件的尺寸是转正的；关闭后没有泄漏；`Close` 可以在 wake 回调里调用。
- vet 在 darwin、windows、linux 上干净（非 darwin 仍然是 `ErrUnsupported`）。

**T5 清理**：删掉不再使用的绑定（`cv.Pool` 等）；更新 mygo-mpv 和 mediakit-go 的文档（含 OVERVIEW 里第二层"未开始"这个过时状态）。

**T6 手动验证（`examples/play`，需要你看画面）**
- CPU 对比：同一个 1080p 文件，现在的 SW 和新的 HW 各播 1 分钟。
- 4K HEVC 10-bit、带旋转的手机视频。
- 撕裂或半帧（fence）。
- 双显卡：接外接显示器、拖动窗口；长时间播放（1 小时）。

## 五、不在这一层做

- 接入 listening-mcp（按"先单独验证、再接应用"的规则，等这一层验证完再说）。
- `Info.plist` 的 `NSSupportsAutomaticGraphicsSwitching`（属于应用打包，接 listening-mcp 时一起做）。
- Windows、Linux。
- 改 mygo（包括让 mygo 通知引擎换了 Metal 设备）。
- 合并 mygo-mpv 和 mediakit-go 重复的 purego 绑定（可以以后再做，不影响功能）。

## 六、需要你确认的

1. 这一层要改 mygo-mpv（之前的规则是不碰它）。mygo 和 listening-mcp 仍然不碰。
2. 决定 1：两条路径都失败时直接 `Failed`，不保留 mygo-mpv 自己的软件渲染。
3. mygo-mpv 在 `main` 上直接做、本地提交、不 push，和前两层一样。

## 七、T0 结果（2026-12-12）

原型在 scratchpad 的 mygo-mpv 副本里（把 `frame_darwin.go` 的渲染 goroutine 换成 `videoout`，去掉 `hwdec=auto-copy`），没有进任何仓库。环境：MacBookPro16,1（Intel UHD 630 + AMD Radeon Pro 5300M），macOS 15.8.3，MacPorts libmpv 0.42。

**1. mygo 的 Metal 渲染器能直接显示 videoout 的缓冲：通过。**
- 用 mygo 的 `render.Still`（`Renderer: GPU`，走真实的 Metal 渲染器和 `CVMetalTextureCache`）渲染 `ui.Video`，与直接从 CPU 读同一个缓冲的结果对比。
- HW 和 SW 两条路径、`quadrants.mkv` 和 `quadrants_rot90.mp4` 两个文件，四个象限的颜色全部一致；rot90 文件两条路径都是转正后的 48x64。

**2. GPU 一致：通过。**
- `MTLCreateSystemDefaultDevice().registryID` 是 `0x100000737`（AMD），传给 `GPURegistryID` 后 videoout 选中的也是 AMD（"AMD Radeon Pro 5300M OpenGL Engine"）。GL 和 Metal 在同一块 GPU 上，没有跨 GPU 拷贝。
- 在这台机器上，未打包的进程里默认 Metal 设备是独显。

**3. 撕裂和半帧：没有发现。**
- 1080p60 的测试片，每帧换一种纯色（红、绿、蓝轮换）。播放 15 秒，同时用 Metal 渲染约 1260 次，每次取 15 个点。
- HW 和 SW 都是：0 次混色、0 次偏色。三种颜色出现次数基本相同（HW 415/427/420）。mpv 15 秒渲染约 840 帧（约 56 帧/秒），丢 1 到 5 帧。
- 说明 fence 对 Metal 读者够用。人眼看窗口留到 T6。

**4. CPU 粗测（`examples/play`，1080p30 testsrc2 H.264，无音轨，窗口 640x480，取 20 秒平均，100% 等于一个核）：**

| 版本 | CPU |
|---|---|
| 现在的 mygo-mpv（软件渲染） | 63% |
| 原型，HW 路径（默认） | 37% |
| 原型，强制 SW 路径 | 65% |

HW 路径少了约 40%。SW 路径和现在基本相同，符合预期（做的是同一件事，外加一遍补 alpha）。更细的对比留到 T6。

**对后面任务的影响**
- mygo-mpv 的 `internal/cv` 在第一次 `NewPool` 时才绑定符号；换掉 `cv.Pool` 后要显式绑定（T2）。
- `render.Still` 第一两次渲染时播放器还没把帧交出来，测试要重试到出现画面为止。
- 现有的 `frame_darwin_test.go` 依赖旧实现的 `getBuffer` 钩子，T4 要按新实现改写。
- 结论：计划不用改，按 T1 开始。
