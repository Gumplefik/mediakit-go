# mediakit-go 第一层独立代码审核

审核对象为 `f56c073c6f0c4d30874c8234a2c1a1b274793ccc`，对照本地 media_kit `16ea5564266ae7e6a53df62c6cff4ba69e9288d9`。以下 Swift、Dart 文件行号均指该版本。两条渲染路径的正常调用顺序基本吻合。影响最大的是 HW 注销时的对象寿命，另外，独立模块目前无法照概览的示例初始化绑定。

## Critical

**C1　注销纹理可以越过正在执行的 CopyPixelBuffer，提前释放 CGL 上下文。** `video/video_output_darwin.go:139–145` 等待 worker 和主队列后直接关闭纹理。`video/texture_hw_darwin.go:90–102` 只为当前子对象保留引用。消费线程取到子对象、退出管理器锁后若被挂起，注销和 Close 可以先释放父对象持有的 context/cache（同文件 69–82 行）。消费线程恢复后执行最后一次 release，子对象仍拿着原始 CGL 指针，在 `video/texture_gl_context_darwin.go:59–68` 和 `video/opengl_helpers_darwin.go:275–282` 尝试设置上下文并删除 GL 对象。此时移植层已交还其上下文所有权，存在原生悬空访问风险。`TextureRegistry.Unregister` 没有等待在途调用的契约。上游 `SafeResizableTexture.swift:18,36–38` 通过强引用调用 child，`TextureHW.swift:38–58` 的 deinit 受纹理自身寿命约束。这里根据可达时序判定，未观察到测试进程因此崩溃。

## Important

**I1　外部宿主无法通过公开 API 装载本模块的 libmpv 绑定。** `docs/OVERVIEW.md:88–93` 的 Load 只存在于 `internal/libmpv/load.go:28`，而 `video/native_video_controller.go:133` 要求内部定义类型 `libmpv.Handle`（`internal/libmpv/client.go:96`）。listening-mcp 不能导入这个 internal 包，自己的 uintptr 类型变量也不能直接传给该形参。宿主通过另一套绑定取得有效句柄，并不会初始化本模块的函数变量。首次查询 decoder-list 就会调用尚未绑定的 mpvGetProperty（`video/query_decoders.go:38–46`、`internal/libmpv/raw.go:144–145`）。仓库内测试有权导入 internal，因而绕过了这个接入障碍。上游 `query_decoders.dart:25–31` 自行初始化并打开库。

**I2　尺寸参数从值变成了调用方可改写的指针。** `video/video_output_darwin.go:84–85,152–158` 将构造参数或排队的 SetSize 参数直接保存到 worker。`video/native_video_controller.go:95–101` 也用调用者的配置指针作去重缓存。例如宿主提交宽 640 后复用同一变量存 320，下一帧可能在没有新请求的情况下改用 320，同时读写还会构成数据竞争。控制器也可能因为缓存随变量变化而略过本应发送的 320 请求。上游 `VideoOutput.swift:52–53,72–77` 和 `real.dart:69–75` 保存数值。

**I3　并发 SetSize 能使尺寸缓存与原生输出永久不一致。** `video/native_video_controller.go:298–315,323–327` 在发送前解锁。A 写缓存 640 后被挂起，B 写 320 并发送，随后 A 才发送 640。此时原生宽为 640、缓存为 320，再次请求 320 会被第 299 行略过。两个请求各用独立的参数变量也会出错。上游 `real.dart:209–228` 在同一 isolate 中更新字段并发起调用，中间没有 await。

**I4　解码器首次查询失败后，共享 map 可能发生并发读写。** `video/query_decoders.go:31–46,70–79` 在锁内填充、解锁后返回同一个 map。`video/native_video_controller.go:165–166` 在锁外查 h264。若第一个句柄获取属性失败，返回的空 map 仍是全局缓存。第二个有效句柄重试并填充时，第一个调用可能正在读，构成数据竞争，Go 运行时可能直接终止进程。上游 `query_decoders.dart:19–35,52–64` 和 `real.dart:135–136` 在 Dart isolate 中使用这个共享集合。

**I5　HW 初始化失败时，替代退出处理器会遗留原生对象。** `video/texture_hw_darwin.go:55–63,133–135` 已取得 pixel format、CGL context 和 texture cache 后才创建 mpv render context。若句柄已有关联的 render context，后一步失败。按 `video/exit.go:19–22` 的说明调用 Goexit，构造不会返回，`video/video_output_darwin.go:143–145,180–187` 也就没有 Close 可调用。三份原生所有权都未交还，完成报告第 88 行也提示了这个半构造场景。用控制器创建时还会停在等待首个 ID 的位置。`video/video_output_darwin_test.go:369–410` 已有这一失败条件，却仅检查关闭信号和注销事件。上游 `TextureHW.swift:18–40,85–94` 的失败处理直接结束进程。

**I6　SW 初始化失败时，Goexit 会终止所有输出共用的 SerialQueue。** `video/texture_sw_darwin.go:50–52,95–97` 在主队列创建 render context。与 I5 相同的失败条件在这里会终止队列唯一的 goroutine。`video/dispatcher.go:40–53,60–85` 关闭 done，却仍接受 Async。Sync 也可以不执行作业便返回。注册作业无法送出 ID，`video/native_video_controller.go:235` 一直等待，其他共用该队列的播放器也收不到通知。上游 `TextureSW.swift:35–37,54–65` 的默认 exit 不会留下继续运行的宿主。这是自定义退出路径独有的问题。

**I7　直接构造 SW 纹理后立即 Close，关闭可发生在初始化之前。** `video/texture_sw_darwin.go:50–59,101–109,121–125`。在同一主队列作业中调用 NewTextureSW 再 Close，排队的 initMPV 必须等该作业返回才会执行，Close 此时把零 render context 传给注销回调和 free。即使原生调用返回，队列随后仍会给已经关闭的纹理创建 context 并登记回调。正常 VideoOutput 路径有队列屏障，直接调用这两个公开方法没有。上游 `TextureSW.swift:34–43` 的初始化闭包强持有 self，deinit 不可能抢先。

**I8　直接使用公开 HW 方法时，CGL current context 的线程要求没有落实。** `video/texture_hw_darwin.go:46–63,69–79,214–238` 的构造、关闭和渲染依赖调用方锁定 OS 线程。在普通 goroutine 直接 Render 时，设置上下文之后、绑定 FBO 之前可以发生线程迁移，GL 调用就在不同线程执行。Swift 的同一同步调用没有这种迁移（`TextureHW.swift:60–65,108–113,163–175`）。VideoOutput 自带的 worker 和关闭 goroutine 已锁线程，本项针对独立调用低层入口。

**I9　未启用 trace 时，生产渲染每帧仍构造 trace 参数。** `video/natives_darwin.go:267,279,290–317` 对 HW/SW 的每次 render 都遍历参数并构造切片，SW 还会扫描并复制格式字符串。`internal/trace/trace_off.go:5` 只清空了函数体，实参仍先求值。正常播放因而承担仅供测试的逐帧分配。移植计划第 0 节要求这些测试插桩只在 mediakit_trace 构建中编译。上游 `TextureHW.swift:174–186`、`TextureSW.swift:127–150` 直接提交参数。

**I10　八份 golden 能比较调用顺序，但会漏掉对象身份错误和重复释放。** `video/consistency_darwin_test.go:70–93,135–139,232–240` 每帧重新编号，释放后还会忘记该地址。例如连续三帧都画进同一 FBO，逐帧记录仍全是 fb#1。若 SW dispose 记录里同一个 pb 出现三次 CFRelease，比较器也会将其重编号成 pb#1、pb#2、pb#3，与 golden 相等。泛型管理器单测无法验证最终传给原生 API 的对象身份。上游 `SwappableObjectManager.swift:45–100` 搬移实际对象，`TextureSW.swift:93–108` 创建并释放三个独立上下文。

## Minor

**M1　装载失败的候选库保留了 dlopen 引用。** `internal/libmpv/load.go:54–67` 在缺符号或 API major 不符时直接尝试下一个候选。例如优先路径指到旧版库，随后成功选用 MacPorts 库，旧库的打开引用仍留在进程内。动态加载器为 Go 辅助层。

**M2　属性事件转换丢失类型和值。** `internal/libmpv/client.go:62–74,180–206` 允许以字符串格式 ObserveProperty，但监听 media-title 得不到事件携带的标题，因为 WaitEvent 只读取数值。整型统一转为 float64，例如 9007199254740993 返回成 9007199254740992。属性不可用也无法与真实的零值区分。对照本机 `/opt/local/include/mpv/client.h:1394–1418` 的 format/data。当前渲染主路径没有使用该大整数转换。

**M3　并发取帧压力测试允许一次都未取到。** `video/texture_hw_darwin_test.go:159–176` 和 `video/texture_sw_darwin_test.go:191–208` 只打印成功次数。消费线程在 resize 循环期间每次都得到 0 时，两项压力测试仍通过。单独的引用计数测试覆盖持有子对象跨 resize，但没有覆盖 C1 的父纹理关闭时序。上游取帧入口为 `TextureHW.swift:51–58`、`TextureSW.swift:45–52`。

**M4　IOSurface 的采样结论被写成了每次 resize 的泄漏总量。** `docs/OVERVIEW.md:135` 写成六次恰好六块。`video/integration_darwin_test.go:396–429` 对每个尺寸只持有并检查一块，而 `TextureHW.swift:128–150` 每个尺寸创建三套上下文。即使另外两块也被缓存，日志仍只看得到这六个样本。此外关闭后的计数也只打印，增加残留引用不会使此项测试失败。上游缓存行为本身按要求保留。

**M5　像素结论省略了采样范围。** `docs/OVERVIEW.md:144` 的表述覆盖每个通道。`video/integration_darwin_test.go:36–50,122–125` 只比较四个象限中心的 RGB，路径间断言容差为 8。`video/consistency_darwin_test.go:310–317` 对 ffmpeg 也是这四点。历史样本观察到差 1 与容差 8 并不矛盾，但画面边缘损坏或 alpha 全错都能通过这两项比较。

**M6　概览把一次 SW 解码器选择写成了固定配置。** `docs/OVERVIEW.md:80` 写 SW 解码用 videotoolbox-copy。`video/native_video_controller.go:139–149,189–194` 对两条渲染路径都默认写 auto，且接受用户覆盖。例如选择 SW 并设 hwdec=no，仍使用 SW 纹理，但不会用 VideoToolbox 解码。上游 `real.dart:119–122,156–162` 与 Go 一致。

**M7　主队列示例容易让宿主把专用线程当作进程主线程。** `docs/OVERVIEW.md:89,111` 把 NewSerialQueue 标成主线程队列。`video/dispatcher.go:29–37` 新起 goroutine 并锁在它取得的线程上，不能把作业派发到 AppKit 的主线程。宿主若按示例在 Register 中调用要求 AppKit 主线程的接口，FIFO 和 trace 的 main 标签都无法满足要求。上游 `VideoOutput.swift:121–135` 使用实际的 DispatchQueue.main。

**M8　矩阵用例允许测试素材缺项。** `video/integration_darwin_test.go:293–300` 只要求 glob 非空。当前七个文件齐全，但若删掉唯一的 AV1 样本，矩阵仍能以其余六个文件全绿，无法守住 `docs/OVERVIEW.md:145,162` 声称的覆盖范围。

**M9　绑定回归会被当作本机未安装 libmpv。** `internal/libmpv/load.go:58–70,79–85` 把缺符号也归为不可用。`internal/libmpv/load_test.go:15–18` 和 `video/testplayer_darwin_test.go:110–112` 对所有加载错误都 Skip。例如把某个注册名拼错，即使机器装有正确库，相应的加载和播放器测试也会跳过，而不报告该绑定回归。

**M10　golden 未记录传给 CoreVideo 的属性字典内容。** `video/natives_darwin.go:242–245` 只记录键的数量。因此把 Metal 兼容性的布尔值从 true 改成 false，仍会得到相同的 CFDictionaryCreate(1)。`internal/cv/cv_gl_darwin_test.go:71–72` 对 IOSurface 是否存在、实际纹理 target 也只打印。上游明确传 MetalCompatibilityKey=true（`OpenGLHelpers.swift:64–76`、`TextureSWContext.swift:17–30`）。

**M11　概览示例监听了错误的 mpv 属性。** `docs/OVERVIEW.md:96–97` 指示宿主用 video-out-params 触发 OnVideoParams。上游控制器消费的是 video-params（`native_video_controller/real.dart:75–77`、`media_kit/lib/src/player/native/player/real.dart:2060,2543`），Go 集成 harness 同样订阅 video-params（`video/testplayer_darwin_test.go:146–149,218`）。例如缩放滤镜令输入和输出显示尺寸不同时，照示例会把滤镜后的尺寸作为该事件输入。VideoOutput 自己依然按上游用 video-out-params 计算原生输出尺寸。

**M12　概览把两种取尺寸和派发条件写成了固定的逐帧动作。** `docs/OVERVIEW.md:111,138` 写每帧一次 Sync 并读取 mpv 属性。首次出现非零尺寸或切换分辨率时，`video/video_output_darwin.go:263–281` 先同步发送 resize，再 render 并同步通知新帧，共两次。若同时固定宽和高，`video/video_size.go:10–19` 提前返回，跳过属性查询。上游 `VideoOutput.swift:153–201` 与实现一致。

**M13　概览描述的监听能力没有作为控制器 API 提供给宿主。** `docs/OVERVIEW.md:122` 说 ValueNotifier 改用访问函数加监听，但 `video/native_video_controller.go:420–447` 只有包内 ID 监听，rect 只写入字段。宿主拿到已创建的 controller 后无法像上游调用者那样直接订阅尺寸变化，只能读 Rect 或在创建 manager 时接入 ResizeFunc。上游 `platform_video_controller.dart:31–35` 公开两个 notifier，`video_controller.dart:108–121` 实际订阅两者。

**M14　Windows 单测的线程身份比较恒等。** `video/testthread_other_test.go:1–7` 在 Windows 恒返回 0，`video/worker_test.go:31–37` 和 `video/dispatcher_test.go:31–33,48–62` 的线程身份比较因此总是相等。例如两个 worker 作业真在不同线程执行，Windows 测试仍可通过这一部分。FIFO 与是否执行作业的断言仍有效。

**M15　标注的整数转换偏离改变了异常尺寸的行为。** `video/texture_hw_darwin.go:236–249` 和 `video/texture_sw_darwin.go:189–190,216–227` 直接执行 Go 的 int32 转换。先按 64×48 建好缓冲，再直接调用 Render，把宽度传为 2147483648，Swift 在转换时停止（`TextureHW.swift:174–178`、`TextureSW.swift:127`），而 Go 会把转换结果交给 mpv，并继续发布缓冲。这处 port 注释准确记录了差异，但没有保留上游的失败边界。

## 已核对且未发现问题的部分

- **正常渲染主路径。** 逐项对照 HW 像素格式属性表、CVPixelBuffer 创建、FBO 颜色及深度附件、解绑顺序、mpv OpenGL 参数及 glFlush。SW 路径的像素格式、bgr0、锁与解锁顺序、size_t 行距、参数数组和结束项均与上游一致。getProcAddress 所用的 CFString 和正常路径的字典桥接均成对释放。正常情况下，两条 CopyPixelBuffer 路径各向调用者交出一份 CVPixelBuffer 引用。
- **并发与生命周期的正常路径。** Worker 的 FIFO、取消后不再执行排队作业、VideoOutput 作业持有引用和 arc.tryRetain 的 CAS 零值检查均符合对应语义。resize 中在管理器锁内为取帧者保留子对象，SW render 继续持有对象直到解锁。没有在 VideoOutput 正常 HW 初始化、渲染和无在途消费者的清理中发现 Go 线程迁移。管理器的普通 Create、SetSize、Dispose 主队列调用与 Swift 对应。
- **Dart 控制路径及配置。** 核对了默认 vo/hwdec、vo→hwdec→vid 的设置顺序、宽高与旋转规则、ID/rect 首次完成条件、decoder-list 节点解析和正常释放。配置解析、mpv 状态检查、节点读取和非 Darwin manager 空实现也已核对。已标注的 purego 调用、传参存活期和用切片复制模拟 Swift 数组值语义，在正常路径上成立。
- **绑定与记录器。** 对照 `/opt/local/include/mpv/{client,render,render_gl}.h` 及本机 macOS SDK 的 CoreFoundation、CGL/OpenGL、CoreVideo 头文件。用 Clang 静态断言验证了 64 位 mpv_node、mpv_node_list、mpv_render_param、mpv_opengl_init_params、mpv_opengl_fbo、mpv_event、mpv_event_property 的大小与关键偏移，以及已读取的 mpv_event_end_file 前两个字段。核对范围内未发现参数宽度、返回类型或所访问字段的 ABI 错误。trace 的记录锁、线程角色标识和指针编号在所测平台正常。
- **测试确实覆盖的行为。** 八份 golden 有独立的上游调用预期，能够检测被记录调用的增减、顺序、角色及已展开的数值参数变化。真实 libmpv 用例检查方向、旋转、非方形像素、resize、取帧和关闭。普通的 ARC、Worker、SerialQueue、尺寸及配置单测有可失败的断言。
- **概览与约定。** 仓库映射、Darwin 两条路径、CVPixelBuffer 返回的 +1 约定、Windows/Linux 空实现、层次边界和上游既有的异步关闭、缓存不随 resize flush、无 fence、SW 旋转限制，与源码及测试范围相符。上游播放器中的五秒延时可在 `media_kit/lib/src/player/native/player/real.dart:115–116` 找到。

## 执行结果

在 macOS 15.8.3、darwin/amd64、Go 1.27.4 和 MacPorts libmpv 环境验证。首次沙箱运行无法取得 CGL 像素格式，CoreVideo 分配也返回错误。使用可访问图形服务的执行环境后，以下三个命令均以退出码 0 结束。

- `caffeinate -ims go test -count=1 ./...`
- `caffeinate -ims go test -count=1 -tags mediakit_trace ./...`
- `caffeinate -ims go test -count=1 -race ./video`

`GOOS=darwin go vet ./...`、`GOOS=windows go vet ./...`、`GOOS=linux go vet ./...` 均通过。Windows 和 Linux 的结果是静态检查。Swift/Dart 的一致性结论来自固定提交的源码对照，未构建 Flutter 示例。报告涉及的并发时序以源码推导为依据，现有测试三组均通过。

## 汇总

共 26 条。Critical 1 条，涉及注销期间的原生对象寿命。Important 10 条，涉及宿主接入、并发、初始化和关闭、逐帧插桩开销与 golden 的对象身份盲区。Minor 15 条，涉及绑定辅助层、测试断言、异常输入和概览说明。

## 复核意见（2026-12-11，Claude）

以上内容由 Codex 独立审核写成。这一节是对它的复核：逐条对照了 `f56c073` 的代码和上游 `16ea556` 的源码，没有改动上面的原文。复核没有重新跑测试。

### 结论

| 条目 | 复核结果 | 建议级别 | 归属 |
|---|---|---|---|
| C1 | 成立 | Important | 第一层（移植引入） |
| I1 | 成立 | Important | 第一层（搬仓库引入） |
| I2 | 成立 | Minor | 写明 API 约束即可 |
| I3 | 成立 | Minor | 写明 API 约束即可 |
| I4 | 成立 | Important | 第一层（移植引入） |
| I5 | 成立（完成报告已提过） | Minor | 第二层 |
| I6 | 成立 | Important | 第一层（`exit.go` 的说明） |
| I7 | 成立 | Minor | 写明 API 约束即可 |
| I8 | 成立 | Minor | 写明 API 约束即可 |
| I9 | 成立 | Minor | 第一层（违反计划 §0.6） |
| I10 | 成立 | Important | 第一层（测试） |
| M1 | 成立 | Minor | 第一层 |
| M3 | 成立 | Minor | 第一层（测试） |
| M6 | 成立 | Minor | 第一层（文档） |
| M8 | 成立 | Minor | 第一层（测试） |
| M10 | 成立 | Minor | 第一层（测试） |
| M11 | 成立 | Minor | 第一层（文档） |
| M14 | 成立 | Minor | 第一层（测试） |
| M2、M4、M5、M7、M9、M12、M13、M15 | 未逐条复核，只确认引用的位置存在 | 维持 Minor | — |

按复核后的级别，共 26 条：
- Critical 0 条；
- Important 5 条：C1、I1、I4、I6、I10；
- Minor 21 条：从 Important 降下来的 I2、I3、I5、I7、I8、I9，加上原有的 M1 至 M15。

### 逐条说明

**C1：成立，降为 Important。**
- 时序是可达的：
  1. `TextureHW.CopyPixelBuffer`（`video/texture_hw_darwin.go:90-99`）retain 了一个 `TextureGLContext`；
  2. 关闭 goroutine 跑完 `Close`，其中 `deleteContext` 释放了 CGL 上下文（第 79 行）；
  3. 消费线程做最后一次 release，`TextureGLContext.close`（`video/texture_gl_context_darwin.go:59-68`）调用 `deleteTexture`，对已释放的 context 执行 `CGLSetCurrentContext`。
- 上游不会出现这个时序：Flutter 调用 `copyPixelBuffer` 期间持有纹理对象，`TextureHW` 的 deinit（`TextureHW.swift:38-49`）不可能和它同时发生。所以这是移植引入的偏离，应该在第一层修。
- 降级的理由：消费线程必须恰好停在 retain 和 release 之间，并且一直停到整个 `Close` 跑完，触发窗口很窄。

**I1：成立。**
- `libmpv.Load`（`internal/libmpv/load.go:28`）和 `libmpv.Handle`（`internal/libmpv/client.go:96`）都在 `internal/` 下，其他 module 导入不了。
- 宿主因此无法加载本包的绑定，也无法构造 `CreateNativeVideoController` 需要的参数类型。
- 这是从 mygo-mpv 搬出时产生的问题，会直接挡住第三层。

**I2、I3、I7、I8：成立，降为 Minor。** 四条都要求宿主绕开正常路径才会触发：
- I2：复用同一个尺寸指针；
- I3：多个 goroutine 同时调用 `SetSize`；
- I7：在同一个主队列作业里连续调用 `NewTextureSW` 和 `Close`；
- I8：在没有锁定 OS 线程的 goroutine 上直接调用 `TextureHW` 的方法。

走 `VideoOutputManager` 和 `NativeVideoController` 的正常路径时，I2 的尺寸经过字符串解析，得到的是新指针；I7、I8 由 worker 和队列屏障保证。在导出 API 的注释里写明这些约束就够了。

**I4：成立。** `queryDecoders` 在锁外返回共享的 map（`video/query_decoders.go:79`），调用方在锁外读取它（`video/native_video_controller.go:165-166`）。第一次查询得到空集合时，后来的调用会在锁内往同一个 map 写入，构成并发读写，Go 运行时会直接终止进程。Dart 只有一个 isolate，没有这个问题。

**I5：成立，但完成报告的 "For layer 2" 一节已经提过，降为 Minor，留给第二层。**

**I6：成立，维持 Important。**
- `exit.go:19-22` 建议不想结束进程的处理器改用 `runtime.Goexit`。
- 但 SW 路径的 `initMPV` 运行在 `SerialQueue` 自己的 goroutine 上。Goexit 结束这个 goroutine 后，`done` 被关闭，`Async` 却仍然接收作业，作业永远不会执行（`video/dispatcher.go:41-67`）。所有共用这个队列的输出都会停住。
- 问题出在这段说明给出的做法本身，应该在第一层改正说明。

**I9：成立，降为 Minor。** 不加 `mediakit_trace` 标签构建时，`trace.Call` 是空函数，但实参仍会先求值。`mpv_render_context_render` 每帧都会调用 `renderParamsTrace`，分配切片，并用 `cString` 复制字符串（`video/natives_darwin.go:279-317`）。这违反了计划 §0.6 "插桩只在 `mediakit_trace` 下编译"的约定，但开销只是每帧几次小分配。

**I10：成立，维持 Important。** `renumber`（`video/consistency_darwin_test.go:70-94`）有两个盲区：
- 被释放的引用会被遗忘，同一个 `pb` 被 `CFRelease` 三次也会编成 `pb#1`、`pb#2`、`pb#3`，与 `sw_dispose.golden` 一致；
- 每帧单独比对、重新编号，三帧画进同一个 FBO 也检测不出来。

**已确认的 Minor：**
- M1：失败的候选库在 `load.go:54-67` 直接 `continue`，没有关闭；
- M3：两个并发取帧测试只 `t.Logf` 取到的次数；
- M8：只检查 glob 结果非空；
- M10：`CFDictionaryCreate` 只记录键的数量（`natives_darwin.go:243`）；
- M14：`testthread_other_test.go` 在非 darwin、非 linux 平台上恒返回 0；
- M6：Go 和上游一样默认 `hwdec=auto`（`native_video_controller.go:139`，`real.dart:119-122`），`videotoolbox-copy` 只是实测时 mpv 选中的结果；
- M11：上游订阅的是 `video-params`（`media_kit/lib/src/player/native/player/real.dart:2060,2543`），`docs/OVERVIEW.md:96` 写成了 `video-out-params`。

### 建议的处理顺序

按"第一层不改内容和功能"的原则，下面这些属于移植、搬家、测试或文档引入的问题，不是上游行为，可以在第一层修：
1. C1：让 `TextureGLContext` 持有 `TextureHW` 的引用计数，或用其他方式让 CGL 上下文活得比所有在途的 `CopyPixelBuffer` 久；
2. I1：提供导出的加载入口和 handle 类型；
3. I4：返回 map 的副本，或在锁内完成查询；
4. I6：改正 `exit.go` 的说明，或让 `SerialQueue` 在 goroutine 意外结束后拒绝新作业；
5. I10、M3、M8、M10：加强测试；
6. I9：让 trace 参数只在 `mediakit_trace` 下求值；
7. M6、M11 及其余概览说明：修正文档。

其余条目属于第二层（可靠性），或者只需在 API 注释里写明调用约束。

## 补充复核（2026-12-11，Codex）

- **C1　同意降为 Important。** 触发依赖消费线程与注销之间的时序，但一旦命中，消费线程可能在移植层释放 CGL 上下文后继续使用该指针。仍同意将它列为第一层的首要修复项。
- **I2　正常控制器路径也能触发。** 创建时，原生输出收到解析后的独立尺寸值，控制器的去重缓存却仍指向调用方的配置变量。例如以宽 640、高 480 创建控制器，创建返回后将原来的宽度变量改成 320，再调用 `SetSize` 请求 320×480。去重比较会跳过请求，原生输出仍为 640×480。这个场景只需单个调用线程。见 `video/native_video_controller.go:95–101,224–233,296–309`。
- **I6　仅停止接收作业无法解除当前创建请求的等待。** SW 初始化在 `SerialQueue` 的 goroutine 上执行。若自定义处理器调用 `runtime.Goexit`，队列结束，注册纹理的作业可能未执行。即便队列随后拒绝新作业，控制器仍在等待首个纹理 ID。若继续支持用 `Goexit` 保留宿主进程，初始化失败也需要传回创建调用方。见 `video/texture_sw_darwin.go:50–52,88–97`、`video/dispatcher.go:40–53,60–87` 和 `video/native_video_controller.go:217–236`。

## 处理状态（2026-12-11）

- 已在 `75e6eee` 修复：C1、I1–I7、I9、I10、M1、M3、M5–M8、M10–M12。I8 只在注释里写明了线程要求，没有在代码里强制。
- 本次修复：
  - **M2**：属性事件现在带上格式和"是否可用"，整数原样保存在 `Int64`，字符串保存在 `String`。
  - **M4**：泄漏观察测试改成断言。播放中，缓冲本身不得有外部引用，SW 的 IOSurface 也不得有；关闭后所有外部引用必须归零。HW 纹理缓存保留旧 IOSurface 是上游就有的泄漏，仍然允许。
  - **M9**：新增 `libmpv.ErrNotFound`。测试只在所有候选路径都不存在时跳过；找到了库却绑定失败，测试会直接失败。
  - **M14**：Windows 上用 `GetCurrentThreadId` 取真实线程号。
- 仍未处理：M13（控制器的监听接口，留给第二、三层）、M15（int32 溢出，有意保留的偏离，已用 `port:` 标注）。
