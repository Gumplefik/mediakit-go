# mediakit-go 说明

这份文档说明三件事：做这个仓库的原因、到目前为止做了什么、仓库里每部分代码的作用。读者包括人和代码审核 agent。

## 1. 背景

listening-mcp 是一个桌面应用，视频播放走的是 mygo 的 `ui/video`。它在 macOS 上用 AVFoundation，Windows 上用 Media Foundation，Linux 上用 GStreamer。系统框架播不了的格式就放不出来，比如 MKV、HEVC 10-bit、DTS。

对策是把 libmpv 接进来作为第二个播放引擎。难点在于怎么把 mpv 解出的画面高效地交给 mygo 去渲染。整个方案分三层：

| 层 | 内容 | 状态 |
|---|---|---|
| 第一层 | 把 [media_kit](https://github.com/media-kit/media-kit)（Flutter 的 libmpv 播放器）的原生渲染核心逐行翻译成 Go，不改内容、不改功能 | **本仓库，macOS 已完成** |
| 第二层 | 可靠性：渲染失败时降级到软件路径、内存泄漏、关闭顺序、同步、hwdec 选择、双显卡、日志 | 未开始 |
| 第三层 | 接到 mygo 的视频引擎接口（`scene.Surface` / CVPixelBuffer） | 未开始 |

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
   - 计划和报告写于搬家之前，里面的路径还是 `pkg/mediakit/...`，对应关系是 `pkg/mediakit/X` 对应本仓库的 `video/X`。
   - 计划和报告里的 `TraceStart` 等函数现在叫 `trace.Start` 等，在 `internal/trace` 里。

## 3. 目录

| 路径 | 内容 |
|---|---|
| `video/` | 移植核心，包名 `video`。文件和 media_kit 一一对应，见第 4 节 |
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

| media_kit | Go（`video/`） | 作用 |
|---|---|---|
| `VideoOutputManager.swift` | `video_output_manager_darwin.go`（非 darwin 平台用 `video_output_manager_stub.go`） | 按 mpv handle 管理多个 VideoOutput |
| `VideoOutput.swift` | `video_output_darwin.go` | 一路视频输出：选 HW 或 SW 纹理、处理尺寸、通知新帧 |
| `Worker.swift` | `worker.go` | 一条专用线程，串行执行重活 |
| `SafeResizableTexture.swift`、`ResizableTextureProtocol.swift` | `safe_resizable_texture_darwin.go`、`resizable_texture_darwin.go` | 给 resize 和 render 加锁 |
| `SwappableObjectManager.swift` | `swappable_object_manager.go` | 三缓冲轮换 |
| `TextureHW.swift`、`gl/OpenGLHelpers.swift`、`gl/TextureGLContext.swift` | `texture_hw_darwin.go`、`opengl_helpers_darwin.go`、`texture_gl_context_darwin.go` | 硬件路径：OpenGL 渲染到 IOSurface 支撑的纹理 |
| `TextureSW.swift`、`TextureSWContext.swift` | `texture_sw_darwin.go`、`texture_sw_context_darwin.go` | 软件路径：mpv 的 SW 接口写进 CVPixelBuffer |
| `MPVHelpers.swift`、`MPVVideoOutParams.swift` | `mpv_helpers.go`、`mpv_video_out_params.go` | 错误检查，读取 `video-out-params` |
| `VideoOutputConfiguration.swift` | `video_output_configuration.go` | 输出配置（宽、高、是否硬件加速） |
| Dart `real.dart`（NativeVideoController）、`platform_video_controller.dart` | `native_video_controller.go`、`video_controller_configuration.go` | 设置 `vo`、`hwdec`、`vid`，创建输出，跟随视频尺寸和旋转 |
| Dart `query_decoders.dart` | `query_decoders.go` | 查询解码器 |
| Flutter 的 TextureRegistry 和 method channel | `registry.go`、`dispatcher.go` | 宿主接口：注册纹理、通知新帧、主线程队列 |

辅助代码：
- `arc.go`：引用计数，代替 Swift 的 ARC。
- `exit.go`：可替换的退出处理。
- `natives_darwin.go`：所有原生调用的包装，带调用记录。
- `size.go`、`video_size.go`：尺寸计算。

## 5. 功能

### 5.1 两条渲染路径（macOS）

- **硬件路径（`TextureHW`）。** 每个 VideoOutput 有自己的 CGL 上下文（OpenGL 3.2 Core）。帧缓冲用的是 32BGRA 的 CVPixelBuffer，背后是 IOSurface，从 CVOpenGLTextureCache 拿到 `GL_TEXTURE_RECTANGLE` 纹理，绑到 FBO。mpv 用 OpenGL 渲染接口画进 FBO，之后 `glFlush`。三块缓冲轮换。配合 `hwdec=videotoolbox` 时可以零拷贝解码。
- **软件路径（`TextureSW`）。** mpv 的 `MPV_RENDER_API_TYPE_SW` 直接写进 CVPixelBuffer，同样三块缓冲轮换，解码用 `videotoolbox-copy`。
- **路径选择。** 由 `VideoOutputConfiguration.enableHardwareAcceleration` 决定，和 media_kit 一样。

两条路径输出的都是 CVPixelBufferRef（+1 引用），可以直接交给 Metal 或 mygo。

### 5.2 典型调用流程

```go
libmpv.Load()                                   // 加载 libmpv.2.dylib
main := video.NewSerialQueue()                  // 主线程队列（宿主也可以自己实现 Dispatcher）
mgr  := video.NewVideoOutputManager(registry, main, video.OnVideoOutputResize)

// 在非主线程上：
ctl, err := video.CreateNativeVideoController(handle, video.NewVideoControllerConfiguration(), mgr)
// 设置 vo/hwdec/vid，创建 VideoOutput，阻塞到第一次 resize 回调

// mpv 的 video-out-params 变化时：
ctl.OnVideoParams(dw, dh, rotate)

// 有新帧时 registry.TextureFrameAvailable(id) 被调用，宿主再调用：
pb := texture.CopyPixelBuffer()                 // CVPixelBufferRef，用完 CFRelease

ctl.Dispose()                                   // 纹理在后台关闭，之后才能 mpv_terminate_destroy
```

宿主要实现的是 `TextureRegistry`（Register / Unregister / TextureFrameAvailable）和 `Dispatcher`（Async / Sync）。

### 5.3 线程模型

| 线程 | 做什么 |
|---|---|
| main（`Dispatcher`） | 注册和注销纹理；创建 SW 的 render context；每帧一次 `Sync` |
| worker（每个 VideoOutput 一条，锁定 OS 线程） | 创建 HW 纹理和 GL 上下文；render；resize |
| 宿主的消费线程 | 调用 `CopyPixelBuffer` 取当前帧 |

缓冲在 resize 时被替换。消费线程可能还在读旧缓冲，所以每个缓冲上下文都有引用计数，等到最后一个使用者放手才释放，效果和 Swift 的 ARC 一样。

## 6. 与 media_kit 的偏离

每处偏离都在代码里用 `// port:` 标注。完整列表见报告的"Deviations"一节，主要有：
- **Swift ARC → 显式引用计数**，`[weak self]` → `tryRetain`。
- **`DispatchQueue.main` → `Dispatcher` 接口**；Worker 线程 → 锁定 OS 线程的 goroutine。
- **Dart 的 `await` → 阻塞调用**；`ValueNotifier` → 访问函数加监听。
- **`SetExitHandler`。** 默认仍然是 `os.Exit(1)`，和原版一样，但可以替换。
- **为第二层公开的接口**，在 Swift 里本来就是公开的：
  - `VideoOutput.SetSize`；
  - `VideoOutput.Release`；
  - `MPVVideoOutParams` 的字段；
  - `GetVideoOutParams`。

## 7. 已知问题，留给第二层

这些都是 media_kit 本身就有的问题，第一层故意保留：
- **关闭顺序。** `Dispose` 之后纹理是异步关闭的，必须等它关完才能 `mpv_terminate_destroy`，否则 mpv 会 abort。media_kit 靠 Dart 那边固定等 5 秒来保证，第一层没有提供"等待关闭"的接口。
- **退出处理。** mpv 或 CGL 调用失败时，默认直接 `exit(1)`。
- **贴图缓存。** HW 路径的 CVOpenGLTextureCache 在 resize 时不 flush，每次 resize 多占一块 IOSurface，直到纹理关闭（6 次 resize 就是 6 块）。
- **同步。** 只用 `glFlush`，没有 fence。
- **旋转。** SW 路径不支持旋转，带 90° 旋转的视频会竖着加黑边显示；HW 路径会旋转。
- **主线程开销。** 每帧都要在 main 上 `Sync` 一次，而且在渲染线程上调用 `mpv_get_property`。
- **阻塞调用。** `CreateNativeVideoController` 会阻塞到第一次 resize，不能在主线程上调用。在没有移植的平台上会一直阻塞。
- **平台。** Windows 和 Linux 只有空实现，调用时只打一行日志。

实测结论：
- 两条路径画出来第 0 行都是画面顶部，不需要翻转。
- HW 和 SW 的像素每个通道最多差 1，和 ffmpeg 参考帧相差在 ±24 以内。
- 测试矩阵里的 7 种格式两条路径都能播。

## 8. 测试

运行环境要求：
- macOS 上要有 libmpv（`libmpv.2.dylib`）。我们用的是 MacPorts 的 0.42.0，在 `/opt/local/lib`。
- 加载不到 libmpv 的测试会跳过。

```bash
go test ./...                              # 单元测试 + 集成测试（真实 libmpv 和 OpenGL）
go test -tags mediakit_trace ./...         # 再加上一致性测试：调用序列对照 golden，像素对照 ffmpeg
go test -race ./video                      # 并发竞争检测
GOOS=windows go vet ./... && GOOS=linux go vet ./...
```

覆盖内容：
- **单元测试：** Worker、三缓冲轮换、SerialQueue、引用计数、配置解析、尺寸计算、退出处理。
- **集成测试：** 用真实视频跑两条路径，检查像素颜色、方向、旋转、变形像素（anamorphic）、resize、关闭，以及 7 种格式的矩阵。
- **一致性测试：** 记录 create、frame、resize、dispose 四个阶段的原生调用序列，HW 和 SW 各一份，共 8 份，和照 Swift 源码手写的 golden 逐行比对；另外还有一项与 ffmpeg 的像素比对。

最近一次结果（2026-12-11，commit `752edbc`）：三个平台的 vet 都通过；三组测试都通过，共 124 项，没有跳过。

## 9. 还没做的

- 第二层和第三层。
- Windows（ANGLE/D3D11）和 Linux（EGL）的移植。
- 没有跑过 media_kit 示例应用的 Flutter 构建，所以没有和真机上的原版做对照。
- **libmpv 构建要求。** 将来打包 libmpv 时，FFmpeg 必须以独立动态库提供（libavformat、libavcodec、libswresample），这样应用才能直接调用这些库，不用再另外带一份 FFmpeg。
