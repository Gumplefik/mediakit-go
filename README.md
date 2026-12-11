# mediakit-go

把 [media_kit](https://github.com/media-kit/media-kit)（`media_kit_video`，提交 `16ea556`）的原生视频渲染核心忠实移植到 Go。它的作用是：把 libmpv 解出的画面渲染成 macOS 的 `CVPixelBuffer`（背后是 IOSurface），交给宿主去显示。类名、步骤、参数和调用顺序都跟上游一致。

- **平台：** macOS，硬件路径和软件路径都已完成。Windows 和 Linux 目前只有空实现。
- **依赖：** 运行时需要 libmpv（API 主版本 2），通过 [purego](https://github.com/ebitengine/purego) 加载，不需要 cgo。
- **范围：** 只移植 media_kit 的视频渲染部分，行为与上游保持一致，上游已知的问题也原样保留。
- **第二层 `videoout`：** 在同样的渲染做法上修掉这些已知问题（关闭顺序、`exit(1)`、HW→SW 自动降级、IOSurface 泄漏、SW 旋转、fence、日志）。**应用接入请用 `videoout`**，`video` 保留为与上游逐行对照的移植。见[第二层：videoout](#第二层videoout)。

```go
import "github.com/Gumplefik/mediakit-go/video"    // 第一层：忠实移植
import "github.com/Gumplefik/mediakit-go/videoout" // 第二层：可靠的渲染输出
```

## 目录

- [第二层：videoout](#第二层videoout)
- [功能](#功能)
- [与 media_kit 的对比](#与-media_kit-的对比)
- [快速上手](#快速上手)
- [宿主需要提供什么](#宿主需要提供什么)
- [分发 libmpv](#分发-libmpv)
- [线程模型](#线程模型)
- [生命周期与关闭顺序](#生命周期与关闭顺序)
- [API 参考](#api-参考)
- [已知限制](#已知限制)
- [仓库结构](#仓库结构)
- [测试](#测试)
- [许可证](#许可证)

## 第二层：videoout

`videoout.Output` 把宿主的 mpv 播放器的画面渲染成 `CVPixelBuffer`（32BGRA，IOSurface 支持），和第一层做法相同，但不再保留 media_kit 的问题。它不改 `video/`，不需要宿主的主线程 Dispatcher。

`libmpvPath` 是宿主用来创建 `handle` 的那份 libmpv 的绝对路径。下面的代码放在宿主返回 `error` 的播放函数中。

```go
if err := video.LoadLibMPV(libmpvPath); err != nil {
	return fmt.Errorf("加载宿主的 libmpv: %w", err)
}
out, err := videoout.Open(handle, videoout.Options{
	Logger:        logger,                // nil 时什么都不打印
	GPURegistryID: metalDevice.RegistryID, // 0 表示由系统选
	OnFrame:       func() { markNeedsRedraw() },
	OnPathChange:  func(p videoout.Path, cause error) { /* PathNone 时换用自己的 CPU 路径 */ },
})
if err != nil {
	return fmt.Errorf("打开视频输出: %w", err)
}
defer out.Close()

// 在宿主的绘制循环中取最新帧。
if pb := out.CopyPixelBuffer(); pb != 0 {
	drawFrame(pb)
	cfRelease(pb) // 归还 CopyPixelBuffer 给宿主的 +1 引用
}
```

宿主在 `Close` 返回后可调用 `mpv_terminate_destroy`。若成功 `Open` 时设置了 `TerminateOnClose`，由 `Close` 销毁句柄，宿主不得再销毁它。

| 问题（第一层 / media_kit） | videoout 的做法 |
|---|---|
| 纹理异步关闭，过早 `mpv_terminate_destroy` 会 abort | `Close()` 阻塞到全部释放；宿主若先销毁 mpv，videoout 自己的弱客户端收到 shutdown，及时释放 render context，不会 abort |
| 失败时 `exit(1)` | 全部返回错误，已创建的对象按相反顺序释放 |
| HW 失败就没有画面 | `ModeAuto` 在打开时或运行中遇到 HW 故障会尝试 SW，切换成功会调用 `OnPathChange(PathSW, 原因)`。打开时两条路径都失败会返回 `ErrNoRenderer`；运行中两条路径都失败会调用 `OnPathChange(PathNone, err)`，文件保持加载、`vid=no`（没有 render context 时选中视频轨会让 mpv 卸载文件），宿主接上自己的视频输出后再选回视频轨 |
| resize 后旧 IOSurface 不释放 | 每个尺寸用独立的纹理缓存，旧缓存随旧缓冲一起释放；200 次 resize 内存基本不涨 |
| SW 路径不旋转 | SW 路径设 `video-rotate=no`，按 `demux-rotation` 在 CPU 上旋转（1080p 约 2.7 ms），输出与 HW 一样是正的 |
| 只用 `glFlush` | 发布前 `glFenceSync` + `glClientWaitSync`（1 秒超时，超时算一次渲染失败） |
| 每帧在 main 上 `Sync`、渲染线程调 `mpv_get_property` | 没有主线程同步；渲染线程只调 render API、OpenGL、CoreVideo；属性在控制 goroutine 上读 |
| 打印到 stdout | 通过 `Options.Logger`（`*slog.Logger`）异步发送日志。队列满（64 条）时丢弃新日志；`Close` 不等宿主的日志处理器，已排队的日志在关闭后照常送达。只有处理器的 `Enabled` 在 videoout 的线程上调用，应当很快，且不能在其中调用 `Close` |

**线程。** 每个 Output 有渲染线程（锁定 OS 线程，只做渲染）、控制 goroutine（自带一个 mpv 弱客户端，监听 `video-out-params`、设置属性、执行降级和关闭）和通知 goroutine（串行调用 `OnFrame`、`OnPathChange`，合并堆积的帧通知）。提供 logger 时会另开 goroutine 发送日志。所有方法都可并发调用，`Close` 可以在回调或日志处理器里调用。启动降级的 `OnPathChange` 可能在 `Open` 返回前执行，处理时使用回调参数。

**mpv 属性。** `Open` 设置 `hwdec`（HW 路径 `videotoolbox`，SW 路径 `videotoolbox-copy`，`Options.Hwdec` 可覆盖），SW 路径设置 `video-rotate=no`，`vid` 为 `no` 时设为 `auto`（与第一层相同）。`Close` 恢复 `hwdec` 和 `video-rotate`。

**双显卡。** HW 路径的像素格式允许离线渲染器，不会强制切到独显。`GPURegistryID`（Metal 的 `MTLDevice.registryID`）选择渲染的 GPU，`SetGPU` 在窗口换到另一块 GPU 的显示器时切换；只选硬件渲染器，落到 Apple 软件渲染器算渲染失败。应用的 `Info.plist` 需要 `NSSupportsAutomaticGraphicsSwitching`。

**尺寸到来之前的帧。** mpv 常常在交出第一帧之后才发布 `video-out-params`，而它每一帧最多等 0.2 秒让渲染方取走。还没有尺寸、也就没有缓冲时，videoout 让 mpv 跳过这一帧（`MPV_RENDER_PARAM_SKIP_RENDERING`），尺寸到了再按新尺寸重画，所以开始播放不会多等 0.2 秒（约 60 ms 出第一帧）。

**诊断。** `Frames()` 返回已发布的帧数。`OnFrame` 会合并堆积的通知，所以按回调计数会偏少。

**其他平台。** `Open` 返回 `ErrUnsupported`。

## 功能

**两条渲染路径**

| 路径 | 做法 | 适用 |
|---|---|---|
| 硬件（`TextureHW`） | 每路输出一个 CGL 上下文（OpenGL 3.2 Core）。帧缓冲是 IOSurface 支撑的 32BGRA `CVPixelBuffer`，经 `CVOpenGLTextureCache` 得到纹理并绑到 FBO，mpv 用 OpenGL 渲染接口画进去 | 默认。配合 `hwdec=videotoolbox` 可以零拷贝 |
| 软件（`TextureSW`） | mpv 的 `MPV_RENDER_API_TYPE_SW` 直接写进 `CVPixelBuffer` | 关闭硬件加速时，以及在模拟器上 |

两条路径的共同点：
- 都用三块缓冲轮换：渲染写一块，消费者读一块，另一块备用。
- 输出都是 +1 引用的 `CVPixelBufferRef`，第 0 行就是画面顶部，不需要翻转。
- 都支持固定输出尺寸，也支持跟随视频尺寸。
- HW 路径会按 `video-out-params` 的 rotate 旋转画面，SW 路径不旋转（和上游一致）。

**控制器（对应 Dart 的 `NativeVideoController`）**
- 在 mpv 句柄上设置 `vo`（默认 `libmpv`）、`hwdec`（默认 `auto`）和 `vid`。
- 先查询解码器：只装了音频库时返回"不支持"错误。
- 收到 `video-params` 后自动调整输出尺寸，也可以用 `SetSize` 固定尺寸。
- 提供纹理 ID、画面尺寸，以及"首帧已渲染"信号。
- 一个 mpv 句柄对应一个控制器。重复创建会拿到同一个控制器；并发创建时，所有调用方共享同一个创建结果。

**比上游多出来的**
- `LoadLibMPV` 和 `MPVHandle`：宿主自己持有 mpv 句柄，加载同一份库之后再把句柄传进来。
- `SetExitHandler`：上游在 mpv 或 CGL 调用失败时直接 `exit(1)`。在这里可以接管：只要处理器不结束进程，`CreateNativeVideoController` 就会返回错误。
- 关闭 HW 纹理时，会先等正在进行的 `CopyPixelBuffer` 完成，再销毁 GL 上下文。

## 与 media_kit 的对比

| 功能 | media_kit（macOS） | mediakit-go |
|---|---|---|
| 硬件渲染、软件渲染、三缓冲、专用渲染线程 | ✅ | ✅ 用 8 份调用序列 golden 逐条对照上游 |
| 固定尺寸 / 跟随视频尺寸、HW 旋转 | ✅ | ✅ |
| 多个播放器，每个对应一路输出 | ✅ | ✅ |
| 设置 `vo`、`hwdec`、`vid`，查询解码器 | ✅ | ✅ |
| 跟随 `video-params` | ✅ 订阅 Player 的 stream | ⚠️ 宿主监听 mpv 事件，再调用 `OnVideoParams` |
| 纹理 ID 和尺寸的变化通知 | ✅ `ValueNotifier` | ⚠️ 只能用 `ID()`、`Rect()` 读取，或在 `ResizeFunc` 里自己接一层 |
| 首帧信号 | ✅ | ✅ `WaitUntilFirstFrameRendered()` |
| 原生全屏 | ✅ | ❌ 由宿主的窗口自行处理 |
| Flutter 组件、播放控件、字幕样式 | ✅ | ❌ 界面由宿主自行实现 |
| 播放器本身（Player、音频、播放列表） | ✅ `media_kit` 包 | ❌ 宿主自己用 libmpv |
| iOS、Windows、Linux、Android、Web | ✅ | ❌ Windows 和 Linux 只有空实现 |

## 快速上手

```go
// 1. 加载 libmpv。要和创建 mpv 句柄时用的是同一份库。
if err := video.LoadLibMPV("/opt/homebrew/lib/libmpv.2.dylib"); err != nil {
	return err
}

// 2. 准备主线程队列和纹理注册表（见下一节）。
main := video.NewSerialQueue() // 或宿主自己的 Dispatcher
registry := newHostRegistry()  // 宿主实现的 video.TextureRegistry
manager := video.NewVideoOutputManager(registry, main, video.OnVideoOutputResize)

// 3. 创建控制器。会阻塞到第一个纹理注册完成，不能在 main 上调用。
cfg := video.NewVideoControllerConfiguration()
controller, err := video.CreateNativeVideoController(video.MPVHandle(hostHandle), cfg, manager)
if err != nil {
	return err
}

// 4. mpv 的 video-params 变化时（同样不能在 main 上调用）：
controller.OnVideoParams(dw, dh, rotate)

// 5. 有新帧时 registry.TextureFrameAvailable(id) 被调用，宿主取帧：
pb := texture.CopyPixelBuffer() // +1 的 CVPixelBufferRef，用完要 CFRelease；没有帧时为 0

// 6. 结束：
controller.Dispose()
// 纹理在后台关闭，等它关完才能 mpv_terminate_destroy，见"生命周期与关闭顺序"。
```

完整的、能编译的示例见 [video/example_darwin_test.go](video/example_darwin_test.go)。

## 宿主需要提供什么

| 需要的东西 | 接口 | 说明 |
|---|---|---|
| mpv 句柄 | `MPVHandle` | 已经 `mpv_initialize` 的句柄。控制器会设置它的 `vo`、`hwdec`、`vid` |
| 主线程队列 | `Dispatcher`（`Async`、`Sync`） | 对应上游的 `DispatchQueue.main`，必须串行、先进先出。`video.NewSerialQueue()` 提供一个独立的 OS 线程队列 |
| 纹理注册表 | `TextureRegistry`（`Register`、`Unregister`、`TextureFrameAvailable`） | 对应 Flutter 的 `TextureRegistry`，三个方法都在 main 上被调用。`Register` 收到的 `Texture` 要保存起来，取帧时用 |
| 尺寸回调 | `ResizeFunc` | 一般直接传 `video.OnVideoOutputResize`。宿主也想收到通知的话，可以包一层：先调用 `video.OnVideoOutputResize`，再做自己的事 |
| mpv 事件 | — | 宿主监听 `video-params`，把 `dw`、`dh`、`rotate` 转给 `OnVideoParams` |

## 分发 libmpv

本库在运行时加载 libmpv，不自带。要让应用在没有装 Homebrew 或 MacPorts 的机器上直接运行，把 libmpv 放进 app 里一起分发。推荐用 media_kit 自己使用的预编译包 [media-kit/libmpv-darwin-build](https://github.com/media-kit/libmpv-darwin-build)：

1. 下载 `libmpv-libs_<版本>_macos-universal-video-default.tar.gz`。universal 同时包含 Intel 和 Apple Silicon；`default` 版是 LGPL，可以用于闭源应用；`encodersgpl` 版是 GPL。
2. 把包里所有 dylib（v0.7.3 是 18 个）放进 `YourApp.app/Contents/Frameworks/`。
3. 给可执行文件加 rpath。这些库之间用 `@rpath` 相互引用，Go 编译出的程序默认没有 rpath：

   ```bash
   install_name_tool -add_rpath @executable_path/../Frameworks YourApp.app/Contents/MacOS/YourApp
   ```

4. 用自己的证书签名每个 dylib 和整个 app，再做公证。包里的库没有签名。
5. `LoadLibMPV()` 不传路径时，会先找 `Frameworks/libmpv.2.dylib`，再找 `Frameworks/libmpv.dylib`（这个包里的文件名），所以不需要额外设置。
6. 确认用的是 app 自带的库。找不到或加载失败时会自动降级到 Homebrew 或 MacPorts 的库，开发机上看不出问题，到了用户机器上才失败（最常见的原因是忘了第 3 步）。启动时打印加载报告，或在打包测试里断言路径：

   ```go
   if r, ok := video.LoadedLibMPV(); ok {
       log.Printf("libmpv: %s", r.Path)
       for _, s := range r.Skipped {
           log.Printf("  skipped %s: %v", s.Path, s.Err)
       }
   }
   ```

用 v0.7.3（mpv 0.36.0、FFmpeg 6.0）验证过：本库的测试全部通过，只有一处例外，见下面第 2 条。使用时注意：

- 这个包没有编译 Lua，没有 `osc` 属性，设置 `osc=no` 会返回 property not found，忽略即可。
- mpv 0.36 用软件渲染（`EnableHardwareAcceleration: false`）播放旋转 90° 的视频时，会在 `mp_image_crop` 断言失败，整个进程 abort。硬件加速（默认）没有这个问题，mpv 0.42 也没有。用第一层 `video` 和这个包时请保持硬件加速开启；第二层 `videoout` 的 SW 路径不让 mpv 旋转（`video-rotate=no`，自己在 CPU 上转），在 0.36 上没有这个问题。

## 线程模型

| 线程 | 做什么 |
|---|---|
| main（`Dispatcher`） | 注册和注销纹理；创建 SW 的 render context；同步通知新帧和尺寸变化；执行 `VideoOutputManager` 的方法 |
| worker（每个 VideoOutput 一条，锁定 OS 线程） | 创建 HW 纹理和 GL 上下文、render、resize |
| 宿主的消费线程 | 调用 `Texture.CopyPixelBuffer` 取当前帧 |

规则：
- `CreateNativeVideoController`、`OnVideoParams`、`SetSize`、`Dispose` 内部都会在 main 上同步执行，所以不能在 main 上调用，也不能在 main 正在等待的代码里调用。
- `VideoOutputManager` 的方法只能在 main 上调用。
- 直接使用 `TextureHW` 时，构造、`Resize`、`Render`、`Close` 必须在锁定 OS 线程的 goroutine 上执行（CGL 的当前上下文是按线程的），而且 `Resize` 和 `Render` 不能同时进行。

## 生命周期与关闭顺序

1. `CreateNativeVideoController`：设置属性，在 main 上创建 VideoOutput。初始化在 worker 上进行，函数阻塞到首个纹理 ID 送达。
2. 播放中：worker 每收到 mpv 的更新回调就渲染一帧，然后在 main 上调用 `TextureFrameAvailable`。尺寸变化时，worker 先换一组新尺寸的缓冲，再在 main 上调用 `ResizeFunc`，纹理 ID 不变。纹理只在初始化时 `Register` 一次，释放时 `Unregister` 一次。
3. `Dispose`：在 main 上注销纹理并释放 VideoOutput。**纹理是在后台关闭的**：要等 worker 上最后一个任务结束、main 执行完 `Unregister`，纹理才会关闭。
4. 纹理关闭以后，宿主才能 `mpv_terminate_destroy`，否则 mpv 会 abort。上游靠 Dart 在两步之间固定等 5 秒，本库同样没有提供"等待关闭"的接口。在这期间 main 必须保持运行。

**初始化失败：** 默认行为和上游一样，进程 `exit(1)`。如果用 `SetExitHandler` 设置了不结束进程的处理器：
- 已经创建的原生对象会先释放，再调用处理器；处理器在单独的 goroutine 上运行；
- `CreateNativeVideoController` 返回错误；
- 已经写进句柄的 `vo`、`hwdec`、`vid` 不会撤回。

## API 参考

所有名字都在包 `video` 里。完整的文档注释可以用 `go doc -all github.com/Gumplefik/mediakit-go/video` 查看。

### 加载与全局设置

| API | 说明 |
|---|---|
| `func LoadLibMPV(paths ...string) error` | 加载 libmpv。不传路径时依次尝试 app 的 `Frameworks` 目录、Homebrew 和 MacPorts 的安装位置，每处先找 `libmpv.2.dylib` 再找 `libmpv.dylib`，不存在或加载失败就试下一个；传了路径就只试这些路径。进程里只能绑定一份库：已经绑定后，再请求别的文件会报错 |
| `func LoadedLibMPV() (LibMPVLoadReport, bool)` | 返回实际加载的文件（`Path`），以及在它之前试过但没用上的候选和原因（`Skipped`）。加载成功之前 `ok` 为 false |
| `type MPVHandle = libmpv.Handle` | mpv 句柄的地址。宿主用 `video.MPVHandle(ptr)` 转换 |
| `func SetExitHandler(f func(code int))` | 替换上游的 `exit(code)`，传 nil 恢复 `os.Exit` |

### 控制器

| API | 说明 |
|---|---|
| `func CreateNativeVideoController(h MPVHandle, cfg VideoControllerConfiguration, m *VideoOutputManager) (*NativeVideoController, error)` | 创建控制器（对应 `NativeVideoController.create`）。阻塞到首个纹理 ID 送达；同一个句柄重复调用，返回同一个控制器 |
| `func (c *NativeVideoController) OnVideoParams(dw, dh, rotate int64)` | 转发 mpv 的 `video-params`。没有固定尺寸时，输出尺寸会跟着变 |
| `func (c *NativeVideoController) SetSize(width, height *int)` | 固定输出尺寸。传两个 nil 时恢复为跟随视频尺寸 |
| `func (c *NativeVideoController) ID() int64` | 当前纹理 ID，还没有时返回 0 |
| `func (c *NativeVideoController) Rect() (width, height float64)` | 当前输出尺寸，还没有时返回 0×0 |
| `func (c *NativeVideoController) WaitUntilFirstFrameRendered() <-chan struct{}` | 首帧渲染后被关闭 |
| `func (c *NativeVideoController) Dispose()` | 释放输出。纹理在后台关闭 |
| `func OnVideoOutputResize(handle, id int64, width, height float64)` | 上游 `VideoOutput.Resize` 消息的处理函数，作为 `ResizeFunc` 传给 manager |

### 配置

| API | 说明 |
|---|---|
| `type VideoControllerConfiguration struct { Vo, Hwdec *string; Scale float64; Width, Height *int; EnableHardwareAcceleration bool; AndroidAttachSurfaceAfterVideoParameters *bool }` | 控制器配置。nil 字段对应 Dart 的 null。`Scale` 和 `AndroidAttachSurfaceAfterVideoParameters` 只是为了和上游一致，macOS 上用不到 |
| `func NewVideoControllerConfiguration() VideoControllerConfiguration` | 上游默认值：`Scale` 1.0，`EnableHardwareAcceleration` 为 true，其余字段为 nil |
| `func (c VideoControllerConfiguration) CopyWith(ch VideoControllerConfigurationChanges) VideoControllerConfiguration` | 复制一份，替换非 nil 的字段 |
| `type VideoOutputConfiguration struct { Width, Height *int64; EnableHardwareAcceleration bool }` | 一路输出的配置 |
| `func NewVideoOutputConfiguration(width, height *int64, enableHardwareAcceleration bool) VideoOutputConfiguration` | 构造一份输出配置 |
| `func ParseVideoOutputConfiguration(dict map[string]any) VideoOutputConfiguration` | 对应上游的 `fromDict`；缺键或类型不对时 panic，和 Swift 一致 |

### 输出管理（控制器在内部使用，也可以直接调用）

| API | 说明 |
|---|---|
| `func NewVideoOutputManager(reg TextureRegistry, main Dispatcher, onResize ResizeFunc) *VideoOutputManager` | 按 mpv 句柄管理多路输出 |
| `func (m *VideoOutputManager) Create(handle int64, cfg VideoOutputConfiguration)` | 创建输出，同一个句柄已有的输出会被替换。只能在 main 上调用 |
| `func (m *VideoOutputManager) SetSize(handle int64, width, height *int64)` | 设置尺寸，nil 表示跟随视频尺寸。只能在 main 上调用 |
| `func (m *VideoOutputManager) Dispose(handle int64)` | 释放输出。只能在 main 上调用 |
| `func NewVideoOutput(handle int64, cfg VideoOutputConfiguration, registry TextureRegistry, main Dispatcher, onResize ResizeFunc) *VideoOutput` | 单独创建一路输出。调用方持有返回的引用 |
| `func (vo *VideoOutput) SetSize(width, height *int64)` | 下一个 worker 任务开始用新尺寸 |
| `func (vo *VideoOutput) Release()` | 放弃创建者持有的引用（对应 Swift 的 ARC），只能调用一次 |

### 宿主接口

| API | 说明 |
|---|---|
| `type TextureRegistry interface { Register(t Texture) int64; Unregister(id int64); TextureFrameAvailable(id int64) }` | 宿主实现，代替 Flutter 的 `TextureRegistry` |
| `type Texture interface { CopyPixelBuffer() uintptr }` | 返回 +1 引用的 `CVPixelBufferRef`，或者 0。调用方负责 `CFRelease` |
| `type ResizeFunc func(handle, id int64, width, height float64)` | 尺寸和纹理 ID 变化的通知 |
| `type TextureUpdateCallback func(textureId int64, size Size)` | 对应上游 `VideoOutput.TextureUpdateCallback`，在 main 上调用 |
| `type Dispatcher interface { Async(func()); Sync(func()) }` | 主线程队列 |
| `type SerialQueue`；`func NewSerialQueue() *SerialQueue`；方法 `Async`、`Sync`、`Close` | 现成的 `Dispatcher`：一个锁定 OS 线程的 goroutine，先进先出。在自己的线程上调用 `Sync` 会直接执行 |

### 底层组件（用于自行组合渲染流程）

| API | 说明 |
|---|---|
| `type TextureHW`；`func NewTextureHW(handle int64, updateCallback func(), main Dispatcher) *TextureHW` | 硬件路径。方法：`Resize(Size)`、`Render(Size)`、`CopyPixelBuffer() uintptr`、`Close()`。初始化失败、而退出处理器又没有结束进程时，返回 nil |
| `type TextureSW`；`func NewTextureSW(handle int64, updateCallback func(), main Dispatcher) *TextureSW` | 软件路径，方法同上。render context 在 main 上异步创建：调用 `Render` 之前，先在 main 之外用 `main.Sync(func(){})` 等它完成 |
| `type TextureGLContext`、`type TextureSWContext` | 每块像素缓冲的上下文 |
| `type ResizableTexture interface { Resize(Size); Render(Size); CopyPixelBuffer() uintptr }` | 对应上游的 `ResizableTextureProtocol` |
| `type SafeResizableTexture`；`func NewSafeResizableTexture(child ResizableTexture) *SafeResizableTexture` | 给 `Resize` 和 `Render` 加锁 |
| `type SwappableObjectManager[T any]`；`func NewSwappableObjectManager[T any](objects []T, skipCheckArgs bool) *SwappableObjectManager[T]`；方法 `Reinit`、`NextAvailable`、`PushAsReady`、`Current` | 三缓冲轮换 |
| `type Worker`；`func NewWorker() *Worker`；方法 `Enqueue`、`Cancel`、`Wait` | 专用线程，先进先出执行任务 |
| `type MPVVideoOutParams struct { Dw, Dh, Rotate int64 }`；`func GetVideoOutParams(handle MPVHandle) MPVVideoOutParams` | 读取 mpv 的 `video-out-params` |
| `type Size struct { Width, Height float64 }` | 对应 `CGSize` |

## 已知限制

下面这些是 media_kit 本身就有的行为或问题，第一层 `video` 与上游保持一致（第二层 `videoout` 已解决，见上文）：
- 没有"等待纹理关闭"的接口；过早调用 `mpv_terminate_destroy` 会让 mpv abort。
- 默认在 mpv 或 CGL 调用失败时 `exit(1)`。
- HW 的纹理缓存在 resize 时不 flush，旧的 IOSurface 要等纹理关闭时才释放。
- 只用 `glFlush`，没有 fence。
- SW 路径不旋转画面。
- 每帧都要在 main 上 `Sync` 一次；尺寸变化时再多一次。
- `CreateNativeVideoController` 是阻塞调用。
- 控制器没有尺寸和 ID 的监听接口，需要通过 `ResizeFunc` 自行获取通知。
- 尺寸超出 int32 时，Go 会静默溢出，而 Swift 会崩溃（代码中已用 `port:` 注释标出）。
- Windows 和 Linux 只有空实现。

与上游的每一处偏离都在代码里用 `// port:` 注释标出。

## 仓库结构

| 路径 | 内容 |
|---|---|
| `videoout/` | 第二层：`Output`（HW/SW 渲染器、降级、关闭、日志），测试用的故障注入与对象账本 |
| `video/` | 公开包 `video`：VideoOutput 编排层（Manager、Output、Controller、配置），并重新导出下面各包的公开名字。文件名和上游一一对应 |
| `video/internal/texture/` | TextureHW、TextureSW 及其像素缓冲上下文、OpenGLHelpers、SafeResizableTexture、SwappableObjectManager，以及带调用记录的原生调用包装 |
| `video/testdata/trace/` | 8 份调用序列 golden，照着 Swift 源码手写 |
| `internal/dispatch/` | `Dispatcher`、`SerialQueue`、`Worker` |
| `internal/mpvhelpers/` | MPVHelpers 和 MPVVideoOutParams |
| `internal/exitctl/`、`internal/arc/`、`internal/geom/` | Swift 运行时的替身：退出处理、ARC 引用计数、`CGSize` |
| `internal/cf`、`internal/cgl`、`internal/cv`、`internal/libmpv` | CoreFoundation、CGL/OpenGL、CoreVideo、libmpv 的 purego 绑定 |
| `internal/trace/` | 调用记录器，只在 `mediakit_trace` 标签下记录 |
| `internal/testutil/` | 各包共用的测试辅助 |
| `testdata/` | 测试视频 |
| `docs/` | 开发文档 |

## 测试

```bash
go test ./...
```

```bash
go test -tags mediakit_trace ./...
```

```bash
go test -race ./...
```

- 加 `mediakit_trace` 标签会多跑一组测试：逐条比对调用序列和上游一致。
- 需要 libmpv 的测试，只在找不到 libmpv 时跳过；找到了库却绑定失败，测试会直接失败。
- `videoout` 的测试可以换一个 libmpv 跑：`VIDEOOUT_LIBMPV=/path/to/libmpv.dylib`（测试二进制可能还需要用 `install_name_tool -add_rpath` 加上该库所在目录）。`VIDEOOUT_LOG=1` 打印日志。

## 许可证

MIT（`LICENSE`）。移植的代码来自 media_kit，它同样采用 MIT 许可证，见 `LICENSE.media_kit`。
