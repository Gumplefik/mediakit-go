# pkg/mediakit port: report

This is layer 1 of the renderer: a faithful Go port of media_kit's native video rendering core for macOS. It is based on media_kit commit 16ea556. The plan is in `2026-12-10-mediakit-port.md`, and the research is in `docs/research/media_kit_research.md`.

**Status.** `pkg/mediakit` renders real videos on macOS, Intel, macOS 15, libmpv 0.42.0, through both paths:

- the HW path: an OpenGL FBO into a CVOpenGLTexture backed by an IOSurface;
- the SW path: `MPV_RENDER_API_TYPE_SW` into a CVPixelBuffer.

All test tiers pass. Windows and Linux have stubs only; porting them is a later phase.

Commits: `8cff55f..0b40c00` on local `main`, 20 in total. None are pushed.

## What was ported

The full Swift→Go and Dart→Go mapping is plan §1.1–1.2; every row there is implemented. The table below lists the shipped files.

| Upstream | Go (`pkg/mediakit/`) |
|---|---|
| VideoOutputManager.swift | `video_output_manager_darwin.go` (`video_output_manager_stub.go` for `!darwin`) |
| VideoOutput.swift | `video_output_darwin.go` |
| Worker.swift | `worker.go` |
| SafeResizableTexture.swift / ResizableTextureProtocol.swift | `safe_resizable_texture_darwin.go`, `resizable_texture_darwin.go` |
| SwappableObjectManager.swift | `swappable_object_manager.go` |
| TextureHW.swift, gl/OpenGLHelpers.swift, gl/TextureGLContext.swift (macOS) | `texture_hw_darwin.go`, `opengl_helpers_darwin.go`, `texture_gl_context_darwin.go` |
| TextureSW.swift, TextureSWContext.swift | `texture_sw_darwin.go`, `texture_sw_context_darwin.go` |
| MPVHelpers.swift, MPVVideoOutParams.swift | `mpv_helpers.go`, `mpv_video_out_params.go` |
| VideoOutputConfiguration.swift | `video_output_configuration.go` |
| real.dart (NativeVideoController), platform_video_controller.dart | `native_video_controller.go`, `video_controller_configuration.go` |
| query_decoders.dart | `query_decoders.go` |
| Flutter TextureRegistry and the method channel | `registry.go` (`TextureRegistry`, `Texture`, `ResizeFunc`), `dispatcher.go` (`Dispatcher`, `SerialQueue`) |

Supporting code:

- **Bindings:** purego in `internal/cf`, `internal/cgl`, `internal/cv` (GL additions), and `internal/libmpv/raw.go`.
- **ARC translation:** `arc.go`, a reference count.
- **Native-call tracing:** `natives_darwin.go`, `trace*.go`, and `threadid_*.go`, which do nothing unless built with the `mediakit_trace` tag.
- **Exit hook:** `exit.go`.

## Deviations from upstream

Every deviation is marked `// port:` in the code.

1. **Mechanical translations (plan §0.4):**
   - **Swift ARC → explicit reference counting.** This covers `TextureGLContext`, `TextureSWContext` and `VideoOutput`. Jobs hold strong references, and `[weak self]` becomes `tryRetain`. The deinit runs on the thread that drops the last reference, and the ARC releases follow the deinit body in declaration order.
   - **Implicit CF bridging.** It becomes an explicit `CFDictionaryCreate` and `CFRelease`.
   - **Threads.** `DispatchQueue.main` becomes a `Dispatcher` interface (`SerialQueue` provided). The Worker thread becomes an OS-locked goroutine.
   - **The VideoOutput teardown.** It closes the texture on a fresh OS-locked goroutine after `Unregister` has run on main, which keeps the worker from waiting on itself.
   - **Swift array value semantics.** These are kept with `slices.Clone`.
   - **Traps that Go has no equivalent for.** Swift `as!` becomes a panic. For `Int32(CGFloat)`, Go converts silently where Swift traps; this is commented only.
   - **Dart → Go.** `await` becomes blocking calls; `ValueNotifier` becomes accessors plus listeners; the method channel becomes `dispatcher().Sync`; and the static handler becomes the package function `OnVideoOutputResize`.
2. **`SetExitHandler`.** The user approved it. The default handler is `os.Exit(1)`, as upstream. A handler that does not exit must not return normally (use `runtime.Goexit`). Releasing a VideoOutput whose `_init` was cut short this way is a no-op.
3. **Exported surface for layer 2.** Swift already makes these public:
   - `VideoOutput.SetSize` (Swift `setSize`);
   - `VideoOutput.Release` (dropping the creator's strong reference);
   - `MPVVideoOutParams.Dw/Dh/Rotate` and `GetVideoOutParams`.
4. **Test seams.** These are unexported: `copyPixelBufferHeldHook`, `queryDecodersHook`, the `videoOutputManager` interface, and the `closed` channel.

Known upstream bugs are kept on purpose:

- no FLIP_Y;
- `glFlush` is the only sync;
- the texture cache is never flushed on resize;
- `exit(1)` on failure;
- `mpv_get_property` is called on the render thread;
- there is one `main.Sync` per frame;
- the `deletePixeBuffer` typo is kept.

## Findings

- **Orientation.** On both paths, buffer row 0 is the top of the picture, so layer 2 needs no flip.
- **Texture target.** `CVOpenGLTextureGetTarget` returns `GL_TEXTURE_RECTANGLE` (0x84F5).
- **IOSurface backing.** The pixel buffers are backed by IOSurfaces, with only the Metal-compatibility key set, as upstream.
- **Rotation.** For a file with a 90° display matrix, mpv reports `rotate=270`. Both paths produce a 48x64 buffer.
  - The HW path rotates the picture.
  - **The SW path does not rotate.** mpv's software renderer ignores rotation, so the picture is letterboxed upright at 48x36 inside 48x64. media_kit passes the same parameters, so it would behave the same.
- **Anamorphic.** The display size (85x48) is used throughout.
- **Leak growth (R§2.4 #1).** On the HW path, every stale IOSurface keeps one extra retain and use count, held by the CVOpenGLTextureCache, until the texture closes. After 6 resizes, that is 6 surfaces. The SW path has no growth.
- **The first update callback.** mpv calls it synchronously inside `mpv_render_context_set_update_callback`. That call runs on the worker for HW and on main for SW.
- **Shutdown order.** Calling `mpv_terminate_destroy` before the texture closes makes mpv abort.
- **HW vs SW pixels.** The two paths differ by at most 1 per channel, and both are within ±24 of the ffmpeg reference.
- **Decoders.** All 7 files in the matrix render on both paths. HEVC and VP9 use `videotoolbox` on the HW path and `videotoolbox-copy` on the SW path.

## For layer 2

- **Texture close is asynchronous after `Dispose`/`Release`.** Main must keep running until the close happens, and `mpv_terminate_destroy` is safe only afterwards. Upstream relies on Dart's 5 s delay for this. Layer 1 exports no wait, because that would be a new API you have not approved.
- **`CreateNativeVideoController` blocks until the first resize.** It must not be called on main, and on non-darwin platforms it blocks forever. `OnVideoParams` must not be called from main or from code that main waits on.
- **Exit handler.** A handler that ends a goroutine with `runtime.Goexit` instead of exiting may leak the half-built texture.

## Test results (darwin, 2026-12-11, HEAD 0b40c00)

| Check | Result |
|---|---|
| `gofmt -l pkg internal` | clean |
| `go vet ./...` with GOOS darwin, windows, linux | clean |
| `go vet -tags mediakit_trace` (darwin `./...`, windows/linux `./pkg/...`) | clean |
| `go test ./...` (unit + integration, real libmpv and GL) | pass (pkg/mediakit 15 s) |
| `go test -tags mediakit_trace ./pkg/mediakit/... ./internal/...` (8 hand-written golden traces + ffmpeg pixel reference) | pass |
| `go test -race ./pkg/mediakit/` | pass |
| `GOOS=freebsd go build` | fails in purego fakecgo; this fails at baseline too and is out of scope |

**Reviews.** Every task passed a spec and quality review. A whole-branch review followed, and it raised 3 Important findings and 11 minors. All 14 were fixed and passed a scoped re-review. For the goldens, a reviewer derived every line independently from the Swift source.

The Flutter build of media_kit's example (plan §6, option C) was not run, because you did not approve it.
