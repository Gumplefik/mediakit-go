# 第二层（可靠性）计划

状态：2026-12-11 获批。T0（原型验证）已完成，结果见第七节；决定 5 的具体做法和关闭流程根据 T0 做了调整。

依据：`README.md`、`docs/OVERVIEW.md`、`docs/plans/2026-12-10-mediakit-port-report.md`（"For layer 2"）、`docs/review/2026-12-11-code-review.md`、`video/` 与 `internal/` 的代码，以及 `/opt/local/include/mpv/render.h`。

---

## 一、核心决定（请先看这一节）

### 决定 1：第二层不改 `video/`，也不套在 `VideoOutput` 外面，而是写一个"加固版"的渲染输出，放在新包 `videoout/`

**结论先说：** 第一层 `video/` 一行不动，继续作为"和 media_kit 一样"的参考实现（golden 照常跑）。第二层新建包 `github.com/Gumplefik/mediakit-go/videoout`，自己做纹理和调度，复用的是仓库根目录 `internal/` 里已有的原生绑定（`internal/cgl`、`internal/cv`、`internal/cf`、`internal/libmpv`）和 `video` 的公开名字（`LoadLibMPV`、`LoadedLibMPV`、`MPVHandle`）。

**为什么不能"包一层"：** 任务要求的几件事，都发生在 `video/internal/texture` 的函数**内部**，外面够不着：

| 要求 | 需要改的位置 | 从外面能不能做 |
|---|---|---|
| 2. 失败返回错误 | `CreateTextureHW` 在 `video/internal/texture` 里，公开的只有走 `exit` 处理器的 `NewTextureHW` | 只能靠进程级的 `SetExitHandler`，原因还丢了 |
| 3. 渲染失败时降级 | `TextureHW.Render` 忽略 `mpv_render_context_render` 的返回值，GL 错误只打日志 | 不能 |
| 4. 纹理缓存泄漏 | 要在 `createPixelBuffer` 里 `CVOpenGLTextureCacheFlush`，缓存指针不导出 | 不能 |
| 6. fence | 要在 `Render` 的 `glFlush` 处加，GL 上下文不导出 | 不能 |
| 8. 每帧 main.Sync、渲染线程读属性 | 写在 `VideoOutput._updateCallback` 里 | 不能 |
| 1. 等待关闭 | `VideoOutput.closed` 不导出 | 不能 |

如果硬要在 `video/` 里改，这些都是**行为改动**（多一次 flush、多一个 fence、检查返回值），会让 8 份 golden 变化，或者得在忠实移植里加一堆"第二层开关"。两种都违背第一层"和上游一致"的定位。

**代价：** 纹理部分要另写一份（估计 HW 约 450 行、SW 约 200 行，比第一层少，因为不需要模拟 Swift 的 ARC 和 trace）。逻辑照抄第一层已经验证过的步骤（像素格式属性、FBO 绑定、bgr0 等），只加可靠性相关的改动。

**T0 补充：** 控制 goroutine 用的是弱客户端（`mpv_create_weak_client`）。宿主没调用 `Close` 就销毁 mpv 时，弱客户端会收到 `MPV_EVENT_SHUTDOWN`，第二层借这个机会先释放 render context，mpv 就不会 abort（见第七节第 3 条）。

**备选方案（不推荐）：** 在 `video/internal/texture` 里加几个默认关闭的选项（flush、fence、返回渲染状态），由第二层打开。`video/` 的改动约 60 行，golden 不变。缺点是忠实移植里混进了非上游逻辑，而且第 1、8 条仍然要另写调度。

**包名：** `videoout`（类型 `videoout.Output`）。没用任务里举例的 `player`，因为这一层不播放、不加载文件，mpv 句柄仍由宿主持有，它只负责"把 mpv 的画面变成 CVPixelBuffer"。

### 决定 2：不用宿主的主线程，每个输出自带三个 goroutine

第一层（跟上游）要求宿主提供 `Dispatcher`，每帧在 main 上 `Sync` 一次，渲染线程还会调用 `mpv_get_property`。`render.h` 的 Threading 一节（第 72–83 行）明确说：渲染线程不能调用其它 libmpv 函数，也不能等待一个调用 libmpv 的线程，否则会死锁（mpv 用超时化解，表现为卡顿和 `mpv_render_context_render() not being called or stuck`）。每帧等 main 正好违反后一条：只要宿主的 main 在调 `mpv_command` 之类的同步函数，渲染线程就在等它。

所以第二层这样分工：

| goroutine | 做什么 | 调用哪些 mpv 函数 |
|---|---|---|
| 渲染线程（锁定 OS 线程） | 创建/释放 GL 上下文和 render context、渲染、换尺寸 | 只有 `mpv_render_*` |
| 控制 goroutine | 用 `mpv_create_client` 开一个**自己的** mpv 客户端句柄，监听 `video-out-params`，降级时设置 `hwdec`、重开视频 | 普通客户端函数，不在渲染线程上 |
| 通知 goroutine | 调用宿主的 `OnFrame`、`OnPathChange` 回调（合并多次通知） | 无 |

效果：
- 不再需要 `Dispatcher`，第三层不用提供主线程队列。
- 渲染线程从不等别的线程，也不执行宿主代码，所以宿主在回调里调用 `Close` 也不会死锁。
- 第 8 条两个问题都消失（理由就是上面的 render.h 条款）。

### 决定 3：一个 `Close()` 解决关闭顺序

`Close()` 阻塞到全部清理结束才返回：停止渲染 → 释放 render context → 释放缓冲、纹理缓存、GL 上下文 → 销毁自己的客户端句柄。**返回之后宿主调用 `mpv_terminate_destroy` 就是安全的。** 另外提供 `Options.TerminateOnClose`，打开时 `Close` 自己最后调用 `mpv_terminate_destroy`，宿主只需调一次 `Close`。

`Close` 可以重复调用、可以从任何 goroutine 调用（包括回调里）。宿主还拿着的 CVPixelBuffer 不受影响：它们是独立的引用计数对象，`Close` 之后仍然有效，宿主照常 `CFRelease`。

### 决定 4：降级规则

```
Open:  HW 创建 ──成功──▶ 用 HW
          │失败
          ▼
       SW 创建 ──成功──▶ 用 SW（回调 OnPathChange(SW, 原因)）
          │失败
          ▼
       返回 ErrNoRenderer（包着两条路径各自的原因）

播放中: HW 连续 3 帧渲染失败 ──▶ 换成 SW（同上）
        SW 连续 3 帧渲染失败 ──▶ 输出进入"失败"状态，回调 OnPathChange(None, 原因)
```

"渲染失败"的判定：`mpv_render_context_render` 返回负数、渲染后 `glGetError` 非零、FBO 不完整、`CVOpenGLTextureCacheCreateTextureFromImage` 或 `CVPixelBufferCreate` 失败、fence 等待超时（1 秒）。连续 3 次是为了不因偶发一帧出错就降级；成功一帧计数清零。

播放中换路径的细节：mpv 规定一个核心同时只能有一个 render context，而且释放正在使用的 render context 会让视频停掉（render.h 第 118–121 行）。所以顺序是：渲染线程释放 GL 的 render context → 创建 SW 的 → 控制 goroutine 把 `hwdec` 改成 `videotoolbox-copy`，再重新打开视频轨道。T0 验证了做法：释放之前记下 `vid` 的值，释放后 mpv 会把它改成 `no`，创建新的 render context 后再设回原值。`video-reload` 命令在这种情况下不起作用。

第三层收到 `OnPathChange(None, err)` 或 `Open` 返回 `ErrNoRenderer` 时，切到它自己的 CPU 路径。

### 决定 5：SW 路径的旋转由第二层在 CPU 上转好，输出和 HW 一样是正的

理由：降级必须对第三层透明。HW 路径输出的画面已经转好了，如果 SW 只"报告旋转角度"，第三层就得在降级时改变显示方式，两条路径行为不一致。

做法：SW 路径按**未旋转**的尺寸让 mpv 渲染到一块中间缓冲（mpv 的 SW 渲染本来就忽略旋转，这样画面正好铺满、没有黑边），再由第二层转 90/180/270 度写进输出的 CVPixelBuffer。
- 只有带旋转的视频才多这一步；不旋转的视频照旧直接渲染进 CVPixelBuffer，零额外开销。
- 开销估计：1080p 一帧 8 MB，分块转置约 2–5 ms，在渲染线程上，不占 main。只出现在"带旋转元数据 + 已经降级到 SW"这种少见组合里。
- **T0 修正：** 只按未旋转尺寸渲染，mpv 0.36 照样会崩（见第七节第 1 条）。所以 SW 路径还要设 `video-rotate=no`，文件的旋转角度改从 `current-tracks/video/demux-rotation` 读。这样 0.36 和 0.42 都不崩，README 里"0.36 请勿关闭硬件加速"的限制也可以去掉。

备选：只报告角度，由第三层用 Metal 变换旋转（mygo 的 scene 支持仿射变换）。零 CPU，但两条路径不一致，第三层要多处理一种情况。

### 决定 6：同步用 fence，不只用 glFlush

`glFlush` 只保证命令**提交**给 GPU，不保证**画完**。同一块 GPU 上，驱动一般会通过 IOSurface 替 Metal 等待 GL，但这不是文档承诺；双显卡时 GL 和 Metal 可能在不同的 GPU 上，更没有保证。读到半帧就是撕裂。

做法：渲染后 `glFenceSync`，在渲染线程上 `glClientWaitSync`（超时 1 秒）等它完成，**然后**才把这块缓冲标成"可读"。消费者拿到的永远是画完的帧。
- 代价是渲染线程多等 GPU 画完的时间（64x48 测试视频不到 1 ms，1080p 估计 1–3 ms）。三缓冲把这部分藏住，main 和消费者都不受影响。任务里会实测并记录。
- 超时算一次渲染失败，计入降级。

### 决定 7：hwdec 和双显卡

- **hwdec：** HW 路径设 `videotoolbox`，SW 路径设 `videotoolbox-copy`，降级时跟着改。`Options.Hwdec` 可以覆盖（例如 `no`）。VideoToolbox 不支持的编码（如这台机器上的 AV1）mpv 会自动退回软解，不用处理。
- **双显卡（这台 MacBookPro16,1 正好是 Intel UHD 630 + Radeon Pro 5300M，可以实测）：**
  1. 保留像素格式里的 `AllowOfflineRenderers` 和 `SupportsAutomaticGraphicsSwitching`，避免一创建 GL 上下文就强制切到独显。
  2. 应用的 `Info.plist` 要加 `NSSupportsAutomaticGraphicsSwitching = YES`。这是打包时的事，记到第三层清单。
  3. **让 GL 和 Metal 用同一块 GPU。** 新增 `Options.GPURegistryID`（第三层传入 Metal 设备的 `registryID`）和运行时的 `SetGPU(id)`：渲染线程用 `CGLSetVirtualScreen` 切到对应的渲染器。不传就由系统决定。只在硬件渲染器之间选；发现当前用的是软件渲染器（T0 显示它也在虚拟屏幕列表里，渲染出来是全黑），算作渲染失败。不一致时也能用（IOSurface 跨 GPU 会自动搬运），只是多一次显存拷贝。
  4. 创建时和每次渲染器变化时记日志（渲染器 ID、名称）。
  5. 测试：播放中由另一个进程创建一个不允许离线渲染器的 GL 上下文，强制系统切到独显，检查本输出继续出帧、像素正确、没有泄漏；再测 `SetGPU` 在两块 GPU 之间来回切。

### 决定 8：日志

`Options.Logger *slog.Logger`（标准库，不加依赖）。为 nil 时什么都不打印。记录：加载的 libmpv 路径（来自 `LoadedLibMPV`）、选了哪条路径、GPU、每次降级和原因、渲染错误（同一错误限频）、换尺寸、关闭的每一步和耗时。

---

## 二、对外 API（草案）

```go
package videoout

type Path int // PathNone, PathHW, PathSW

type Mode int // ModeAuto（HW，失败降级 SW）、ModeHWOnly、ModeSWOnly

type Options struct {
	Mode             Mode
	Width, Height    int           // 都为 0 时跟随视频尺寸；只给一个时另一个跟随视频
	Hwdec            string        // 空：HW 用 videotoolbox，SW 用 videotoolbox-copy
	GPURegistryID    uint64        // 0：系统决定
	Logger           *slog.Logger  // nil：不打印
	OnFrame          func()        // 有新帧；在通知 goroutine 上调用，多次合并为一次
	OnPathChange     func(p Path, cause error) // 降级或失败；同样在通知 goroutine 上
	TerminateOnClose bool          // Close 最后调用 mpv_terminate_destroy
}

var (
	ErrNoRenderer  = errors.New("videoout: no renderer available")   // HW 和 SW 都失败
	ErrClosed      = errors.New("videoout: closed")
	ErrUnsupported = errors.New("videoout: unsupported platform")    // 非 darwin
)

// Open 设置 vo/hwdec，创建 render context，再开启视频轨道。返回时 render
// context 已经就绪（不等第一帧）。必须在宿主 loadfile 之前调用。
// 不需要 Dispatcher，可以在任何 goroutine 上调用。
func Open(h video.MPVHandle, opt Options) (*Output, error)

func (o *Output) CopyPixelBuffer() uintptr // +1 的 CVPixelBufferRef 或 0，任何 goroutine
func (o *Output) Path() Path
func (o *Output) Size() (w, h int)         // 当前输出尺寸
func (o *Output) SetSize(w, h int)         // 0 表示跟随视频
func (o *Output) SetGPU(registryID uint64)
func (o *Output) Err() error               // 失败状态的原因，正常时为 nil
func (o *Output) Close() error             // 返回后可以安全 mpv_terminate_destroy
```

和第一层的区别：没有 `TextureRegistry`、`Dispatcher`、`ResizeFunc`、纹理 ID。第三层只需要"有新帧了"和"取当前帧"两件事。第一层的 `CreateNativeVideoController` 里"只有音频库时报错"的检查（查 `decoder-list` 里有没有 h264）照样保留在 `Open` 里。

---

## 三、逐条对照任务要求

| # | 要求 | 处理 | 在哪个任务 |
|---|---|---|---|
| 1 | 关闭顺序 | 决定 3：`Close()` 阻塞到清理完；可选 `TerminateOnClose` | T5 |
| 2 | exit(1) 变错误 | 新代码不调用 `exitctl`，每一步失败都返回错误并释放已建对象；`SetExitHandler` 对第二层无影响 | T3、T4 |
| 3 | 自动降级 | 决定 4 | T6 |
| 4 | 纹理缓存泄漏 | 换尺寸释放旧缓冲后 `CVOpenGLTextureCacheFlush`；旧缓冲若还被在途的取帧持有，在它释放时再 flush 一次 | T3 |
| 5 | SW 旋转 | 决定 5：输出转正 | T4 |
| 6 | hwdec、双显卡、同步 | 决定 6、7 | T3、T6、T9 |
| 7 | 日志 | 决定 8 | T7 |
| 8 | main.Sync、渲染线程读属性 | 决定 2：两者都去掉，理由是 render.h 的 Threading 条款 | T5 |
| — | 评审遗留 I5、I6（自定义 exit 处理器的泄漏和队列卡死） | 第二层不走 exit 处理器，自然消失；第一层保持原样 | — |

---

## 四、任务

每个任务：先写测试，再实现，跑全部测试，自审一轮，本地提交。**不 push。** 每次提交都检查 `git diff --stat HEAD~1 -- video/` 为空。

**T0　原型验证（一次性，代码放 scratchpad，不进仓库）。** 用 0.42.0 和 v0.7.3 包回答下面几个问题，结果写进本文档的"验证结果"一节。任何一项和上面的决定不符，先停下来告诉你。
1. SW 按未旋转尺寸渲染 `quadrants_rot90.mp4`，画面是否正好铺满；mpv 0.36 是否还会断言崩溃。
2. 播放中释放 GL render context、创建 SW render context、重开视频，能否继续出帧（`vid` 切换和 `video-reload` 各试一次）。
3. `mpv_create_client` 的句柄能否收到 `video-out-params` 变化；它和宿主句柄的销毁顺序。
4. 两块 GPU 的渲染器 ID 和 registry ID；强制切独显后 GL 上下文是否继续工作。
5. fence 等待的实际耗时（64x48 和 1080p）。

**T1　补充原生绑定（只增不改，在根目录 `internal/`）。**
- `internal/cgl`：`glFenceSync`、`glClientWaitSync`、`glDeleteSync`、`CGLSetVirtualScreen`、`CGLGetVirtualScreen`、`CGLDescribePixelFormat`、`CGLQueryRendererInfo`、`CGLDescribeRenderer`、`CGLDestroyRendererInfo`。
- `internal/libmpv`：`mpv_create_client`、`mpv_destroy`、`mpv_render_context_update` 的原始版本（已有就复用）。
- 测试用：`IOSurfaceGetUseCount`、进程内存 `proc_pid_rusage`（`ri_phys_footprint`），放在测试辅助里。
- 这些都是老 API，不会让旧版 libmpv 加载失败；加完后第一层全部测试照跑。

**T2　原生调用层和故障注入。** `videoout/internal/native`：所有原生调用经过一个接口。测试用实现可以让任意一步在第 N 次调用时失败，并记账：每种对象（像素格式、GL 上下文、纹理缓存、CVPixelBuffer、CVOpenGLTexture、FBO、renderbuffer、render context、fence、客户端句柄）创建几次、释放几次。生产实现直接调用 T1 的绑定，没有额外分配。

**T3　HW 渲染器。** 在第一层 `TextureHW` / `TextureGLContext` / `OpenGLHelpers` 的基础上：每一步检查返回值并返回错误、失败时按相反顺序释放、渲染返回状态、fence、换尺寸后 flush 纹理缓存、`CopyPixelBuffer` 用读写锁（不再需要 ARC 模拟）、GPU 选择和渲染器日志。

**T4　SW 渲染器。** 同样的错误处理；旋转视频走"中间缓冲 + 转置"；`CVPixelBufferLockBaseAddress` 失败算渲染失败。转置函数单独做单元测试（4 个角度 × 奇偶尺寸）。

**T5　`Output` 调度。** 三个 goroutine（决定 2）；尺寸规则沿用第一层 `videoSize`（宽高都固定就用固定值，否则读 `video-out-params`，90/270 度交换宽高）；`Open`、`SetSize`、`SetGPU`、`CopyPixelBuffer`、`Close`。渲染线程用 `mpv_render_context_update` 判断是否真有新帧，避免重复渲染。

**T6　降级。** 决定 4 的两种降级、`OnPathChange`、`Err()`；hwdec 跟随路径切换。

**T7　日志。** 决定 8 列出的事件。测试用一个记录型 `slog.Handler` 断言关键事件出现、默认时无输出。

**T8　非 darwin。** `Open` 返回 `ErrUnsupported`，其余方法是空实现。`GOOS=windows`、`GOOS=linux` 的 `go vet` 通过。

**T9　测试（全部用真实 libmpv 0.42.0 和 `testdata/` 里的视频，命令前加 `caffeinate -ims`）。**
- **故障注入矩阵：** HW 创建的每一步（约 8 步）各失败一次 → 降级到 SW、出帧正确、账目平衡；SW 创建每一步失败（在 ModeSWOnly 下，以及 HW 也失败时）→ `ErrNoRenderer`、两条原因都在、账目平衡、goroutine 数回到原值、进程没有退出。播放中 HW 渲染连续失败 → 降级后继续出帧；偶发一次失败 → 不降级；SW 渲染连续失败 → 失败状态。fence 超时 → 计为失败。
- **真实失败：** 同一个 mpv 句柄 `Open` 两次（mpv 只允许一个 render context），第二次干净地返回 `ErrNoRenderer`，第一个不受影响。
- **关闭：** 高帧率播放中，多个 goroutine 不停取帧、同时循环换尺寸，然后 `Close`，接着 `mpv_terminate_destroy`；重复 50 次，没有 abort、没有泄漏。`Close` 在回调里调用、并发调用、重复调用。`TerminateOnClose`。
- **换尺寸循环：** 200 次换尺寸，HW 和 SW 都检查：每块旧 IOSurface 在 flush 后外部引用归零；进程内存不持续增长。
- **旋转：** `quadrants_rot90.mp4` 在 HW 和 SW 上四个象限的颜色和位置一致。
- **矩阵：** 7 种格式两条路径都出帧，并记录 mpv 实际用的 hwdec。
- **双显卡：** 决定 7 第 5 点。
- **竞争和静态检查：** `go test -race ./videoout/...`；`go vet` 在 darwin、windows、linux 下通过。
- **第一层不变：** `go test ./...`、`go test -tags mediakit_trace ./...`、`go test -race ./video` 全部通过，8 份 golden 不改。

**T10　文档。** README 加一节"可靠输出（videoout）"；OVERVIEW 第 1、7、9 节更新状态；写完成报告 `docs/plans/2026-12-11-layer2-report.md`。

---

## 五、libmpv 打包要求（记录）

要求：随应用分发的 libmpv 必须把 FFmpeg 作为独立的动态库提供（libavformat、libavcodec、libswresample），这样应用可以直接调用 FFmpeg，不必再带一份。

**README 推荐的 media_kit 预编译包 v0.7.3（`libmpv-libs_v0.7.3_macos-universal-video-default`）满足这个要求。** 用上一轮会话留下的包核对（`otool`）：
- 包里有 `libavcodec.dylib`、`libavformat.dylib`、`libswresample.dylib`，还有 `libavutil`、`libavfilter`、`libswscale`，都是独立的动态库；构建脚本 `nix/packages/mk-pkg-ffmpeg/meson.build` 里也是 `--enable-shared`。
- `libmpv.dylib` 通过 `@rpath/libavcodec.dylib` 等引用它们，安装名同样是 `@rpath/...`。应用加载同一个目录里的这几个文件，就和 mpv 用的是同一份 FFmpeg。
- FFmpeg 版本是 6.0（libavcodec 60、libavformat 60、libswresample 4）。应用直接调用时要按这个 ABI 写；文件名不带版本号，所以换包升级时要一起核对版本。
- LGPL（`default` 版）。

需要注意（不阻塞第二层）：这个包是 mpv 0.36.0，比开发机的 0.42.0 老，第二层的测试会对它也跑一遍（T0 和 T9 的矩阵）。

---

## 六、留给第三层

- `Info.plist` 加 `NSSupportsAutomaticGraphicsSwitching`。
- 把 Metal 设备的 `registryID` 传给 `Options.GPURegistryID`，Metal 设备变化时调用 `SetGPU`。
- `OnFrame` 里只做"标记需要重绘"，渲染时调用 `CopyPixelBuffer`，用完 `CFRelease`；作为 `scene.Surface.Native`（`SurfaceBGRA`）交给 mygo。
- `Open` 返回 `ErrNoRenderer` 或收到 `OnPathChange(PathNone, …)` 时，切到 mygo-mpv 现有的 CPU 路径。
- 关闭：先 `Close()`，再 `mpv_terminate_destroy`（或打开 `TerminateOnClose`）。
- 在 mygo 的 Metal 渲染里测一次 fence 是否足够（第二层只能用 CPU 读回验证）。

## 七、验证结果（T0，2026-12-11）

原型代码在 scratchpad 的仓库副本里（`proto/`），没有进仓库。环境：MacBookPro16,1（Intel UHD 630 + AMD Radeon Pro 5300M），macOS 15.8.3。libmpv 用了两份：MacPorts 0.42.0，和 media_kit v0.7.3 包（mpv 0.36.0、FFmpeg 6.0）。

**1. SW 旋转：决定 5 的结论不变，做法要改。**
- 0.42：按未旋转尺寸（64x48）渲染 `quadrants_rot90.mp4`，画面铺满、方向正（红绿/蓝白），没有黑边。
- 0.36：按未旋转尺寸渲染**照样会崩**，进程 abort（`mp_image_crop` 断言失败）。所以只换渲染尺寸不够。
- 可行的办法：SW 路径设 `video-rotate=no`。两个版本都不崩，渲染出来是未旋转的画面，铺满。这时 `video-params/rotate` 和 `video-out-params/rotate` 都变成 0，文件本来的旋转角度改从 `current-tracks/video/demux-rotation` 读，两个版本都能读到 270。
- 所以 SW 路径的做法是：设 `video-rotate=no` → 控制 goroutine 读 `demux-rotation` → 按未旋转尺寸渲染 → 第二层在 CPU 上转正。HW 路径不设 `video-rotate`，降级到 SW 时才设上。代价：SW 路径下宿主自己设的 `video-rotate` 会被覆盖，这一点写进文档。

**2. 播放中换 render context：可行。**
- 释放 GL 的 render context 后，mpv 会把 `vid` 自动改成 `no`。所以要在释放**之前**记下 `vid` 的值，创建 SW 的 render context 之后再设回去。这样做之后，0.42 和 0.36 都能继续出帧，三种颜色都轮到了。
- 只"先设 `no` 再设回"不行，因为释放之后读到的值已经是 `no`。`video-reload` 命令在这种情况下返回错误，不用它。
- HEVC 文件的 `hwdec-current` 先是 `videotoolbox`，降级后变成 `videotoolbox-copy`，和决定 7 一致。

**3. 自己的客户端句柄：可行，还多得到一层保护。**
- 用 `mpv_create_weak_client`（弱引用）比 `mpv_create_client` 合适：宿主用 `mpv_destroy` 释放最后一个句柄时，弱客户端不会让 mpv 核心继续活着。
- 能收到 `video-out-params` 的变化通知，但通知很频繁，而且中途读到的值可能是半更新的（例如 `0x48`、`96x48@270`）。实现时要一次读整个节点，并按值去重，不要分开读各个字段。
- **新发现，加进设计：** 宿主没有先调 `Close`、直接 `mpv_terminate_destroy` 或 `mpv_destroy` 时，我们的弱客户端会收到 `MPV_EVENT_SHUTDOWN`。在这时释放 render context（GL 和 SW 都一样），然后销毁客户端句柄，mpv 就不会 abort，宿主那边的调用大约 0.2 秒后正常返回。0.42 和 0.36 都验证过。所以即使宿主顺序弄错，也不会崩。`Close` 仍然是推荐的用法。

**4. 双显卡：**
- CGL 列出三个渲染器：Intel（registry `0x1000006da`）、AMD（`0x100000737`）和 Apple Software Renderer。前两个 registry ID 和 `ioreg` 里 GPU 的 id 一致，也就是 Metal 的 `registryID`，所以"按 registry ID 选 GPU"可以直接对上。
- 像素格式有 3 个虚拟屏幕，**其中一个是软件渲染器**，尽管设了 `Accelerated`。切到它时渲染不报错，但画面全黑。所以：选 GPU 时只考虑硬件渲染器；如果发现当前渲染器不是硬件的，算作渲染失败，计入降级。
- 播放中用 `CGLSetVirtualScreen` 在 Intel 和 AMD 之间来回切了两轮，每次都立刻正常出帧、颜色正确。
- **从核显出发再测一次（同日，你切回核显后）：** 开始时屏幕由 Intel 驱动，AMD 是离线状态。
  - 我们的上下文（允许离线渲染器）创建后，屏幕仍在 Intel 上，说明它不会把系统拉到独显。我们的上下文也落在 Intel 上。
  - 另一个进程创建一个不允许离线渲染器的上下文并保持 6 秒。那个上下文落在了 AMD 上，但屏幕始终留在 Intel，系统没有真正切换显卡。可能是因为这个进程不是有窗口的 GUI 应用。在这段时间里，我们的上下文一直留在 Intel 上，每帧都正常、颜色正确。
  - 结论：离屏的 GL 上下文不会跟着屏幕换 GPU，会一直留在创建时的那块上。所以显卡切换不会打断渲染；它的影响是 GL 和 Metal 可能各在一块 GPU 上，IOSurface 要跨 GPU 拷贝。这正是 `GPURegistryID` 和 `SetGPU` 要解决的，第三层在 Metal 设备变化时调用 `SetGPU` 即可。
  - 仍然没有测到"屏幕真的切换显卡"那一刻。要触发它，可能需要一个请求独显的 GUI 应用，写进 T9 的手动测试项。

**5. fence 的代价：很小。**
- AMD，1920x1080 输出，60 帧取中位数：只 `glFlush` 约 0.26 ms，fence 加等待约 0.33 ms，`glFinish` 约 0.34 ms。每帧多大约 0.07 ms，而且是在渲染线程上。fence 等待返回的是 `GL_CONDITION_SATISFIED`。
