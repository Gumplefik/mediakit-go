# 第二层（可靠性）报告

计划见 [`2026-12-11-layer2-reliability.md`](2026-12-11-layer2-reliability.md)。本文说明做了什么、和计划有哪些不同、测试结果，以及留给第三层的事。

## 一、结论

- 新包 `videoout/` 已完成：`videoout.Open(handle, Options)` 返回一个 `Output`，把 mpv 的画面渲染成 `CVPixelBuffer`，宿主用 `CopyPixelBuffer` 取帧。
- 计划列出的 8 个问题都已解决，每一个都有用真实 libmpv 跑的测试，包括故障注入。
- `video/`（第一层）一行没改，第一层的测试和 golden 调用序列照常通过。
- 在开发机的 MacPorts libmpv 0.42.0 和 media_kit 自带的 libmpv 0.36.0 上都全部通过。
- 只在本地 main 提交，没有 push。

## 二、八个问题分别怎么解决

| # | 问题 | 做法 | 验证 |
|---|---|---|---|
| 1 | 关闭顺序：纹理没关完就 `mpv_terminate_destroy` 会 abort | `Close()` 阻塞到一切释放后才返回，之后宿主可以直接销毁 mpv；`TerminateOnClose` 让 `Close` 自己销毁。宿主若先销毁 mpv，videoout 的弱客户端收到 shutdown，在 mpv 结束前释放 render context | `TestOutputHostDestroysFirst`、`TestOutputTerminateOnClose`、50 轮带负载关闭（一半宿主先销毁） |
| 2 | 失败时 `exit(1)` | 每一步都返回错误，已建的对象按相反顺序释放；videoout 里没有退出进程的代码 | 每个创建步骤单独注入失败，账本检查零泄漏 |
| 3 | HW 失败就没画面 | 创建时 HW → SW → `ErrNoRenderer`（带两边原因）；运行中 HW 连续失败 3 次或 resize 失败就换 SW，SW 再失败进入 `PathNone`，都通过 `OnPathChange` 通知 | `TestOutputFallbackAtOpen`、`TestOutputRuntimeFallback`（暂停和播放各测）、`TestOutputRuntimeFailure`、`TestOutputResizeFailure`；还有真实失败：同一个 mpv 开两个 Output，第二个得到 `ErrNoRenderer` |
| 4 | resize 后 IOSurface 泄漏 | 每个尺寸用独立的 `CVOpenGLTextureCache`，旧缓存随旧缓冲 flush 并释放 | 见第三节；200 次 resize 内存增长约 5 MB，旧帧没有多余的 IOSurface 引用 |
| 5 | SW 路径不旋转 | SW 路径设 `video-rotate=no`，从 `current-tracks/video/demux-rotation` 读角度，在 CPU 上转（1080p 约 2.7 ms/帧），输出和 HW 一样是正的 | `quadrants_rot90.mp4` 两条路径四个象限颜色一致；旋转函数 4 个角度 × 奇偶尺寸的单元测试 |
| 6 | hwdec、双显卡、同步 | HW 用 `videotoolbox`，SW 用 `videotoolbox-copy`，降级时切换；`GPURegistryID` / `SetGPU` 选 GPU，只用硬件渲染器；发布帧前 fence 等 GPU 完成（1 秒超时算失败） | `TestHWSetGPU` 在 Intel 和 AMD 之间来回切并检查画面；fence 超时注入会触发降级 |
| 7 | 日志 | 只经 `Options.Logger`（`*slog.Logger`），nil 时什么都不打印 | 记录型 handler 检查关键日志；子进程检查无 Logger 时输出为空 |
| 8 | 每帧 `main.Sync`、渲染线程调 `mpv_get_property` | 去掉了：没有主线程 Dispatcher；渲染线程只调 render API、OpenGL、CoreVideo；`video-out-params` 在控制 goroutine 上读 | 设计上消除，`-race` 全部通过 |

## 三、实现中发现的问题

**纹理缓存的内存。** 计划原本是"resize 后 `CVOpenGLTextureCacheFlush`"。实测 flush 之后旧 IOSurface 确实释放了，但 HW 路径 180 次 resize 内存仍涨了 71 MB（SW 只涨 1 MB）。逐项排查：
- 只建/放 pixel buffer：不涨；
- 加上从纹理缓存建纹理：每次约涨一块缓冲的大小，flush、`glFlush`、再 flush 都没用；
- 加上 renderbuffer、FBO：和只建纹理一样。

结论是 `CVOpenGLTextureCache` 为它建过的每个纹理保留一份内存，直到缓存本身释放。改成每个尺寸一个新缓存后，同样的测试只涨约 5 MB（会有上下几 MB 的波动）。

**暂停时降级后没有 `video-out-params`。** 降级会把 `vid` 关了再开；如果视频是暂停的，mpv 之后不再报告 `video-out-params`。这时如果宽高都已固定，就直接用固定尺寸，不再等视频尺寸（第一层的规则也是这样）。

**resize 失败也要算路径失败。** 暂停的视频不会再来新帧，只有 resize 失败的话永远不会累计到 3 次渲染失败。现在一次 resize 失败就算这条路径失败。

## 四、和计划的不同

- `Options` 多了 `ErrShutdown`（宿主先销毁 mpv）和 `ErrNoVideo`（libmpv 没有视频解码器）两个错误。
- 计划 T2 的"原生调用接口"做成了一张函数表（`natives`），而不是单独的 `videoout/internal/native` 包：只有 videoout 用它，放在包内更简单。测试用的故障注入和账本在 `natives_darwin_test.go`。
- `Close` 会恢复 `hwdec` 和 `video-rotate`。
- render context 用 videoout 自己的弱客户端创建，而不是宿主的句柄。这样宿主同时销毁 mpv 时，videoout 不会用到已经释放的句柄。
- T5、T6、T8 合在一个提交里，因为降级是 Output 主循环的一部分，分开提交意义不大。

## 五、提交（本地 main，未 push）

| 提交 | 内容 |
|---|---|
| `0bc01ac` | 计划和 T0 原型结果 |
| `9d47261` | 双显卡检查结果 |
| `e2e418e` | T1：GL fence、渲染器查询、mpv 弱客户端的绑定；测试辅助 |
| `1775878` | T2：原生调用表、CPU 旋转、测试账本 |
| `95185f3` | T3：HW 渲染器 |
| `94216b2` | T4：SW 渲染器和旋转 |
| `8acb46c` | T5、T6、T8：Output、降级、其他平台的空实现 |
| `385c56f` | T7：日志测试 |
| `f6377b1` | T9：压力和格式测试；每个尺寸一个纹理缓存 |
| 本提交 | T10：README、OVERVIEW、本报告 |

每个提交都检查过 `git diff --stat -- video/` 为空。

## 六、测试结果

环境：MacBookPro16,1（Intel UHD 630 + AMD Radeon Pro 5300M），macOS 15.6，Go 1.27.4，libmpv 0.42.0（MacPorts）。测试都用 `caffeinate -ims` 运行。

全仓库三组运行（`go test -v` 中 `--- PASS` 行数，含子测试），均无失败、无跳过：

| 运行 | 通过 | 其中第一层（与之前相同） | 其中 videoout 及新绑定 |
|---|---|---|---|
| `go test ./...` | 281 | 136 | 145 |
| `go test -tags mediakit_trace ./...` | 297 | 152 | 145 |
| `go test -race ./...` | 281 | 136 | 145 |

`GOOS=darwin/windows/linux go vet ./...` 均通过。

videoout 的主要测试：

| 测试 | 内容 |
|---|---|
| `TestHW*`、`TestSW*` | 渲染器单独测：像素颜色、每个创建步骤失败、resize 失败后旧缓冲仍可用、渲染失败不发布坏帧、消费者占满缓冲时跳帧、GPU 切换 |
| `TestOutputPaths` | 两条路径：颜色、旋转、固定尺寸、hwdec、关闭后恢复属性 |
| `TestOutputFallbackAtOpen`、`TestOutputNoRenderer`、`TestOutputSecondOpenFails` | 创建时降级、都失败、真实的第二个 render context 被拒 |
| `TestOutputRuntimeFallback`、`TestOutputRuntimeFailure`、`TestOutputResizeFailure` | 运行中降级和失败（四种 HW 失败 × 暂停/播放） |
| `TestOutputHostDestroysFirst`、`TestOutputTerminateOnClose`、`TestOutputCloseAnywhere`、`TestOutputFrameOutlivesClose` | 关闭：宿主先销毁、Close 里销毁、在回调里/并发/重复 Close、关闭后宿主手里的帧仍有效 |
| `TestTeardownUnderLoad` | 50 轮：播放中 3 个消费者取帧并 resize，然后关闭（一半宿主先销毁）。零泄漏，内存增长约 2 MB |
| `TestResizeLoop` | 每条路径 200 次 resize：内存增长 HW 约 5 MB、SW 约 1 MB；宿主持有的旧帧只剩自己的引用 |
| `TestFormatMatrix` | `testdata/matrix` 的 7 种格式 × 两条路径 |
| `TestLogging`、`TestSilentByDefault` | 日志 |

在 media_kit 的 libmpv 0.36.0 包（`libmpv-libs_v0.7.3_macos-universal-video-default`）上，videoout 全部测试也通过，包括 SW 路径的旋转视频（第一层在 0.36 上会 abort）。方法：

```bash
go test -c -o videoout.test ./videoout
install_name_tool -add_rpath <包目录> videoout.test
cd videoout && VIDEOOUT_LIBMPV=<包目录>/libmpv.dylib ../videoout.test
```

## 七、没有验证的

- **真实的屏幕切换 GPU。** `SetGPU` 在两块 GPU 之间切换已测；"窗口拖到另一块 GPU 的显示器"这个时刻需要第三层接上真实窗口后手动测。
- **fence 对 Metal 读者是否足够。** 第二层只能用 CPU 读回检查画面；要在 mygo 的 Metal 渲染里看一次有没有撕裂或半帧。
- **长时间播放。** 压力测试是短视频、多轮；没有跑几小时的连续播放。

## 八、留给第三层

- `Info.plist` 加 `NSSupportsAutomaticGraphicsSwitching`，否则打开 OpenGL 上下文可能强制切到独显。
- 把 Metal 设备的 `registryID` 传给 `Options.GPURegistryID`；窗口所在的 Metal 设备变化时调用 `SetGPU`。
- `OnFrame` 里只标记需要重绘；渲染时调用 `CopyPixelBuffer`，作为 `scene.Surface.Native`（`SurfaceBGRA`）交给 mygo，用完 `CFRelease`。
- `Open` 返回 `ErrNoRenderer`，或收到 `OnPathChange(PathNone, …)` 时，切到 mygo-mpv 现有的 CPU 路径。（第三层改了做法：mygo-mpv 原来的 CPU 路径和 videoout 的 SW 路径是同一件事，所以 `Open` 失败时返回错误，运行中两条路径都失败时引擎进入 `Failed`。见[第三层报告](2026-12-12-layer3-report.md)。）
- 关闭：先 `Close()`，再 `mpv_terminate_destroy`；或者设置 `TerminateOnClose`。
- 宿主和 videoout 要用同一个 libmpv：宿主自己加载时，把同一路径传给 `video.LoadLibMPV`。
- 打包 media_kit 的 libmpv 时，FFmpeg 是 6.0，动态库名不带版本号（`@rpath/libavcodec.dylib`）；应用直接调用这些库时要按 FFmpeg 6.0 的 ABI。
- 做上面第七节的两项手动验证。
