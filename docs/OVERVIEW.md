# mediakit-go 说明

这份文档说明三件事：做这个仓库的原因、到目前为止做了什么、仓库里每部分代码的作用。读者包括人和代码审核 agent。

## 1. 背景

listening-mcp 是一个桌面应用，视频播放走的是 mygo 的 `ui/video`。它在 macOS 上用 AVFoundation，Windows 上用 Media Foundation，Linux 上用 GStreamer。系统框架播不了的格式就放不出来，比如 MKV、HEVC 10-bit、DTS。

对策是把 libmpv 接进来作为第二个播放引擎。难点在于怎么把 mpv 解出的画面高效地交给 mygo 去渲染。整个方案分三层：

| 层 | 内容 | 状态 |
|---|---|---|
| 第一层 | 把 [media_kit](https://github.com/media-kit/media-kit)（Flutter 的 libmpv 播放器）的原生渲染核心逐行翻译成 Go，不改内容、不改功能 | **本仓库，macOS 已完成** |
| 第二层 | 可靠性：渲染失败时降级到软件路径、内存泄漏、关闭顺序、同步、hwdec 选择、双显卡、日志 | **本仓库 `videoout/`，macOS 已完成** |
| 第三层 | 接到 mygo 的视频引擎接口（`scene.Surface` / CVPixelBuffer） | **mygo-mpv，macOS 已完成**（还没接入 listening-mcp） |

第一层做到"和 media_kit 一样"，所以 media_kit 自身已知的问题在这里都原样保留，留给第二层处理（见第 7 节）。

## 2. 到目前为止做了什么

1. **软件渲染（方案 A），在 mygo-mpv 里完成。**
   - `github.com/Gumplefik/mygo-mpv` 用 mpv 的软件渲染接口输出 `bgr0`，再补 alpha，交给 mygo。
   - 原来输出 `bgra`，会触发 zimg 的预乘和反预乘，CPU 很高。改成 `bgr0` 后，CPU 从约 120% 降到约 60%（100% 等于一个核）。
   - 字幕关掉（`sid=no`），交给应用自己画。
2. **调研 media_kit。** media_kit 的版本是 commit `16ea556`，调研写在 [`docs/research/media_kit_research.md`](research/media_kit_research.md)，内容包括：
   - macOS、Windows、Linux 三个平台的渲染流程、缓冲和线程模型；
   - 已知问题；
   - 全部原生调用清单。
3. **移植计划。** 写在 [`docs/plans/2026-12-10-mediakit-port.md`](plans/2026-12-10-mediakit-port.md)：13 个任务，每个 Swift/Dart 文件对应哪个 Go 文件，允许哪些"机械翻译"式的偏离。
4. **移植。** 按任务逐个实现。每个任务都经过规格和质量两轮审核，最后整体审核一次，总结在 [`docs/plans/2026-12-10-mediakit-port-report.md`](plans/2026-12-10-mediakit-port-report.md)。
5. **独立成仓库。**
   - 原来放在 mygo-mpv 的 `pkg/mediakit`，后来搬到本仓库，整理成 `video/` 和 `internal/`。
   - 计划和报告写于搬家之前，里面的路径还是 `pkg/mediakit/...`，对应关系是 `pkg/mediakit/X` 对应本仓库的 `video/X`；之后 `video/` 又拆成了几个包，文件位置见第 4 节。
   - 计划和报告里的 `TraceStart` 等函数现在叫 `trace.Start` 等，在 `internal/trace` 里。
6. **第二层（可靠性），新包 `videoout/`。** 计划在 [`docs/plans/2026-12-11-layer2-reliability.md`](plans/2026-12-11-layer2-reliability.md)，结果在 [`docs/plans/2026-12-11-layer2-report.md`](plans/2026-12-11-layer2-report.md)。第 7 节列出的问题都在 `videoout` 里解决了，`video/` 没有改动。
7. **第三层，在 mygo-mpv 里。** mygo-mpv 的引擎改用 `videoout` 渲染：平时走 HW 路径，mygo 的 Metal 直接显示 IOSurface，不拷贝。计划在 [`docs/plans/2026-12-12-layer3-mygo-adapter.md`](plans/2026-12-12-layer3-mygo-adapter.md)，结果在 [`docs/plans/2026-12-12-layer3-report.md`](plans/2026-12-12-layer3-report.md)。

## 3. 目录

| 路径 | 内容 |
|---|---|
| `videoout/` | 第二层：`Output`（HW/SW 渲染器、自动降级、关闭顺序、日志）。测试里有故障注入和对象账本（`natives_darwin_test.go`） |
| `video/` | 对外的公开包 `video`：VideoOutput 编排层（Manager、Output、Controller、配置），并用类型别名和包装函数重新导出下面各包的公开名字。文件和 media_kit 一一对应，见第 4 节 |
| `video/internal/texture/` | 纹理层：TextureHW、TextureSW 及其像素缓冲上下文、OpenGLHelpers、SafeResizableTexture、SwappableObjectManager，以及带调用记录的原生调用包装 |
| `internal/dispatch` | 主线程队列替身（`Dispatcher`、`SerialQueue`）和移植的 `Worker` |
| `internal/mpvhelpers` | 移植的 MPVHelpers 和 MPVVideoOutParams |
| `internal/exitctl`、`internal/arc`、`internal/geom` | Swift 运行时的替身：可替换的退出处理和 Swift 陷阱、ARC 引用计数、CGSize |
| `internal/testutil` | 各包共用的测试辅助 |
| `video/testdata/trace/` | 8 份参考调用序列（golden）。由人照着 Swift 源码手写，另一位审核者也独立从源码推导过一遍 |
| `internal/libmpv` | libmpv 的 purego 绑定，以及动态库加载 |
| `internal/cf` | CoreFoundation 绑定（CFDictionary、CFRelease 等） |
| `internal/cgl` | CGL 和 OpenGL 绑定 |
| `internal/cv` | CoreVideo 绑定（CVPixelBuffer、CVOpenGLTextureCache） |
| `internal/trace` | 调用记录器。只有用 `mediakit_trace` 标签编译时才记录，否则是空函数 |
| `testdata/` | 测试视频，说明见 `testdata/README.md` |
| `docs/` | 调研、计划、报告和本文档 |

不需要 cgo，所有原生调用都通过 [purego](https://github.com/ebitengine/purego)，`go.mod` 里只依赖它一个。

## 4. 与 media_kit 的文件对应

| media_kit | Go（相对仓库根目录） | 作用 |
|---|---|---|
| `VideoOutputManager.swift` | `video/video_output_manager_darwin.go`（非 darwin 平台用 `video_output_manager_stub.go`） | 按 mpv handle 管理多个 VideoOutput |
| `VideoOutput.swift` | `video/video_output_darwin.go` | 一路视频输出：选 HW 或 SW 纹理、处理尺寸、通知新帧 |
| `Worker.swift` | `internal/dispatch/worker.go` | 一条专用线程，串行执行重活 |
| `SafeResizableTexture.swift`、`ResizableTextureProtocol.swift` | `video/internal/texture/` 的 `safe_resizable_texture_darwin.go`、`resizable_texture_darwin.go` | 给 resize 和 render 加锁 |
| `SwappableObjectManager.swift` | `video/internal/texture/swappable_object_manager.go` | 三缓冲轮换 |
| `TextureHW.swift`、`gl/OpenGLHelpers.swift`、`gl/TextureGLContext.swift` | `video/internal/texture/` 的 `texture_hw_darwin.go`、`opengl_helpers_darwin.go`、`texture_gl_context_darwin.go` | 硬件路径：OpenGL 渲染到 IOSurface 支撑的纹理 |
| `TextureSW.swift`、`TextureSWContext.swift` | `video/internal/texture/` 的 `texture_sw_darwin.go`、`texture_sw_context_darwin.go` | 软件路径：mpv 的 SW 接口写进 CVPixelBuffer |
| `MPVHelpers.swift`、`MPVVideoOutParams.swift` | `internal/mpvhelpers/` 的 `mpv_helpers.go`、`mpv_video_out_params.go` | 错误检查，读取 `video-out-params` |
| `VideoOutputConfiguration.swift` | `video/video_output_configuration.go` | 输出配置（宽、高、是否硬件加速） |
| Dart `real.dart`（NativeVideoController）、`platform_video_controller.dart` | `video/` 的 `native_video_controller.go`、`video_controller_configuration.go` | 设置 `vo`、`hwdec`、`vid`，创建输出，跟随视频尺寸和旋转 |
| Dart `query_decoders.dart` | `video/query_decoders.go` | 查询解码器 |
| Flutter 的 TextureRegistry 和 method channel | `video/registry.go`、`internal/dispatch/dispatcher.go` | 宿主接口：注册纹理、通知新帧、主线程队列 |

辅助代码：
- `internal/arc`：引用计数，代替 Swift 的 ARC。
- `internal/exitctl`：可替换的退出处理。
- `video/internal/texture/natives_darwin.go`：所有原生调用的包装，带调用记录。
- `internal/geom/size.go`、`video/video_size.go`：尺寸计算。
- `video/api.go`、`video/api_darwin.go`：把内部包的公开名字重新导出，`video` 的对外 API 与拆分前相同。

## 5. 功能

### 5.1 两条渲染路径（macOS）

- **硬件路径（`TextureHW`）。** 每个 VideoOutput 有自己的 CGL 上下文（OpenGL 3.2 Core）。帧缓冲用的是 32BGRA 的 CVPixelBuffer，背后是 IOSurface，从 CVOpenGLTextureCache 拿到 `GL_TEXTURE_RECTANGLE` 纹理，绑到 FBO。mpv 用 OpenGL 渲染接口画进 FBO，之后 `glFlush`。三块缓冲轮换。配合 `hwdec=videotoolbox` 时可以零拷贝解码。
- **软件路径（`TextureSW`）。** mpv 的 `MPV_RENDER_API_TYPE_SW` 直接写进 CVPixelBuffer，同样三块缓冲轮换。
- **路径选择。** 由 `VideoOutputConfiguration.enableHardwareAcceleration` 决定，和 media_kit 一样。

两条渲染路径的 `hwdec` 都默认设为 `auto`，也可以通过配置指定。测试矩阵中的 HEVC 和 VP9 文件在 SW 路径实测选用了 `videotoolbox-copy`。

两条路径输出的都是 CVPixelBufferRef（+1 引用），可以直接交给 Metal 或 mygo。

### 5.2 典型调用流程

```go
// 使用创建宿主句柄时所用的同一份 libmpv。
// 指定路径后只尝试这些路径，不回退到系统默认库。
if err := video.LoadLibMPV(libmpvPath); err != nil {
    return err
}
mgr := video.NewVideoOutputManager(registry, hostDispatcher, video.OnVideoOutputResize)

// 在平台主队列外调用。hostHandle 是宿主持有的已初始化句柄地址。
ctl, err := video.CreateNativeVideoController(
    video.MPVHandle(hostHandle), video.NewVideoControllerConfiguration(), mgr,
)
if err != nil {
    return err
}

// mpv 的 video-params 变化时，在平台主队列外调用：
ctl.OnVideoParams(dw, dh, rotate)

// 有新帧时 registry.TextureFrameAvailable(id) 被调用，宿主再调用：
pb := texture.CopyPixelBuffer()                 // CVPixelBufferRef，用完 CFRelease

ctl.Dispose()                                   // 纹理在后台关闭，之后才能 mpv_terminate_destroy
```

宿主实现 `TextureRegistry`（Register / Unregister / TextureFrameAvailable）以及将工作派发到平台主队列的 `Dispatcher`（Async / Sync）。`video.NewSerialQueue()` 提供独立的 OS 线程队列，可用于测试或无需 AppKit 主线程的宿主实现。

### 5.3 线程模型

| 线程 | 做什么 |
|---|---|
| main（`Dispatcher`） | 注册和注销纹理、创建 SW 的 render context、同步通知新帧和尺寸变化 |
| worker（每个 VideoOutput 一条，锁定 OS 线程） | 创建 HW 纹理和 GL 上下文、render、resize |
| 宿主的消费线程 | 调用 `CopyPixelBuffer` 取当前帧 |

缓冲在 resize 时被替换。每个缓冲上下文的引用计数让在途的取帧调用继续持有旧缓冲。HW 关闭时，等待在途的 `CopyPixelBuffer` 完成后才释放 CGL 上下文。

## 6. 与 media_kit 的偏离

代码用 `// port:` 标注与上游的偏离。移植完成时的记录见报告的"Deviations"一节。本仓库的相关差异包括：
- **Swift ARC → 显式引用计数**，`[weak self]` → `tryRetain`。
- **`DispatchQueue.main` → `Dispatcher` 接口。** Worker 用锁定 OS 线程的 goroutine 实现。
- **Dart 的 `await` → 阻塞调用。** 宿主用 `ID()` 和 `Rect()` 读取最新值。需要接收尺寸变化时，在创建 manager 时传入 `ResizeFunc`，由它调用 `OnVideoOutputResize` 来更新控制器。
- **`SetExitHandler`。** 默认调用 `os.Exit(1)`。初始化失败时，自定义处理器在独立 goroutine 运行，可以返回或调用 `runtime.Goexit` 以保留进程。随后 `CreateNativeVideoController` 返回错误，共享队列继续运行。
- **初始化失败。** Go 会释放 HW 初始化期间已经创建的对象，再调用退出处理器。软件纹理沿用先排队初始化、再同步注册的顺序，初始化失败时跳过注册。直接使用 `NewTextureHW` 时，如果退出处理器保留进程，构造函数会记录原因并返回 `nil`。
- **宿主已有的 mpv 句柄。** `LoadLibMPV` 和 `MPVHandle` 让独立 Go 模块能显式加载对应的库并传入自己的句柄。初始化等待由包内部处理。
- **为第二层公开的接口。**
  - `VideoOutput.SetSize`。
  - `VideoOutput.Release`，用于显式放弃创建者的引用，对应 Swift ARC。
  - `MPVVideoOutParams` 的字段。
  - `GetVideoOutParams`。

## 7. 第一层保留的已知问题（第二层已解决）

这些都是 media_kit 本身就有的问题，第一层故意保留；第二层 `videoout` 的解决办法见 README 的"第二层：videoout"一节：
- **关闭顺序。** `Dispose` 之后纹理是异步关闭的，必须等它关完才能 `mpv_terminate_destroy`，否则 mpv 会 abort。media_kit 靠 Dart 那边固定等 5 秒来保证，第一层没有提供"等待关闭"的接口。
- **退出处理。** mpv 或 CGL 调用失败时，默认直接 `exit(1)`。
- **贴图缓存。** HW 路径的 CVOpenGLTextureCache 在 resize 时不 flush。实测每个尺寸只采样一块缓冲，六块已替换的样本在纹理关闭前都各有一份额外的 IOSurface 引用。
- **同步。** 只用 `glFlush`，没有 fence。
- **旋转。** SW 路径不支持旋转，带 90° 旋转的视频会竖着加黑边显示；HW 路径会旋转。
- **主线程开销。** 每个渲染帧的通知在 main 上 `Sync` 一次。尺寸变化时会在渲染前再 `Sync` 一次通知尺寸。宽高未同时固定时，worker 调用 `mpv_get_property` 读取 `video-out-params`。
- **阻塞调用。** `CreateNativeVideoController` 会阻塞到第一次 resize，不能在主线程上调用。在没有移植的平台上会一直阻塞。
- **平台。** Windows 和 Linux 只有空实现，调用时只打一行日志。

实测结论：
- 两条路径画出来第 0 行都是画面顶部，不需要翻转。
- 四个象限中心的 RGB 采样中，HW 和 SW 实测每个通道最多差 1，与 ffmpeg 参考帧相差在 ±24 以内。两条路径间的测试容差是 ±8。
- 测试矩阵里的 7 种格式两条路径都能播。

## 8. 测试

运行环境要求：
- macOS 上要有 libmpv（`libmpv.2.dylib`）。我们用的是 MacPorts 的 0.42.0，在 `/opt/local/lib`。
- libmpv 加载失败时，依赖它的部分测试会跳过。库或符号版本不兼容也可能导致跳过。

```bash
go test ./...                              # 单元测试 + 集成测试（真实 libmpv 和 OpenGL）
go test -tags mediakit_trace ./...         # 再加上一致性测试：调用序列对照 golden，像素对照 ffmpeg
go test -race ./video ./internal/libmpv    # 并发竞争检测
GOOS=darwin go vet ./... && GOOS=windows go vet ./... && GOOS=linux go vet ./...
```

覆盖内容：
- **单元测试：** Worker、三缓冲轮换、SerialQueue、引用计数、配置解析、尺寸计算、退出处理。
- **集成测试：** 用真实视频跑两条路径，检查像素颜色、方向、旋转、变形像素（anamorphic）、resize、关闭，以及 7 种格式的矩阵。
- **一致性测试。** HW 和 SW 各用四份 golden 检查 create、frame、resize、dispose 的原生调用序列。测试也核对连续帧的三缓冲轮换和关闭时的对象身份，并在四个象限中心与 ffmpeg 参考帧比较 RGB。

2026-12-11 在 `7ea7f07` 之后的工作区验证。普通、trace 和 race 三组分别通过 136、152 和 136 项（`go test -v` 中 `--- PASS` 的行数，含子测试），均无跳过。Darwin、Windows、Linux 的 vet 均通过。

## 9. 还没做的

- 接入 listening-mcp（含 `Info.plist` 的 `NSSupportsAutomaticGraphicsSwitching`），见第三层报告的"还没做的"。
- Windows（ANGLE/D3D11）和 Linux（EGL）的移植。
- 没有跑过 media_kit 示例应用的 Flutter 构建，所以没有和真机上的原版做对照。
- **libmpv 构建要求。** 将来打包 libmpv 时，FFmpeg 必须以独立动态库提供（libavformat、libavcodec、libswresample），这样应用才能直接调用这些库，不用再另外带一份 FFmpeg。
