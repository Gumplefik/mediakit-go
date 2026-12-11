# 第三层报告：mygo-mpv 改用 videoout 渲染

计划见 [`2026-12-12-layer3-mygo-adapter.md`](2026-12-12-layer3-mygo-adapter.md)（第七节是 T0 结果）。本文说明做了什么、和计划有哪些不同、测试和实测结果，以及还没做的事。

## 一、结果

mygo-mpv 的引擎不再自己用软件渲染画每一帧，改由 `videoout` 渲染：平时 OpenGL 画进 IOSurface 支持的 CVPixelBuffer，mygo 的 Metal 直接显示，不拷贝；HW 出问题时由 videoout 自己降到 SW。mygo 的引擎接口、mygo 和 listening-mcp 都没改。

`examples/demo` 实测（窗口模式，每项 20 秒，100% 等于一个核）：

| 文件 | 旧（软件渲染） | 新（HW 路径） |
|---|---|---|
| 1080p30 H.264 + AAC | 68.1% | 36.6% |
| 4K30 HEVC Main10 + AAC | 262.5% | 52.3% |
| 1080p 竖屏（rotation=90）H.264 + AAC | 67.6% | 41.9% |

三个文件的播放、暂停、seek、变速、A-B 循环、关闭后重开全部通过；两边都没有 mpv 丢帧和解码器丢帧。竖屏视频新版报告 1080x1920（转正后），旧版是 1920x1080。

## 二、提交

**mygo-mpv**（本地 main，没有 push）

| 提交 | 内容 |
|---|---|
| `7ba76f7` | T1：记下绑定的 libmpv 路径，让 mediakit-go 加载同一个文件 |
| `0ffec90` | T2–T4：渲染换成 videoout；尺寸取自帧；`Stats` 加 `Renderer`、`Fallback`；测试 |
| `4b031b7` | T5：删掉被 videoout 取代的绑定（render API、像素缓冲池、CGL/CF/GL 纹理），约 1500 行 |

**mediakit-go**（本地 main，没有 push）

| 提交 | 内容 |
|---|---|
| `fe1c082`、`73af703` | 计划和 T0 结果 |
| `d82254d` | `Output.Frames()`：已发布的帧数（`OnFrame` 会合并通知，按回调数会偏少） |
| `02f9e80` | 修第二层的问题：尺寸到来之前的帧让 mpv 跳过，开始播放不再多等 0.2 秒 |
| 本次 | 本报告和文档更新 |

## 三、和计划不同的地方

1. **`Open` 时两条路径都失败，返回错误，而不是进入 `Failed`。** 计划写的是进入 `Failed`。但 videoout 在 `mpv.Open` 里、加载文件之前创建，那时失败说明这台机器上根本建不起渲染器；返回错误让应用能直接换用系统引擎（AVFoundation），比给它一个已失败的播放器更有用。旧代码在这种情况下也是返回错误。运行中两条路径都失败，仍按计划进入 `Failed` 并暂停 mpv。
2. **在第二层修了一个问题（`02f9e80`）。** 接上 mygo-mpv 后发现，每个文件开始播放都要多等约 200 ms（旧版约 7 ms，新版约 210 ms），`TestRateChangesSpeed` 因此稳定失败。原因：mpv 常常在交出第一帧之后才发布视频尺寸，而它每帧最多等 0.2 秒让渲染方取走；videoout 这时还没有缓冲，只能报"忙"并重试，从不调用 mpv 的渲染，于是 mpv 等满 0.2 秒。旧的 mygo-mpv 用一块 16x16 的临时缓冲接住这类帧，就是为了这个。修法是这时调用 `mpv_render_context_render` 并带上 `MPV_RENDER_PARAM_SKIP_RENDERING`，让 mpv 拿走这一帧但不画；尺寸到了以后照常重画。开始播放从约 265 ms 降到约 60 ms，videoout 测试套件也从约 52 秒降到约 34 秒。有回归测试；也在 media_kit 的 libmpv 0.36 上跑过整个 videoout 测试。
3. **`Stats.Rendered` 改由 videoout 计数。** 为此给 videoout 加了 `Frames()`。
4. **`hwdec` 不再由 mygo-mpv 设置。** 去掉了默认的 `auto-copy`，由 videoout 按路径设置。很小的视频（例如 64x48 的测试片）VideoToolbox 不接，`hwdec-current` 会是 `no`，这是 mpv 的选择，渲染仍走 HW 路径。
5. **mygo-mpv 加了测试开关** `MYGO_MPV_TEST_RENDERER=hw|sw`，可以把整个测试套件放在一条路径上跑（相当于降级之后）。

## 四、测试

mygo-mpv（2026-12-12）：

- 默认（HW）、`MYGO_MPV_TEST_RENDERER=hw`、`MYGO_MPV_TEST_RENDERER=sw` 三种方式全部通过；race 通过；darwin、windows、linux 的 vet 通过（非 darwin 仍返回 `ErrUnsupported`）。
- 原有测试全部保留：时长、seek、变速、结束后重播、坏文件、并发关闭、颜色顺序、暂停时 seek、变形像素、表面格式和不透明、渲染中关闭、反复打开关闭（goroutine 不增长）、7 种格式矩阵、音轨、字幕。
- 新测试：默认走 HW；HW、SW 两条路径的画面方向和颜色，既从 CPU 读也经过 mygo 真实的 Metal 渲染器（`render.Still`）；rot90 文件的尺寸是转正的；降级后 `Stats` 正确且继续出帧；两条路径都失败时引擎 `Failed`、mpv 暂停、不再出新帧；`Stats` 的帧数；Metal 默认设备的 registryID；两份绑定加载的是同一个 libmpv 文件。
- 运行中真正的 HW→SW 降级由 videoout 自己的测试覆盖（故障注入只在 videoout 包内）；mygo-mpv 的测试经由同一个回调驱动引擎。

mediakit-go：videoout 普通、race 通过；整个仓库测试通过；三平台 vet 通过；`video/` 没有改动；videoout 测试在 libmpv 0.36 上也通过。

## 五、实测（T6 中能自动做的部分）

环境：MacBookPro16,1（Intel UHD 630 + AMD Radeon Pro 5300M），macOS 15.8.3，MacPorts libmpv 0.42。测试片用 ffmpeg 生成（testsrc2 加正弦音），在 scratchpad，没有进仓库。

- **CPU 和各项控制：** 见第一节。
- **撕裂和半帧：** T0 用每帧换色的 1080p60 测试片、经 mygo 的 Metal 渲染约 1260 次，HW、SW 都是 0 次混色。
- **GPU：** Metal 默认设备和 videoout 选中的 GL 渲染器都是 AMD，同一块 GPU。
- **播放速度：** 不开窗口时，15 秒播放 15.000 秒、渲染 450/450 帧，新旧一样。
- **长时间播放：** 1 小时没有持续增长，见第六节。

**未解释的现象：** 在 demo 的真实窗口里，1080p 的 20 秒测量中新版渲染 581–584 帧、位置前进 19.3–19.4 秒（旧版 596 帧、19.8 秒），没有丢帧、没有缓冲"忙"。不开窗口时是精确的 450/450。可能和 GL 与 Metal 在同一块 GPU 上争用有关，也可能是 demo 测量方式的偏差；还没查清，留给人工观察（是否能感觉到卡顿）。

**demo 的全屏测量在新旧两版都是 0 帧：** 进入全屏后播放停住（位置不动、CPU 0.2%），旧版也一样，是 demo 在这个环境里原有的行为，不是这次引入的。

## 六、长时间播放

`examples/play`（640x480 窗口）循环播放 40 秒的 1080p30 H.264 + AAC 测试片，共约 1 小时，每分钟取一次 CPU 和 `footprint`：

- **没有持续增长。** 内存前 22 分钟稳定在约 78–83 MB；第 23 分钟一次性跳到约 192 MB，之后 35 分钟一直停在 191–195 MB，没有斜率。RSS 全程在 109–117 MB。
- **CPU** 大部分时间 27–30%（开头几分钟 35–46%）；第 23 到 35 分钟升到约 42%，之后回到约 28%。
- 第 23 分钟的跳变原因没查到：那段时间没有操作程序，内存和 CPU 同时变化，更像窗口或显示器的事件（例如显示器休眠、窗口被遮挡）而不是泄漏；之后保持平稳。人工复测时可以留意。
- 进程全程正常，没有崩溃或报错。

## 七、还没做的

- **需要人看的 T6 项：** 窗口里有没有撕裂、卡顿（含第五节的现象）；接外接显示器、把窗口拖到另一块 GPU 的显示器；全屏播放。
- **接入 listening-mcp：** 按"先单独验证、再接应用"的规则另做。届时应用的 `Info.plist` 要加 `NSSupportsAutomaticGraphicsSwitching`，打包时带上 libmpv。
- **换 Metal 设备：** mygo 运行中不换设备，所以没有接 `SetGPU`；mygo 将来支持换设备并通知引擎时再接。
- **日志：** mygo-mpv 给 videoout 传的是 nil logger，需要时可以加一个日志选项。
- **Windows、Linux：** 不在这一层。
