# media_kit_video native rendering core: source research for a faithful Go port

- Repository: https://github.com/media-kit/media-kit
- Commit: `16ea5564266ae7e6a53df62c6cff4ba69e9288d9` (depth-1 clone, `git status` clean)
- Package versions at this commit: `media_kit_video` 2.0.1 (`media_kit_video/pubspec.yaml:5`), `media_kit` 1.2.6 (`media_kit/pubspec.yaml:5`)
- All paths below are relative to the repo root. Line ranges were read from the files at this commit.
- Constant values come from: macOS SDK headers (`xcrun --show-sdk-path` → `MacOSX.sdk/System/Library/Frameworks/{OpenGL,CoreVideo,CoreFoundation}.framework/Headers`), libmpv headers at `/opt/local/include/mpv` (client API `MPV_MAKE_VERSION(2, 6)`, `client.h:251`), and Android NDK r28 sysroot `usr/include/{EGL,GLES2}` for Khronos/ANGLE EGL+GLES values. D3D11/DXGI headers were not available on this machine, so those values are marked "value to look up".
- The repo builds the darwin plugin against **mpv v0.36.0 headers** (`media_kit_video/common/darwin/Makefile:6-7`, downloaded from GitHub tag `v0.36.0`), not 0.42. Every render-API enum used is numerically the same in the 0.42 headers listed below.

---

## 1. Files in scope (with line counts)

### Darwin shared (macOS + iOS). Real files live in `common/darwin`; `macos/.../plugin/common/*.swift` and `ios/.../plugin/common/*.swift` are **symlinks** to them.
| File | Lines |
|---|---|
| `media_kit_video/common/darwin/Classes/plugin/MPVHelpers.swift` | 37 |
| `media_kit_video/common/darwin/Classes/plugin/MPVVideoOutParams.swift` | 59 |
| `media_kit_video/common/darwin/Classes/plugin/MediaKitVideoPlugin.swift` | 168 |
| `media_kit_video/common/darwin/Classes/plugin/ResizableTextureProtocol.swift` | 12 |
| `media_kit_video/common/darwin/Classes/plugin/SafeResizableTexture.swift` | 48 |
| `media_kit_video/common/darwin/Classes/plugin/SwappableObjectManager.swift` | 108 |
| `media_kit_video/common/darwin/Classes/plugin/TextureSW.swift` | 154 |
| `media_kit_video/common/darwin/Classes/plugin/TextureSWContext.swift` | 40 |
| `media_kit_video/common/darwin/Classes/plugin/UtilsProtocol.swift` | 6 |
| `media_kit_video/common/darwin/Classes/plugin/VideoOutput.swift` | 202 |
| `media_kit_video/common/darwin/Classes/plugin/VideoOutputConfiguration.swift` | 33 |
| `media_kit_video/common/darwin/Classes/plugin/VideoOutputManager.swift` | 56 |
| `media_kit_video/common/darwin/Classes/plugin/Worker.swift` | 76 |
| `media_kit_video/common/darwin/Classes/stub/MediaKitVideoPlugin.swift` | 9 |
| `media_kit_video/common/darwin/Makefile` | 29 |
| `media_kit_video/common/darwin/Podspec/media_kit_utils.rb` | (build helper; read lines 1-80) |

### macOS-only
| File | Lines |
|---|---|
| `media_kit_video/macos/media_kit_video/Sources/media_kit_video/plugin/TextureHW.swift` | 212 |
| `media_kit_video/macos/media_kit_video/Sources/media_kit_video/plugin/gl/OpenGLHelpers.swift` | 264 |
| `media_kit_video/macos/media_kit_video/Sources/media_kit_video/plugin/gl/TextureGLContext.swift` | 45 |
| `media_kit_video/macos/media_kit_video/Sources/media_kit_video/plugin/Utils.swift` | 37 |
| `media_kit_video/macos/media_kit_video/Package.swift` | 59 |
| `media_kit_video/macos/media_kit_video.podspec` | 49 |

### iOS-only (reference only; same structure as macOS with GLES)
| File | Lines |
|---|---|
| `media_kit_video/ios/media_kit_video/Sources/media_kit_video/plugin/TextureHW.swift` | 209 |
| `media_kit_video/ios/media_kit_video/Sources/media_kit_video/plugin/gles/OpenGLESHelpers.swift` | 181 |
| `media_kit_video/ios/media_kit_video/Sources/media_kit_video/plugin/gles/TextureGLESContext.swift` | 57 |
| `media_kit_video/ios/media_kit_video/Package.swift` | 59 |

### Windows
| File | Lines |
|---|---|
| `media_kit_video/windows/angle_surface_manager.h` | 134 |
| `media_kit_video/windows/angle_surface_manager.cc` | 307 |
| `media_kit_video/windows/video_output.h` | 130 |
| `media_kit_video/windows/video_output.cc` | 462 |
| `media_kit_video/windows/video_output_manager.h` | 85 |
| `media_kit_video/windows/video_output_manager.cc` | 56 |
| `media_kit_video/windows/thread_pool.h` | 91 |
| `media_kit_video/windows/utils.h` | 33 |
| `media_kit_video/windows/utils.cc` | 107 |
| `media_kit_video/windows/media_kit_video_plugin.h` | 57 |
| `media_kit_video/windows/media_kit_video_plugin.cc` | 217 |
| `media_kit_video/windows/media_kit_video_plugin_c_api.cc` | 33 |
| `media_kit_video/windows/include/media_kit_video/media_kit_video_plugin_c_api.h` | 30 |
| `media_kit_video/windows/CMakeLists.txt` | (link list read: lines 1-80) |

### Linux
| File | Lines |
|---|---|
| `media_kit_video/linux/include/media_kit_video/video_output.h` | 110 |
| `media_kit_video/linux/video_output.cc` | 492 |
| `media_kit_video/linux/include/media_kit_video/texture_gl.h` | 35 |
| `media_kit_video/linux/texture_gl.cc` | 278 |
| `media_kit_video/linux/include/media_kit_video/texture_sw.h` | 42 |
| `media_kit_video/linux/texture_sw.cc` | 64 |
| `media_kit_video/linux/include/media_kit_video/video_output_manager.h` | 75 |
| `media_kit_video/linux/video_output_manager.cc` | 75 |
| `media_kit_video/linux/include/media_kit_video/media_kit_video_plugin.h` | 34 |
| `media_kit_video/linux/media_kit_video_plugin.cc` | 208 |
| `media_kit_video/linux/include/media_kit_video/utils.h` | 13 |
| `media_kit_video/linux/utils.cc` | 18 |
| `media_kit_video/linux/CMakeLists.txt` | (pkg-config list read: lines 28-91) |

### Dart
| File | Lines |
|---|---|
| `media_kit_video/lib/src/video_controller/video_controller.dart` | 164 |
| `media_kit_video/lib/src/video_controller/platform_video_controller.dart` | 157 |
| `media_kit_video/lib/src/video_controller/native_video_controller/real.dart` | 299 |
| `media_kit_video/lib/src/utils/query_decoders.dart` | 68 |
| `media_kit_video/lib/src/video/video_texture.dart` | 534 (Texture widget section 380-450 read) |
| `media_kit/lib/src/player/native/player/real.dart` | 3009 (relevant sections read: 60-130, 985-1005, 1220-1265, 2380-2600, 2609-2686) |
| `media_kit/lib/src/player/platform_player.dart` | (lines 118-160, 405-545 read) |
| `media_kit/lib/src/player/native/core/initializer.dart`, `initializer_native_callable.dart`, `initializer_isolate.dart` | (create paths read) |

Native in-scope total (swift/cc/h, excluding example): 5317 lines.

---

## 2. macOS

### 2.0 Class overview (macOS)

| Class | File | Role |
|---|---|---|
| `MediaKitVideoPlugin` | `common/darwin/Classes/plugin/MediaKitVideoPlugin.swift:7-168` | Flutter method channel `com.alexmercerind/media_kit_video`; owns one `VideoOutputManager`. |
| `VideoOutputManager` | `common/darwin/Classes/plugin/VideoOutputManager.swift:7-56` | `[Int64: VideoOutput]` map keyed by mpv handle. No locking; always called on main thread (method channel handler). |
| `VideoOutputConfiguration` | `common/darwin/Classes/plugin/VideoOutputConfiguration.swift:1-33` | `width: Int64?`, `height: Int64?`, `enableHardwareAcceleration: Bool`; parsed from dict where width/height are **strings** (`Int64("null")` → nil). |
| `VideoOutput` | `common/darwin/Classes/plugin/VideoOutput.swift:16-202` | Owns a `Worker`, the chosen texture (HW/SW wrapped in `SafeResizableTexture`), texture id, `currentSize`, fixed `width/height`. |
| `Worker` | `common/darwin/Classes/plugin/Worker.swift:4-76` | One dedicated `Thread` + FIFO job queue + `DispatchSemaphore`. |
| `SafeResizableTexture` | `common/darwin/Classes/plugin/SafeResizableTexture.swift:12-48` | `NSRecursiveLock` around `resize`/`render`; `copyPixelBuffer` is **not** locked. |
| `ResizableTextureProtocol` | `common/darwin/Classes/plugin/ResizableTextureProtocol.swift:9-12` | `resize(CGSize)`, `render(CGSize)` + `FlutterTexture.copyPixelBuffer`. |
| `SwappableObjectManager<T>` | `common/darwin/Classes/plugin/SwappableObjectManager.swift:16-108` | Available/ready/current buffer pools. |
| `TextureHW` | `macos/.../plugin/TextureHW.swift:9-212` | CGL context + `CVOpenGLTextureCache` + mpv OpenGL render context; 3 × `TextureGLContext`. |
| `TextureGLContext` | `macos/.../plugin/gl/TextureGLContext.swift:5-45` | One CVPixelBuffer + CVOpenGLTexture + depth renderbuffer + FBO. |
| `OpenGLHelpers` | `macos/.../plugin/gl/OpenGLHelpers.swift:5-264` | Static CGL/CV/GL helper functions. |
| `TextureSW` | `common/darwin/Classes/plugin/TextureSW.swift:15-154` | mpv SW render context; 3 × `TextureSWContext`. |
| `TextureSWContext` | `common/darwin/Classes/plugin/TextureSWContext.swift:5-40` | One CVPixelBuffer. |
| `MPVHelpers` | `common/darwin/Classes/plugin/MPVHelpers.swift:8-37` | `checkError` (logs + `exit(1)`), `getVideoOutParams`. |
| `MPVVideoOutParams` | `common/darwin/Classes/plugin/MPVVideoOutParams.swift:5-59` | `dw`, `dh`, `rotate` (Int64) parsed from `video-out-params` node map. |
| `Utils` (macOS) | `macos/.../plugin/Utils.swift:3-37` | Native fullscreen toggle (`NSWindow.toggleFullScreen`). Not video. |
| stub `MediaKitVideoPlugin` | `common/darwin/Classes/stub/MediaKitVideoPlugin.swift:7-9` | Empty plugin used when no libmpv package is present (`Package.swift:51-53`, podspec `:45-47`). |

### 2.1 Render flow, HW (`TextureHW`, OpenGL via CGL)

**Construction** happens on the `Worker` thread (`VideoOutput.init` enqueues `_init`, `VideoOutput.swift:60-62`; `_init` builds `TextureHW`, `VideoOutput.swift:93-105`). `TextureHW.init` (`TextureHW.swift:23-36`), in order:

1. `OpenGLHelpers.createPixelFormat()` (`OpenGLHelpers.swift:6-26`). Attributes, verbatim and in order (comment `// from mpv`, line 7):
   ```
   kCGLPFAOpenGLProfile,                                   // 99
   CGLPixelFormatAttribute(kCGLOGLPVersion_3_2_Core.rawValue), // 0x3200
   kCGLPFAAccelerated,                                     // 73
   kCGLPFADoubleBuffer,                                    // 5
   kCGLPFAColorSize, _CGLPixelFormatAttribute(rawValue: 64), // 8, 64
   kCGLPFAColorFloat,                                      // 58
   kCGLPFABackingStore,                                    // 76
   kCGLPFAAllowOfflineRenderers,                           // 96
   kCGLPFASupportsAutomaticGraphicsSwitching,              // 101
   _CGLPixelFormatAttribute(rawValue: 0),                  // terminator
   ```
   `CGLChoosePixelFormat(attributes, &pixelFormat, &npix)`; the return code is **ignored**, and `pixelFormat!` is force-unwrapped, so a nil pixel format crashes (`:21-25`).
2. `OpenGLHelpers.createContext(pixelFormat)` (`:28-40`): `CGLCreateContext(pixelFormat, nil /*no share*/, &context)`. If `error != kCGLNoError`, then `NSLog(String(cString: CGLErrorString(error)))` and `exit(1)` (`:32-37`). **No sharing** with Flutter's context: interop is only through CVPixelBuffer/IOSurface.
3. `OpenGLHelpers.createTextureCache(context, pixelFormat)` (`:42-59`): `CVOpenGLTextureCacheCreate(kCFAllocatorDefault, nil /*cacheAttributes*/, context, pixelFormat, nil /*textureAttributes*/, &textureCache)`. Failure is caught only by `assert(cvret == kCVReturnSuccess)`, which is compiled out in release builds, and then `textureCache!` crashes.
4. `super.init()`, then `initMPV()` runs **synchronously** on the worker thread (`TextureHW.swift:33-35`).

**`initMPV`** (`TextureHW.swift:60-106`):
1. `CGLSetCurrentContext(context)` (`:61`)
2. `api = "opengl"` (`MPV_RENDER_API_TYPE_OPENGL`) as a C string (`:67-69`)
3. `mpv_opengl_init_params{ get_proc_address: TextureHW.getProcAddress, get_proc_address_ctx: nil }` (`:70-76`)
4. params, in order (`:78-90`):
   - `{MPV_RENDER_PARAM_API_TYPE (1), "opengl"}`
   - `{MPV_RENDER_PARAM_OPENGL_INIT_PARAMS (2), &procAddress}`
   - `mpv_render_param()`, which is `{0 /*INVALID*/, nil}` terminator

   The init-params pointer is taken inside a `withUnsafeMutableBytes` closure and escapes it. That is technically UB in Swift, but it works because mpv reads it only during create.
5. `MPVHelpers.checkError(mpv_render_context_create(&renderContext, handle, &params))`: on `< 0` it logs `mpv_error_string` and calls `exit(1)` (`MPVHelpers.swift:9-13`)
6. `mpv_render_context_set_update_callback(renderContext, cb, Unmanaged.passUnretained(self))` (`:96-105`). The callback (mpv thread) does `unsafeBitCast(ctx, to: TextureHW.self)` and `DispatchQueue.main.async { that.updateCallback() }`.
7. Deferred (`:62-65`): `OpenGLHelpers.checkError("initMPV")` (`glGetError`, log only), then `CGLSetCurrentContext(nil)`.

**`getProcAddress`** (`TextureHW.swift:193-211`):
`CFStringCreateWithCString(kCFAllocatorDefault, name, kCFStringEncodingASCII /*0x0600*/)`, then `CFBundleGetBundleWithIdentifier("com.apple.opengl")`, then `CFBundleGetFunctionPointerForName(bundle, symbol)`. If nil it logs `"Cannot get OpenGL function pointer!"` and returns nil. ARC releases the CFString; a Go port must `CFRelease` it. A new bundle lookup happens on every call.

**`resize(size)`** (`TextureHW.swift:119-151`, called on the worker thread via `SafeResizableTexture` lock):
1. If `size.width == 0 || size.height == 0`, return.
2. `NSLog("TextureGL: resize: WxH")`
3. `createPixelBuffer(size)`, which runs `disposePixelBuffer()` (= `textureContexts.reinit(objects: [], skipCheckArgs: true)`; this drops all old `TextureGLContext`s, whose `deinit` runs immediately on this thread unless something else still retains them) and then `textureContexts.reinit(objects: [ctxA, ctxB, ctxC], skipCheckArgs: true)`. Each is a new `TextureGLContext(context:, textureCache:, size:)` (3 buffers).

**`TextureGLContext.init`** (`TextureGLContext.swift:12-37`). Order:
1. `pixelBuffer = OpenGLHelpers.createPixelBuffer(size)` (`OpenGLHelpers.swift:61-80`):
   `CVPixelBufferCreate(kCFAllocatorDefault, Int(w), Int(h), kCVPixelFormatType_32BGRA /*'BGRA' = 0x42475241*/, attrs, &pb)`.
   The attrs dictionary has exactly **one key**: `kCVPixelBufferMetalCompatibilityKey: true` (CFBoolean). No `kCVPixelBufferIOSurfacePropertiesKey`, no OpenGL-compatibility key, no bytes-per-row alignment. **No IOSurface API is called anywhere.** (Whether the buffer is IOSurface-backed is decided implicitly by CoreVideo; see Open questions.)
2. `texture = OpenGLHelpers.createTexture(textureCache, pixelBuffer)` (`:82-101`): `CVOpenGLTextureCacheCreateTextureFromImage(kCFAllocatorDefault, textureCache, pixelBuffer, nil /*attributes*/, &texture)`.
3. `renderBuffer = OpenGLHelpers.createRenderBuffer(context, size)` (`:103-128`):
   - `CGLSetCurrentContext(context)`
   - `glGenRenderbuffers(1, &rb)`; `glBindRenderbuffer(GL_RENDERBUFFER /*0x8D41*/, rb)`
   - `glRenderbufferStorage(GL_RENDERBUFFER, GL_DEPTH24_STENCIL8 /*0x88F0*/, w, h)`
   - deferred (reverse order): `glBindRenderbuffer(GL_RENDERBUFFER, 0)`; `checkError("createRenderBuffer")`; `CGLSetCurrentContext(nil)`
4. `frameBuffer = OpenGLHelpers.createFrameBuffer(context:, renderBuffer:, texture:, size:)` (`:130-184`):
   - `CGLSetCurrentContext(context)`
   - `name = CVOpenGLTextureGetName(texture)`
   - `glBindTexture(GL_TEXTURE_RECTANGLE /*0x84F5*/, name)` (target is hard-coded; `CVOpenGLTextureGetTarget` is never called)
   - `glTexParameteri(GL_TEXTURE_RECTANGLE, GL_TEXTURE_MAG_FILTER /*0x2800*/, GL_LINEAR /*0x2601*/)`
   - `glTexParameteri(GL_TEXTURE_RECTANGLE, GL_TEXTURE_MIN_FILTER /*0x2801*/, GL_LINEAR)`
   - `glViewport(0, 0, w, h)`
   - `glGenFramebuffers(1, &fb)`; `glBindFramebuffer(GL_FRAMEBUFFER /*0x8D40*/, fb)`
   - `glFramebufferTexture2D(GL_FRAMEBUFFER, GL_COLOR_ATTACHMENT0 /*0x8CE0*/, GL_TEXTURE_RECTANGLE, name, 0)`
   - `glFramebufferRenderbuffer(GL_FRAMEBUFFER, GL_DEPTH_ATTACHMENT /*0x8D00*/, GL_RENDERBUFFER, rb)`. The depth24/stencil8 buffer is attached as **depth only**.
   - **No `glCheckFramebufferStatus`** on macOS (iOS has one, `OpenGLESHelpers.swift:113-117`).
   - deferred (reverse order of declaration): `glBindFramebuffer(GL_FRAMEBUFFER, 0)`; `glBindTexture(GL_TEXTURE_RECTANGLE, 0)`; `checkError("createFrameBuffer")`; `CGLSetCurrentContext(nil)`

**`render(size)`** (`TextureHW.swift:157-191`, worker thread, under `SafeResizableTexture` lock):
1. `textureContext = textureContexts.nextAvailable()`; if nil, return (no render).
2. `CGLSetCurrentContext(context)`
3. `glBindFramebuffer(GL_FRAMEBUFFER, textureContext.frameBuffer)`
4. `mpv_opengl_fbo{ fbo: Int32(frameBuffer), w: Int32(size.width), h: Int32(size.height), internal_format: 0 }`
5. params: `[{MPV_RENDER_PARAM_OPENGL_FBO (3), &fbo}, {MPV_RENDER_PARAM_INVALID (0), nil}]`. **No `FLIP_Y`, no `DEPTH`, no `BLOCK_FOR_TARGET_TIME`, no `SKIP_RENDERING`.**
6. `mpv_render_context_render(renderContext, &params)`. The return value is ignored.
7. `glFlush()`: the **only** GPU sync (no `glFinish`, no fence, no `CGLFlushDrawable`).
8. `textureContexts.pushAsReady(textureContext)`
9. deferred (reverse order): `glBindFramebuffer(GL_FRAMEBUFFER, 0)`; `checkError("render")`; `CGLSetCurrentContext(nil)`. These run **after** `pushAsReady`.

Then, back in `VideoOutput._updateCallback`: `DispatchQueue.main.sync { registry.textureFrameAvailable(textureId) }` (`VideoOutput.swift:175-180`).

**`copyPixelBuffer()`** (Flutter raster thread) (`TextureHW.swift:51-58`): `textureContexts.current`; if nil it returns nil, else `Unmanaged.passRetained(current.pixelBuffer)`. This is a +1 retain handed to Flutter, which releases it.

**Never called on macOS:** `mpv_render_context_update`, `mpv_render_context_report_swap`, `mpv_render_context_get_info`, `MPV_RENDER_PARAM_ADVANCED_CONTROL`, `MPV_RENDER_PARAM_FLIP_Y` (the repo-wide grep finds `FLIP_Y` only in `linux/texture_gl.cc:246`; `update`/`report_swap` have zero hits).

### 2.2 Render flow, SW (`TextureSW`, mpv `sw` API)

**Construction** (`TextureSW.swift:26-38`): stores handle/callback, `super.init()`, then `DispatchQueue.main.async { self.initMPV() }`. So the SW render context is created **asynchronously on the main thread**, unlike HW, which is created synchronously on the worker.

**`initMPV`** (`:54-77`): params `[{MPV_RENDER_PARAM_API_TYPE, "sw"}, {MPV_RENDER_PARAM_INVALID, nil}]`, then `MPVHelpers.checkError(mpv_render_context_create(...))` (exit(1) on failure), then `mpv_render_context_set_update_callback`. The callback is the same as HW: `DispatchQueue.main.async { that.updateCallback() }`.

**`resize`** (`:84-104`): skips zero sizes. `NSLog("TextureSW: resize: WxH")`; `disposePixelBuffer()`, then `reinit` with 3 × `TextureSWContext(size:)`.

**`TextureSWContext.init`** (`TextureSWContext.swift:8-34`): `CVPixelBufferCreate(kCFAllocatorDefault, w, h, kCVPixelFormatType_32BGRA, [kCVPixelBufferMetalCompatibilityKey: true], &pb)`, the same single-key dictionary as HW. `assert` only.

**`render(size)`** (`TextureSW.swift:110-153`):
1. `nextAvailable()`; nil → return
2. `CVPixelBufferLockBaseAddress(pb, CVPixelBufferLockFlags(rawValue: 0))`. Flags = 0, i.e. read-write lock (not `kCVPixelBufferLock_ReadOnly`).
3. `ssize: [Int32] = [Int32(size.width), Int32(size.height)]`
4. `format = "bgr0"`. This matches the BGRA memory byte order of `kCVPixelFormatType_32BGRA`. The 4th byte is "uninitialized garbage" per mpv (`render.h` SW_FORMAT doc), but Flutter reads it as alpha.
5. `pitch: Int = CVPixelBufferGetBytesPerRow(pb)`. This is `Int` (64-bit), which correctly matches mpv's `size_t*` type for `SW_STRIDE`. The stride is **not** `4*w`; it is CoreVideo's (possibly padded) bytes per row.
6. `buffer = CVPixelBufferGetBaseAddress(pb)`
7. params, in order: `[{SW_SIZE (17), int32[2]*}, {SW_FORMAT (18), "bgr0"}, {SW_STRIDE (19), &pitch (size_t)}, {SW_POINTER (20), base}, {INVALID (0), nil}]`
8. `mpv_render_context_render(renderContext, &params)` (return ignored)
9. `textureContexts.pushAsReady(textureContext)`
10. deferred: `CVPixelBufferUnlockBaseAddress(pb, 0)`, which runs **after** `pushAsReady`.

**`deinit`** (`:40-43`): `disposePixelBuffer()`, then `disposeMPV()` (`mpv_render_context_set_update_callback(rc, nil, nil)`; `mpv_render_context_free(rc)`, `:79-82`).

### 2.3 Buffers and threads (macOS)

**`SwappableObjectManager` semantics** (`SwappableObjectManager.swift:16-108`). The header comment is `:3-15`:
- State: `available: [T]` (FIFO), `ready: [T]` (FIFO), `_current: T?`. All access goes through one `NSRecursiveLock`.
- `nextAvailable()`: `available.removeFirst()` or nil (`:45-57`). This is the buffer that **mpv renders into**.
- `pushAsReady(obj)`: `ready.append(obj)`, then `updateCurrent()` (`:59-67`).
- `updateCurrent()`: if `ready` is non-empty, `next = ready.removeFirst()`; `old = _current`; `_current = next`; if old is non-nil, `available.append(old)` (`:78-101`). Because `updateCurrent` runs on every push, `ready` never holds more than one item in practice. The just-rendered buffer **immediately becomes `current`** (what Flutter shows), and the previously shown buffer goes to the back of `available`.
- `current` getter: locked read of `_current` (`:69-76`), used by `copyPixelBuffer`.
- `reinit(objects:)`: under the lock, sets `available = objects`, `ready = []`, `_current = nil` (`:30-43`). After a resize, `copyPixelBuffer` returns nil until the first render.
- `checkArgs` only logs `"SwappableObjectManager: require at least two objects to work"` if count < 2 (`:103-107`). Both textures pass `skipCheckArgs: true` everywhere.
- Buffer count: **3** for HW (`TextureHW.swift:131-150`) and SW (`TextureSW.swift:96-103`). The initial manager is created with `[]` (`TextureHW.swift:18-21`, `TextureSW.swift:21-24`).
- Steady-state sequence with buffers A,B,C: render A → current=A, avail=[B,C]; render B → current=B, avail=[C,A]; render C → current=C, avail=[A,B]; render A ... So a buffer is rewritten two renders after it stopped being current.

**`Worker`** (`Worker.swift:4-76`): `init` creates `Thread(block: loop)` and starts it. `enqueue` appends under the lock, then `semaphore.signal()`. `loop`: `semaphore.wait()`; if canceled, return; else `queue.removeFirst()()` (jobs run outside the lock). `cancel()` sets `canceled = true`, signals, and calls `thread.cancel()`. Jobs still pending after cancel are **dropped** (the loop returns at the next wake). The source cites a StackOverflow URL (`:3`).

**Who does what on which thread (macOS):**
| Action | Thread | Citation |
|---|---|---|
| Method channel `Create/SetSize/Dispose` | main | `MediaKitVideoPlugin.swift:49-67` |
| `VideoOutput.init` (stores config, enqueues `_init`) | main | `VideoOutput.swift:42-63` |
| `TextureHW.init` incl. CGL pixel format/context, texture cache, `mpv_render_context_create` (opengl) | worker | `VideoOutput.swift:79-119`, `TextureHW.swift:23-36` |
| `TextureSW` object creation | worker; its `mpv_render_context_create` (sw) runs on **main** (async) | `TextureSW.swift:35-37` |
| `registry.register(texture)` + first `textureUpdateCallback(textureId, 0x0)` | main via `DispatchQueue.main.sync` from worker | `VideoOutput.swift:121-135` |
| mpv update callback | mpv internal thread → `DispatchQueue.main.async` | `TextureHW.swift:98-103`, `TextureSW.swift:69-74` |
| `VideoOutput.updateCallback` → `worker.enqueue(_updateCallback)` | main → worker | `VideoOutput.swift:147-151` |
| `videoSize` incl. `mpv_get_property("video-out-params")` (only when width or height is nil) | worker | `VideoOutput.swift:183-201` |
| `texture.resize(size)` (buffer recreation) | worker | `VideoOutput.swift:160-169` |
| `textureUpdateCallback(textureId, size)` → `invokeMethod("VideoOutput.Resize")` | main via `main.sync` from worker | `VideoOutput.swift:164-168` |
| `texture.render(size)` | worker | `VideoOutput.swift:175` |
| `registry.textureFrameAvailable(textureId)` | main via `main.sync` from worker | `VideoOutput.swift:176-180` |
| `copyPixelBuffer` | Flutter raster thread | `TextureHW.swift:51-58` |
| `setSize` writes `width/height` | worker (enqueued) | `VideoOutput.swift:72-77` |
| `registry.unregisterTexture` | main (async) | `VideoOutput.swift:137-145` |

**Update-callback → render → notify (per frame), exact sequence:**
1. mpv thread: update callback → `DispatchQueue.main.async`
2. main: `TextureHW/SW.updateCallback` closure → `VideoOutput.updateCallback()` (through `[weak self]`, `VideoOutput.swift:98-103 / 111-116`) → `worker.enqueue { self._updateCallback() }`
3. worker `_updateCallback` (`VideoOutput.swift:153-181`):
   - `size = videoSize`; if `w==0 || h==0`, return
   - if `currentSize != size`: `currentSize = size`; `texture.resize(size)`; `main.sync { textureUpdateCallback(textureId, size) }`
   - if `disposed`, return
   - `texture.render(size)`; `main.sync { registry.textureFrameAvailable(textureId) }`

   One render per update callback; there is no coalescing and no `mpv_render_context_update` check.

**`videoSize` computation** (`VideoOutput.swift:183-201`): if both `width` and `height` are non-nil, the result is `(width, height)` (fixed). Otherwise `params = getVideoOutParams(handle)` and `width ?? (rotate==0||rotate==180 ? dw : dh)`, `height ?? (rotate==0||rotate==180 ? dh : dw)`. `getVideoOutParams` (`MPVHelpers.swift:16-36`) does `mpv_get_property(handle, "video-out-params", MPV_FORMAT_NODE, &node)` (return ignored), requires `MPV_FORMAT_NODE_MAP` with num>0, reads only INT64 keys `dw`, `dh`, `rotate` (`MPVVideoOutParams.swift:26-58`), and calls `mpv_free_node_contents` in `defer`. In practice the Dart side always sends `SetSize` with `dw/dh` once `video-params` arrive (see §5), so after the first frame the size is usually the fixed path.

**Resize handling (what is recreated, order):** on the worker, `texture.resize` runs under the `SafeResizableTexture` lock: (1) all 3 old `TextureGLContext`s are dropped by `reinit([])`. Their `deinit` runs `deletePixeBuffer` (no-op), `deleteTexture` (`glDeleteTextures` on the CV texture's name), `deleteRenderBuffer` (`glDeleteRenderbuffers`), `deleteFrameBuffer` (`glDeleteFramebuffers`), each wrapped in `CGLSetCurrentContext(ctx)…(nil)` (`TextureGLContext.swift:39-44`, `OpenGLHelpers.swift:202-254`). ARC then releases `CVOpenGLTexture` and `CVPixelBuffer`. (2) Three new contexts are created as in §2.1. (3) `main.sync` sends `VideoOutput.Resize` with the **same texture id** and new size; the texture id never changes on macOS. **The CGL context, pixel format, texture cache and mpv render context are not recreated on resize**, and the texture cache is **not flushed** on resize.

**Teardown order (macOS):**
1. Dart `VideoOutputManager.Dispose` → main: `videoOutputs[handle] = nil` (`VideoOutputManager.swift:46-55`). `VideoOutput` is released (its `deinit` may run later, on the worker, if a queued job still holds `self` strongly).
2. `VideoOutput.deinit` (`VideoOutput.swift:65-70`): `worker.cancel()`; `disposed = true`; `disposeTextureId()` → `DispatchQueue.main.async { registry.unregisterTexture(id) }`.
3. When Flutter drops its reference to the `SafeResizableTexture` (after unregister), `TextureHW.deinit` (`TextureHW.swift:38-49`) runs on whatever thread releases it last, in this order: `disposePixelBuffer()` (3 × GL deletes as above); `disposeMPV()` = `CGLSetCurrentContext(ctx)`; `mpv_render_context_set_update_callback(rc, nil, nil)`; `mpv_render_context_free(rc)`; `checkError("disposeMPV")`; `CGLSetCurrentContext(nil)` (`:108-117`); `OpenGLHelpers.deleteTextureCache(cache)` = `CVOpenGLTextureCacheFlush(cache, 0)` only (`OpenGLHelpers.swift:195-200`); `deletePixelFormat` = `CGLReleasePixelFormat(pf)` (`:186-188`); `deleteContext` = `CGLSetCurrentContext(nil)`; `CGLReleaseContext(ctx)` (`:190-193`). After `deinit`, ARC releases the `CVOpenGLTextureCache` object (a Go port needs an explicit `CFRelease(cache)` there).
   - Comment at `TextureHW.swift:44-47` (verbatim): `// Deleting the context may cause potential RAM or VRAM memory leaks, as it` / `// is used in the \`deinit\` method of the \`TextureGLContext\`.` / `// Potential fix: use a counter, and delete it only when the counter reaches` / `// zero`
4. `TextureSW.deinit`: `disposePixelBuffer()`, then `disposeMPV()` (no GL) (`TextureSW.swift:40-43`).
5. Dart `Player.dispose` calls `mpv_terminate_destroy` only after a **5 s delay** (`media_kit/lib/src/player/native/player/real.dart:115-117`). The release hooks (which send `VideoOutputManager.Dispose`) run earlier in `super.dispose()` (`media_kit/lib/src/player/platform_player.dart:151-158`).

**How HW vs SW is chosen (macOS):** `enableHardwareAcceleration` from Dart (default `true`). On the iOS simulator it is forced to `false` (`VideoOutput.swift:20-28, 80-91`). On macOS the Dart flag is used as-is. **There is no fallback**: if CGL or the mpv OpenGL render context fails, the process exits (`exit(1)`) or crashes on a force-unwrap.

### 2.4 Known issues (macOS / darwin)

Verbatim comments:
- `macos/.../gl/OpenGLHelpers.swift:210-213`: `// BUG: \`glDeleteTextures\` does not release \`CVOpenGLTexture\`.` / `// \`CVOpenGLTextureCache\` retains a direct or indirect reference to` / `// \`IOSurface\`, which causes a memory leak until \`CVOpenGLTextureCache\` is` / `// released.`
- `macos/.../TextureHW.swift:44-47`: the context-deletion comment quoted above.
- `macos/.../gl/OpenGLHelpers.swift:198-199`: `// 'CVOpenGLTextureCacheRelease' is unavailable: Core Foundation objects are` / `// automatically memory managed`
- `macos/.../gl/OpenGLHelpers.swift:206-207` and `common/darwin/.../TextureSWContext.swift:37-38`: `// 'CVPixelBufferRelease' is unavailable: Core Foundation objects are` / `// automatically memory managed`
- `common/darwin/.../SafeResizableTexture.swift:11`: `// This class avoids data race when called from a thread`
- `common/darwin/.../VideoOutput.swift:89`: `"VideoOutput: warning: hardware rendering is disabled in the iOS simulator, due to an incompatibility with OpenGL ES"`
- iOS-only (`ios/.../gles/TextureGLESContext.swift:17-22`): `// Sometimes the frameBuffer created by \`createFrameBuffer\` has the status` / `// \`GL_FRAMEBUFFER_INCOMPLETE_ATTACHMENT\`, which makes it unusable.` / `// This seems to be because the pixelBuffer created by \`createPixelBuffer\`` / `// appears to be invalid, with no way to prevent or detect this.` / `// So we have to try several times to create a frameBuffer valid.` / `// This is usually the case after the second attempt.` That code retries 4× (`0...3`) and then `exit(1)` (`:23-49`). macOS has no such retry and no FBO status check.

The four requested checks:
1. **CVOpenGLTextureCache leak noted in OpenGLHelpers: CONFIRMED.** The comment is at `OpenGLHelpers.swift:210-213`. Code facts: `CVOpenGLTextureCacheFlush` is called **only** in `deleteTextureCache` from `TextureHW.deinit` (`OpenGLHelpers.swift:195-196`, `TextureHW.swift:41`), never on resize. On every resize 3 new CVOpenGLTextures are created from the same cache (`TextureHW.swift:128-151`), so stale cache entries (and their IOSurfaces) accumulate until the `TextureHW` dies. Also, `deleteTexture` calls `glDeleteTextures` on a GL name that is owned by the `CVOpenGLTexture`/cache (`OpenGLHelpers.swift:214-226`). The CVOpenGLTexture object itself is released by ARC when `TextureGLContext` deinitializes.
2. **Missing flip handling: CONFIRMED as "no FLIP_Y param passed", NOT confirmed as a visible bug.** macOS HW render params are only `OPENGL_FBO` + `INVALID` (`TextureHW.swift:182-185`), so mpv uses its default, `FLIP_Y = 0` ("render normally", `render.h` doc of `MPV_RENDER_PARAM_FLIP_Y`). Nothing in the repo (comments, CHANGELOG, README) reports upside-down output on macOS. Rendering into a non-default FBO with flip 0 is mpv's documented normal case. Linux passes `flip_y = 0` explicitly (`linux/texture_gl.cc:242-246`), which is equivalent; Windows passes nothing (`windows/video_output.cc:169-172`). A faithful port passes no FLIP_Y on macOS. Whether IOSurface row 0 = top of the image should be verified at runtime (Open questions).
3. **glFlush-only sync: CONFIRMED.** `TextureHW.render` calls `glFlush()` once after `mpv_render_context_render` (`TextureHW.swift:188`); there is no `glFinish`, fence (`glFenceSync`/`glClientWaitSync`), or `CVOpenGLTextureCache` flush per frame. The buffer becomes `current` immediately after (`:190`) and Flutter may sample it from Metal right away. The 3-buffer ring is the only protection against read/write overlap (`SwappableObjectManager.swift:14-15`).
4. **exit(1) on context failure: CONFIRMED** in two places: `OpenGLHelpers.createContext`, `CGLCreateContext` error → `NSLog(CGLErrorString)` + `exit(1)` (`OpenGLHelpers.swift:32-37`); and `MPVHelpers.checkError`, any negative mpv status (used for `mpv_render_context_create` in both HW and SW) → `NSLog("MPVHelpers: error: …")` + `exit(1)` (`MPVHelpers.swift:9-13`, `TextureHW.swift:92-94`, `TextureSW.swift:63-65`). `CGLChoosePixelFormat` failure is not checked and force-unwraps (crash) (`OpenGLHelpers.swift:23-25`).

Other behaviour/bugs found while reading (darwin):
- **Render-thread rule violation:** `mpv_get_property(handle, "video-out-params")` runs on the worker thread, which is also the mpv render thread (`VideoOutput.swift:192`, `MPVHelpers.swift:24`). mpv's `render.h` (context section) says a render thread must not call libmpv functions other than `mpv_render_*` and the functions marked safe; `mpv_get_property` is not marked safe (only `mpv_get_time_ns`, `mpv_wakeup` etc. are, `client.h`). The docs warn of timeouts and `"mpv_render_context_render() not being called or stuck."`.
- **`mpv_render_context_update` is never called** after update callbacks (allowed, since `ADVANCED_CONTROL` is not set; `render.h` says this is optional then), and every update callback triggers a full render.
- **The update callback uses `passUnretained(self)`** (`TextureHW.swift:104`, `TextureSW.swift:75`) and dereferences it later on main (`unsafeBitCast` inside the mpv callback, captured into a `main.async` block). If the texture is deallocated with callbacks still queued, that is a use-after-free risk. `disposeMPV` clears the callback before free, but blocks already queued on main still hold the raw pointer.
- **`copyPixelBuffer` is not covered by `SafeResizableTexture`'s lock** (`SafeResizableTexture.swift:36-38`); it relies on `SwappableObjectManager`'s own lock.
- **`_updateCallback` does `resize` before checking `disposed`** (`VideoOutput.swift:160-173`).
- **`textureUpdateCallback` and `textureFrameAvailable` use `DispatchQueue.main.sync` from the worker** (`VideoOutput.swift:121, 164, 176`), so the worker blocks on the main thread for every frame.
- **The SW render context is created asynchronously on main** while everything else runs on the worker (`TextureSW.swift:35-37`). `mpv_render_context_render` for SW then runs on the worker, so create and render happen on different threads. That is allowed by mpv ≥ API 1.105.
- **Escaping-pointer UB in Swift:** `procAddress` (`TextureHW.swift:78-90`) and `ssizePtr`/`pitchPtr` (`TextureSW.swift:133-139`) are pointers taken inside `with…` closures and used after the closure returns. A Go port should simply keep those values alive (`runtime.KeepAlive` / pinned C memory).
- **The CHANGELOG notes earlier darwin fixes:** `fix(darwin): \`mpv_render_context_free\` call`, `fix(darwin): memory leaks` (`media_kit_video/CHANGELOG.md:85-86`).

### 2.5 mpv options/properties relevant to video (macOS; also iOS)

| Name | Value | Where | When |
|---|---|---|---|
| `vid` | `no` | `media_kit/lib/src/player/native/player/real.dart:2389-2393` (options map) | **before `mpv_initialize`** via `mpv_set_option_string` (`initializer_native_callable.dart:41-49`, `initializer_isolate.dart:139-149`); skipped when `test` |
| `vo` | `PlayerConfiguration.vo`, default `'null'` (`media_kit/lib/src/player/platform_player.dart:536`; doc at `:440-443` says "Default: `null`") | `real.dart:2497` (`if (configuration.vo != null) 'vo': …`) | **after `mpv_initialize`**, as a property via `mpv_set_property_async` (or sync) with MPV_FORMAT_STRING (`real.dart:2515-2516, 2609-2631, 2674-2686`) |
| `scale`, `dscale` | `bilinear` | `real.dart:2467-2468` | after init (property) |
| `dither` | `no` | `real.dart:2469` | after init |
| `correct-downscaling`, `linear-downscaling`, `sigmoid-upscaling` | `no` | `real.dart:2474-2476` | after init |
| `hdr-compute-peak` | `no` | `real.dart:2477` | after init |
| `hr-seek` / `hr-seek-framedrop` | `yes` / `no` | `real.dart:2472-2473` | after init |
| `keep-open` / `idle` / `pause` | `yes` / `yes` / `yes` | `real.dart:2460-2462` | after init |
| `sub-ass`, `sub-visibility`, `secondary-sub-visibility` | `yes` if `libass` else `no` (default `libass=false` → `no`) | `real.dart:2504-2506` | after init |
| `osc` / `osd-level` | `no` / `0` (when `!configuration.osc`) | `real.dart:2490-2493` | after init |
| `vo` | `libmpv` (VideoControllerConfiguration.vo default) | `media_kit_video/lib/src/video_controller/native_video_controller/real.dart:119-122, 156-162` | after init, **before `VideoOutputManager.Create`** (so before render-context creation), via `mpv_set_property_string` (sync) (`real.dart:1232-1255` with `waitForInitialization: false`) |
| `hwdec` | `auto` (VideoControllerConfiguration.hwdec default for Windows/Linux/macOS/iOS) | same, `:121, :159` | same as above, right after `vo` |
| `vid` | `auto` | same, `:160` | same, right after `hwdec` |
| `video-out-params` | read (node map; `dw`, `dh`, `rotate`) | `MPVHelpers.swift:24` | on the worker, per update callback, when width/height not both fixed |
| `video-params` | observed (MPV_FORMAT_NODE) | `media_kit/.../real.dart:2543, 2060-2100` | from Player creation; drives Dart `SetSize` |
| `decoder-list` | read once (process-global cache) | `media_kit_video/lib/src/utils/query_decoders.dart:19-65` | before creating a VideoController; throws if `h264` is missing |

The darwin native code sets **no** mpv options itself (no `video-sync`, no `video-timing-offset`), unlike Windows and Linux. HW and SW use the same option set.

---

## 3. Windows (ANGLE / D3D11)

### 3.1 Render flow, HW

**Construction** (`windows/video_output.cc:20-108`). The constructor is called on a **detached `std::thread`** spawned by `VideoOutputManager::Create` (`video_output_manager.cc:19-27`). It posts the whole init into the single-thread `ThreadPool` and blocks on `future.wait()` (`:34, :107`). Inside the pool task:
1. `mpv_set_option_string(handle_, "video-sync", "audio")`; `mpv_set_option_string(handle_, "video-timing-offset", "0")` (`:35-36`). These run after `mpv_initialize` and before render-context creation.
2. If `configuration.enable_hardware_acceleration`, inside a `try` block:
   - `surface_manager_ = make_unique<ANGLESurfaceManager>(width_.value_or(1), height_.value_or(1))` (`:44-46`)
   - `surface_manager_->MakeCurrent(true)` (`:47`), which is never released at the end of init
   - `Resize(width_.value_or(1), height_.value_or(1))` (`:48`): registers a Flutter GPU-surface texture (see below)
   - `mpv_opengl_init_params{ [](auto, auto name){ return (void*)eglGetProcAddress(name); }, nullptr }` (`:49-54`)
   - params `[{API_TYPE, MPV_RENDER_API_TYPE_OPENGL}, {OPENGL_INIT_PARAMS, &gl_init_params}, {INVALID, nullptr}]` (`:55-59`)
   - if `mpv_render_context_create(...) == 0`: set the update callback `that->NotifyRender()` (called directly on the mpv thread) and set `is_hardware_acceleration_enabled = true` (`:61-76`)
   - `catch (...)`: do nothing (`:77-81`)
3. If not HW (SW fallback, also used when HW create returns non-zero): `pixel_buffer_ = make_unique<uint8_t[]>(1920*1080*4)` (`:86-87`); `Resize(w or 1, h or 1)`; params `[{API_TYPE, MPV_RENDER_API_TYPE_SW}, {INVALID}]`; if create == 0, set the same update callback (`:89-104`). **Note:** if HW threw after `surface_manager_` was assigned, `surface_manager_` stays non-null and both HW and SW branches in `Render`/`Resize` may run (see Known issues).

**`ANGLESurfaceManager(width, height)`** (`angle_surface_manager.cc:27-32`): `mutex_ = CreateMutex(NULL, FALSE, NULL)`; `Create()`; `instance_count_++`.

**`Create()`** (`:81-99`): `CleanUp(false)`; `CreateD3DTexture()`; `CreateEGLDisplay()`; `CreateAndBindEGLSurface()`; checks that `internal_handle_`/`handle_` are non-null. Each failure **throws** `std::runtime_error`.

**`CreateD3DTexture()`** (`:146-237`):
- Only if no device yet: feature levels `{D3D_FEATURE_LEVEL_11_0, 10_1, 10_0, 9_3}` (`:149-154`, comment "Not enabling Feature Level 12. It crashes directly on Windows 7."). On Windows 10 RTM or newer (`dwBuildNumber >= 10240` via `ntdll!RtlGetVersion`, `utils.cc:85-103`) it uses `adapter=NULL`, `D3D_DRIVER_TYPE_HARDWARE`. Otherwise `CreateDXGIFactory(__uuidof(IDXGIFactory))`, `EnumAdapters(0, &adapter)`, `D3D_DRIVER_TYPE_UNKNOWN`. Then `D3D11CreateDevice(adapter, driver_type, 0, 0, levels, 4, D3D11_SDK_VERSION, &device, 0, &context)`.
- `QueryInterface(IDXGIDevice)` → `SetGPUThreadPriority(5)` (`:181-186`). It logs the feature level.
- Texture desc: `Width=width_, Height=height_, Format=DXGI_FORMAT_B8G8R8A8_UNORM, MipLevels=1, ArraySize=1, SampleDesc{1,0}, Usage=D3D11_USAGE_DEFAULT, BindFlags=D3D11_BIND_RENDER_TARGET|D3D11_BIND_SHADER_RESOURCE, CPUAccessFlags=0, MiscFlags=D3D11_RESOURCE_MISC_SHARED` (`:192-204`).
- **Two textures**: internal (`CreateTexture2D` → `As<IDXGIResource>` → `GetSharedHandle(&internal_handle_)` → `AddRef()`), and external/public (same → `GetSharedHandle(&handle_)` → `AddRef()`) (`:213-234`).

**`CreateEGLDisplay()`** (`:239-271`), only if `display_ == EGL_NO_DISPLAY`: `eglGetProcAddress("eglGetPlatformDisplayEXT")`, then tries `eglGetPlatformDisplayEXT(EGL_PLATFORM_ANGLE_ANGLE, EGL_DEFAULT_DISPLAY, attrs)` + `eglInitialize(display, 0, 0)` with these attribute lists in order (`angle_surface_manager.h:97-128`):
1. `kD3D11DisplayAttributes`: `{EGL_PLATFORM_ANGLE_TYPE_ANGLE, EGL_PLATFORM_ANGLE_TYPE_D3D11_ANGLE, EGL_PLATFORM_ANGLE_ENABLE_AUTOMATIC_TRIM_ANGLE, EGL_TRUE, EGL_NONE}`
2. `kD3D11_9_3DisplayAttributes`: `{TYPE_ANGLE, TYPE_D3D11_ANGLE, MAX_VERSION_MAJOR_ANGLE, 9, MAX_VERSION_MINOR_ANGLE, 3, ENABLE_AUTOMATIC_TRIM_ANGLE, EGL_TRUE, EGL_NONE}`
3. `kD3D9DisplayAttributes`: `{TYPE_ANGLE, TYPE_D3D9_ANGLE, DEVICE_TYPE_ANGLE, DEVICE_TYPE_HARDWARE_ANGLE, EGL_NONE}`
4. `kWrapDisplayAttributes`: same as #1.

**`CreateAndBindEGLSurface()`** (`:273-307`):
- Only the first time (`context_ == EGL_NO_CONTEXT`): `eglChooseConfig(display_, kEGLConfigurationAttributes, &config_, 1, &count)` with `{EGL_RED_SIZE 8, EGL_GREEN_SIZE 8, EGL_BLUE_SIZE 8, EGL_ALPHA_SIZE 8, EGL_DEPTH_SIZE 8, EGL_STENCIL_SIZE 8, EGL_NONE}` (`.h:87-91`); `eglCreateContext(display_, config_, EGL_NO_CONTEXT, {EGL_CONTEXT_CLIENT_VERSION, 2, EGL_NONE})` (`.h:92-96`).
- Every call: `eglCreatePbufferFromClientBuffer(display_, EGL_D3D_TEXTURE_2D_SHARE_HANDLE_ANGLE, internal_handle_, config_, {EGL_WIDTH, w, EGL_HEIGHT, h, EGL_TEXTURE_TARGET, EGL_TEXTURE_2D, EGL_TEXTURE_FORMAT, EGL_TEXTURE_RGBA, EGL_NONE})` (`:289-299`).
- Then `glGenTextures(1, &t)`; `glBindTexture(GL_TEXTURE_2D, t)`; `eglBindTexImage(display_, surface_, EGL_BACK_BUFFER)`; `glTexParameteri(GL_TEXTURE_2D, MIN_FILTER, GL_NEAREST)`; `glTexParameteri(GL_TEXTURE_2D, MAG_FILTER, GL_NEAREST)` (`:300-305`). The texture `t` is never deleted.

**`Render()`** (`video_output.cc:158-199`, thread-pool thread) when `texture_id_ != 0`:
- HW: `surface_manager_->Draw(cb)`, where `Draw` = `WaitForSingleObject(mutex_, INFINITE)`; `MakeCurrent(true)` = `eglMakeCurrent(display_, surface_, surface_, context_)`; `cb()`; `SwapBuffers()` = **`glFinish()`**; `MakeCurrent(false)` = `eglMakeCurrent(display_, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT)`; `ReleaseMutex(mutex_)` (`angle_surface_manager.cc:50-57, 69-79`). The callback does `mpv_opengl_fbo{0, w, h, 0}` (**fbo = 0**, i.e. the pbuffer surface) and params `[{OPENGL_FBO, &fbo}, {INVALID}]`, then `mpv_render_context_render`. No FLIP_Y.
- SW: `size = {pixel_buffer_textures_.at(id)->width, ->height}`; `pitch = 4 * size[0]` (**`int`**); params `[{SW_SIZE, size}, {SW_FORMAT, "rgb0"}, {SW_STRIDE, &pitch}, {SW_POINTER, pixel_buffer_.get()}, {INVALID}]`; `mpv_render_context_render`.
- Then `registrar_->texture_registrar()->MarkTextureFrameAvailable(texture_id_)` in a try/catch.

**Flutter read (raster thread)**: the GPU-surface texture callback locks `textures_mutex_` and, if `texture_id_`, calls `surface_manager_->Read()`, which runs `WaitForSingleObject(mutex_)`; `d3d_11_device_context_->CopyResource(public, internal)`; `Flush()`; `ReleaseMutex`. It returns the `FlutterDesktopGpuSurfaceDescriptor` (`video_output.cc:311-321`, `angle_surface_manager.cc:59-67`).

### 3.2 Buffers and threads (Windows)

- HW: **2 D3D11 textures** (internal render target + public shared copy), synchronized by a Win32 mutex. The public texture is updated by `CopyResource` only when Flutter asks for a frame (`angle_surface_manager.cc:206-212` comment). SW: **1 CPU buffer** of fixed size 1920×1080×4 bytes, handed to Flutter as a `FlutterDesktopPixelBuffer` (no double buffering).
- Threads: method channel on the platform thread → `VideoOutputManager::{Create,SetSize,Dispose}` each spawn a **detached `std::thread`** that takes `mutex_` (`video_output_manager.cc:15-48`). All EGL/ANGLE/mpv render work runs on one `ThreadPool(1)` worker thread with `THREAD_PRIORITY_HIGHEST` (`video_output_manager.h:50-80`, `thread_pool.h:36-60`). The mpv update callback (mpv thread) calls `NotifyRender`, which posts `CheckAndResize` then `Render` to the pool (`video_output.cc:150-156`). Texture-update notifications go to the platform thread via `RunOnMainThread` = queue + `PostMessage(flutter_window_, WM_USER + 1001)` handled in a subclassed WndProc (`media_kit_video_plugin.cc:52-99`, `.h:34`).
- `CheckAndResize` (`video_output.cc:241-266`): required = `GetVideoWidth/Height()`; if < 1, return; current = surface_manager size (HW) or pixel_buffer_textures_ entry (SW); if different, `Resize`.
- `Resize(w,h)` (`:268-364`): if `texture_id_`, `UnregisterTexture(id, cb)` (the release callback erases the maps under `textures_mutex_` unless `destroyed_`) and set `texture_id_ = 0`. HW: `surface_manager_->SetSize(w,h)` → `Create()` (`CleanUp(false)` = `eglMakeCurrent(display_, NO_SURFACE, NO_SURFACE, context_)`, `eglDestroySurface`, release both D3D textures; device/display/context are kept), then a new `FlutterDesktopGpuSurfaceDescriptor{struct_size, handle=public shared HANDLE, width=visible_width=w, height=visible_height=h, release_context=nullptr, release_callback=noop, format=kFlutterDesktopPixelFormatBGRA8888}`, `GpuSurfaceTexture(kFlutterDesktopGpuSurfaceTypeDxgiSharedHandle, cb)`, `RegisterTexture` → **new texture id**, `texture_update_callback_(id, w, h)`. SW: new `FlutterDesktopPixelBuffer{buffer=pixel_buffer_.get(), width, height, release_context=nullptr, release_callback=noop}`, `PixelBufferTexture(cb)`, `RegisterTexture`, callback. The texture id **changes on every resize** on Windows (unlike macOS).
- `SetSize` (`:207-239`): posted to the pool; HW stores width/height as given; SW clamps to `[0,1920]`/`[0,1080]`; nullopt clears.
- `GetVideoWidth/Height` (`:366-462`): fixed if set, else `video-out-params` `dw/dh/rotate` (rotation swap). SW: if width ≥ 1920 return 1920; if height ≥ 1080 return `width / height * 1080` (integer division); symmetric for height.
- HW vs SW choice: HW if `enable_hardware_acceleration` and ANGLE+mpv create succeed; **automatic SW fallback** otherwise (`video_output.cc:37-105`).
- Teardown (`~VideoOutput`, `:110-148`, on the detached Dispose thread): `destroyed_ = true`; if `texture_id_`, `UnregisterTexture(id, cb)` where `cb` posts a pool task that clears `texture_variants_`, `textures_`, `pixel_buffer_textures_`, calls `surface_manager_.reset()` (→ `CleanUp(true)`: `eglReleaseTexImage`, `eglDestroyContext`, `eglDestroySurface`, `eglTerminate` if `instance_count_ == 1`, release D3D context and device, release textures; `ReleaseMutex`/`CloseHandle`; `instance_count_--`), and sets the promise. Then `promise.get_future().wait()`; then post (no wait) `mpv_render_context_free(render_context)`.

### 3.3 Known issues (Windows)

Verbatim comments:
- `video_output.cc:13-14`: `// Limit the frame size to 1080p in software rendering.` / `// This is for performance reasons & to avoid allocating too much memory.`
- `angle_surface_manager.cc:148`: `// NOTE: Not enabling Feature Level 12. It crashes directly on Windows 7.`
- `angle_surface_manager.cc:159`: `// NOTE: Automatically selecting adapter on Windows 10 RTM or greater.`
- `angle_surface_manager.cc:166-169`: `// As far as my experience goes, this is the safest approach. Passing NULL` / `// (so-called default) seems to cause issues on Windows 7 or maybe some` / `// older graphics drivers. First adapter is the default.` / `// D3D_DRIVER_TYPE_UNKNOWN| must be passed with manual adapter selection.`
- `video_output_manager.h:54-58`: `// Technically, the correct place to do all the video rendering (& thus` / `// resize) etc. is on Flutter's render thread itself (exposed as callback in` / `// |flutter::GpuSurfaceTexture| & |flutter::PixelBufferTexture|). However,` / `// this slows down the UI too much. …`
- `video_output.cc:65-67` / `97-99` (stale comment): `// Notify Flutter that a new frame is available. The actual` / `// rendering will take place in the |Render| method, which will` / `// be called by Flutter on the render thread.` In reality `Render` runs on the thread pool.

Checks:
- **Flip**: no FLIP_Y (`video_output.cc:169-172`); renders to fbo 0 of an ANGLE pbuffer.
- **Sync**: `glFinish()` per frame (`angle_surface_manager.cc:77-79`) + Win32 mutex + `CopyResource` + `Flush()`. This is not glFlush-only.
- **exit(1)**: none on Windows. Failures throw, are caught, and fall back to SW.

Bugs found in code:
- `SW_STRIDE` is passed as `int*` (`auto pitch = 4 * size[0];` with `int32_t size[]`, `video_output.cc:178-186`), but mpv requires `size_t*` (`render.h` SW_STRIDE doc). mpv reads 8 bytes on 64-bit.
- SW aspect clamp uses integer division (`width / height * 1080`, `video_output.cc:408, 457`), e.g. 4000×1000 gives height `1000/4000*1920 = 0` and the frame is never rendered.
- `~VideoOutput` deadlocks if `texture_id_ == 0` (the promise is never set, but `promise.get_future().wait()` is unconditional) (`video_output.cc:112-142`).
- `mpv_render_context_free` is posted **after** the ANGLE context is destroyed, with no GL context current (`video_output.cc:136, 145-147`). mpv requires the GL context to be current for OpenGL backends (`render.h`).
- The update callback is never cleared before free, and `NotifyRender` dereferences `this` after destruction (only `destroyed_` is checked) (`video_output.cc:150-156`).
- `CreateAndBindEGLSurface` leaks a GL texture `t` on every resize (`angle_surface_manager.cc:300-302`).
- HW exception after `surface_manager_` assignment leaves `surface_manager_` non-null while SW is also enabled (`video_output.cc:41-88`).
- `SetTextureUpdateCallback` invokes the callback immediately with `GetVideoWidth/Height()` (possibly 0), not the texture size (`video_output.cc:201-205`).

### 3.4 mpv options (Windows)
| Name | Value | Where | When |
|---|---|---|---|
| `video-sync` | `audio` | `windows/video_output.cc:35` | thread pool, after `mpv_initialize`, before `mpv_render_context_create`; HW and SW |
| `video-timing-offset` | `0` | `windows/video_output.cc:36` | same |
| `video-out-params` | read | `windows/video_output.cc:376, 425` | thread pool (render thread), via `CheckAndResize` and `SetTextureUpdateCallback` |
| plus all Dart-side options in §2.5 | | | |

---

## 4. Linux (EGL via epoxy, GTK)

### 4.1 Render flow, HW

**Construction** (`linux/video_output.cc:121-309`) runs synchronously on the **GTK platform thread** inside the method-call handler (`media_kit_video_plugin.cc:36-108` → `video_output_manager.cc:45-58`):
1. If `MPV_RENDER_API_TYPE_SW` is undefined, SW is impossible and HW is forced (`:131-137`).
2. `mpv_set_option_string(handle, "video-sync", "audio")` (`:138`). `video-timing-offset` is commented out: `// Causes frame drops with \`pulse\` audio output. (SlotSun/dart_simple_live#42)` (`:139-140`).
3. HW (`:142-255`): save Flutter's current EGL display/context/draw/read (`eglGetCurrentDisplay/Context/Surface(EGL_DRAW/EGL_READ)`). If both are valid: `egl_display = flutter_display`; `eglBindAPI(EGL_OPENGL_ES_API)`; `eglQueryContext(display, flutter_context, EGL_CONFIG_ID, &id)`; `eglChooseConfig(display, {EGL_CONFIG_ID, id, EGL_NONE}, &config, 1, &n)`; `eglCreateContext(display, config, EGL_NO_CONTEXT /*isolated, not shared*/, {EGL_CONTEXT_CLIENT_VERSION, 2, EGL_NONE})`; `eglMakeCurrent(display, EGL_NO_SURFACE, EGL_NO_SURFACE, ctx)` (surfaceless); `texture_gl_new(self)`; `fl_texture_registrar_register_texture`; `mpv_opengl_init_params{eglGetProcAddress, NULL}`; params `[{API_TYPE, "opengl"}, {OPENGL_INIT_PARAMS, &p}, {slot 2: INVALID or WL_DISPLAY/X11_DISPLAY}, {INVALID}]`. Slot 2 is `MPV_RENDER_PARAM_WL_DISPLAY` = `gdk_wayland_display_get_wl_display` if `GDK_IS_WAYLAND_DISPLAY`, else `MPV_RENDER_PARAM_X11_DISPLAY` = `gdk_x11_display_get_xdisplay` if X11 (`:210-218`, comment "VAAPI acceleration requires passing X11/Wayland display"). Then `mpv_render_context_create`, and set the update callback, which calls `fl_texture_registrar_mark_texture_frame_available` directly from the mpv thread unless `destroyed` (`:220-231`). Finally Flutter's context is restored (`:242`).
4. SW fallback (`:256-307`): `pixel_buffer = g_new0(guint8, 1920*1080*4)`; `texture_sw_new`; register; params `[{API_TYPE, "sw"}, {INVALID}]`; create; the update callback does `gdk_threads_add_idle(...)`, which on the main loop: returns if `destroyed`; `g_mutex_lock`; `w/h = video_output_get_width/height`; if >0: `size={w,h}` (gint32), `pitch = 4*w` (**gint32**), params `[{SW_SIZE},{SW_FORMAT,"rgb0"},{SW_STRIDE,&pitch},{SW_POINTER,pixel_buffer},{INVALID}]`; `mpv_render_context_render`; `fl_texture_registrar_mark_texture_frame_available`; `g_mutex_unlock`.

**HW per-frame render** is in `texture_gl_populate_texture` (`linux/texture_gl.cc:126-279`), which runs on Flutter's **raster thread** with Flutter's context current:
- On the first frame or a size change: save the Flutter EGL state; `eglMakeCurrent(egl_display, NO_SURFACE, NO_SURFACE, mpv_ctx)`; delete the old mpv texture/FBO/EGLImage; `glGenFramebuffers`/`glBindFramebuffer`; `glGenTextures`/`glBindTexture(GL_TEXTURE_2D)`; MIN/MAG `GL_LINEAR`, WRAP_S/T `GL_CLAMP_TO_EDGE`; `glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA, w, h, 0, GL_RGBA, GL_UNSIGNED_BYTE, NULL)`; `glFramebufferTexture2D(GL_FRAMEBUFFER, GL_COLOR_ATTACHMENT0, GL_TEXTURE_2D, tex, 0)`; `eglCreateImageKHR(display, mpv_ctx, EGL_GL_TEXTURE_2D_KHR, (EGLClientBuffer)tex, {EGL_NONE})`; unbind; `glFlush()`; restore Flutter's context; delete the old Flutter texture; `glGenTextures` + bind + same params + `glEGLImageTargetTexture2DOES(GL_TEXTURE_2D, image)`; `video_output_notify_texture_update` (`:143-222`).
- Every frame: save the Flutter state; make the mpv ctx current; `glBindFramebuffer(fbo)`; `mpv_opengl_fbo{fbo, w, h, 0}`; `flip_y = 0`; `block_for_target_time = 0`; params `[{OPENGL_FBO,&fbo},{FLIP_Y,&flip_y},{BLOCK_FOR_TARGET_TIME,&b},{INVALID}]`; `mpv_render_context_render`; `glBindFramebuffer(0)`; `glFlush()`; restore Flutter's context (`:224-260`).
- Output: `*target=GL_TEXTURE_2D, *name=flutter tex, *width/*height = current`. If no texture exists yet, a dummy 1×1 RGBA texture is created (`:262-278`).
- EGL image extension functions come from `eglGetProcAddress` (`:30-38`).

**SW copy** (`linux/texture_sw.cc:41-64`, raster thread): returns the single `pixel_buffer` (no mutex taken) and notifies a dimension change.

### 4.2 Buffers and threads (Linux)
- HW: **1** mpv texture/FBO + EGLImage, shared into Flutter's context; render and read both happen on the raster thread inside `populate`, so there is no concurrent write. SW: **1** CPU buffer; render on the GTK main loop (idle), read on the raster thread **without** the mutex.
- Texture id = the `TextureGL*`/`TextureSW*` pointer cast to gint64 (`video_output.cc:471-482`); it never changes.
- `video_output_set_size` (`:333-349`): HW stores as is; SW `CLAMP(…, 0, 1920/1080)`; no lock. The comment (verbatim): `// Ideally, a mutex should be used here & |video_output_get_width| +` / `// |video_output_get_height|. However, that is throwing everything into a` / `// deadlock. Flutter itself seems to have some synchronization mechanism in` / `// rendering & platform channels AFAIK.`
- `video_output_set_texture_update_callback` (`:311-331`) sends the initial `(id, 1, 1)` when width/height are 0. Its comment explains that the `Texture` widget must be mounted or `mark_texture_frame_available` deadlocks (`:317-322`).
- Dispose (`video_output_dispose`, `:40-96`): `destroyed = TRUE`; clear the update callback; HW: unregister the texture, save the current EGL state, make the mpv ctx current, `mpv_render_context_free`, restore, `eglDestroyContext`, `g_object_unref(texture_gl)`; SW: unregister, `g_free(pixel_buffer)`, unref, `mpv_render_context_free`.
- HW vs SW: HW if enabled and every EGL step succeeds; otherwise **automatic SW fallback**.

### 4.3 Known issues (Linux)
- `media_kit_video_plugin.cc:67`: `// TODO(@alexmercerind): Fix memory leak.` (the callback data struct is never freed).
- Bug: `video_output_get_height` tests `self->width` instead of `self->height` for the fixed-size check (`video_output.cc:421-425`).
- SW `SW_STRIDE` passed as `gint32*` instead of `size_t*` (`video_output.cc:285-289`). Same integer-division aspect clamp as Windows (`:410-415, 460-465`).
- glFlush-only sync across **non-shared** contexts via EGLImage (`texture_gl.cc:195, 256`). FLIP_Y is passed explicitly as 0 (`:242-246`).
- `video_output_dispose` destroys the EGL context while `texture_gl_dispose` may later try to delete GL objects in it (it guards on `egl_context != EGL_NO_CONTEXT`, which was reset; so the mpv texture/FBO leak instead) (`video_output.cc:75-80`, `texture_gl.cc:86-106`).
- `texture_gl.cc:20-28`: the `#ifndef eglCreateImageKHR` guard. Under libepoxy these names are macros, so the file assigns `eglGetProcAddress` results into epoxy's dispatch symbols (observation; behaviour depends on epoxy).
- No exit(1) on Linux.

### 4.4 mpv options (Linux)
| Name | Value | Where | When |
|---|---|---|---|
| `video-sync` | `audio` | `linux/video_output.cc:138` | GTK main thread, after `mpv_initialize`, before render-context create; HW and SW |
| `video-timing-offset` | (not set; commented out) | `linux/video_output.cc:139-140` | |
| render param `MPV_RENDER_PARAM_WL_DISPLAY` / `X11_DISPLAY` | wl_display* / Display* | `linux/video_output.cc:210-218` | at `mpv_render_context_create` (HW only) |
| render param `BLOCK_FOR_TARGET_TIME` | 0 | `linux/texture_gl.cc:243-247` | every HW render |
| plus all Dart-side options in §2.5 | | | |

---

## 5. Dart side

**Creation path:**
1. `VideoController(player, configuration: const VideoControllerConfiguration())` sets `player.platform?.isVideoControllerAttached = true` and waits for the first post-frame callback. Then, on Windows/Linux/macOS/iOS (`NativeVideoController.supported`, `native_video_controller/real.dart:32-36`), it calls `NativeVideoController.create(player, configuration)` (`video_controller.dart:72-91`). It mirrors `controller.id`/`rect` into its own notifiers (`:108-122`) and completes `player.platform.videoControllerCompleter` (`:136-138`), which unblocks player methods that `await waitForVideoControllerInitializationIfAttached` (`platform_player.dart:413-425`).
2. `NativeVideoController.create` (`native_video_controller/real.dart:114-195`), in exact order:
   1. `configuration = configuration.copyWith(vo: configuration.vo ?? 'libmpv', hwdec: configuration.hwdec ?? 'auto')` (`:119-122`)
   2. `handle = await player.handle`: the `mpv_handle*` address, available after Player init (`media_kit/.../real.dart:1220-1223`)
   3. return the existing controller if one is cached for that handle (`:127-129`)
   4. `queryDecoders(handle)`: `mpv_get_property("decoder-list")`; throws `UnsupportedError` if no `h264` (`:135-142`)
   5. construct the controller (subscribes to `player.stream.videoParams`, `:75-110`); `player.platform.release.add(_dispose)`; `_controllers[handle] = controller`
   6. `setProperties({'vo': vo, 'hwdec': hwdec, 'vid': 'auto'})`, sequential and "ORDER IS IMPORTANT." (`:59-64, :156-162`). Each value goes through `NativePlayer.setProperty(key, value, waitForInitialization: false)` → synchronous `mpv_set_property_string` (`media_kit/.../real.dart:1232-1255`).
   7. add a listener on `controller.id`; `invokeMethod('VideoOutputManager.Create', {'handle': handle.toString(), 'configuration': {'width': configuration.width.toString(), 'height': configuration.height.toString(), 'enableHardwareAcceleration': configuration.enableHardwareAcceleration}})` (`:177-188`). A null width/height becomes the **string `"null"`**.
   8. wait until the first `VideoOutput.Resize` sets `id` (`:164-191`)

**Method channel** `com.alexmercerind/media_kit_video` (`native_video_controller/real.dart:257-258`; native: `MediaKitVideoPlugin.swift:8`, `windows/media_kit_video_plugin.cc:35`, `linux/media_kit_video_plugin.cc:181`):
| Direction | Method | Arguments |
|---|---|---|
| Dart→native | `VideoOutputManager.Create` | `{handle: String(int), configuration: {width: String or "null", height: String or "null", enableHardwareAcceleration: bool}}` |
| Dart→native | `VideoOutputManager.SetSize` | `{handle: String, width: String or "null", height: String or "null"}` |
| Dart→native | `VideoOutputManager.Dispose` | `{handle: String}` |
| Dart→native | `Utils.EnterNativeFullscreen` / `Utils.ExitNativeFullscreen` | none |
| native→Dart | `VideoOutput.Resize` | `{handle: int, id: int (texture id), rect: {left: 0, top: 0, width, height}}` (macOS sends CGFloat width/height, `MediaKitVideoPlugin.swift:84-97`) |

The Dart handler (`native_video_controller/real.dart:259-298`) sets `rect` and `id`. If `rect.width>0 && rect.height>0`, it completes `waitUntilFirstFrameRenderedCompleter`.

**How width/height/scale/enableHardwareAcceleration flow:**
- `width`/`height` (default `null`, `platform_video_controller.dart:97-107`) go to native once in `Create` as strings. **Important behaviour:** the `videoParams` listener (`native_video_controller/real.dart:75-110`) sends `VideoOutputManager.SetSize` with the rotation-swapped `dw/dh` from mpv's **`video-params`** whenever they change, **without checking the configured fixed width/height**. So after the first `video-params` event the native fixed size equals the video's display size, even if the user configured a fixed size. `setSize({width,height})` (`:204-236`) sends explicit values, or `videoParamsWidth/Height` (or `"null"`) when cleared.
- `scale` (default `1.0`, `platform_video_controller.dart:91-95, 130`) is **never sent to native and never used**. The only references are its declaration, constructor default, `copyWith`, and doc comments (`video_controller.dart:36-38`).
- `enableHardwareAcceleration` (default `true`, `platform_video_controller.dart:109-115, 131`) is passed only in `Create`.
- `vo` doc: "Windows, GNU/Linux, macOS & iOS: `libmpv`; Android: `gpu`" (`:77-82`). `hwdec` doc: "Windows, GNU/Linux, macOS & iOS : `auto`; Android: `auto-safe`" (`:84-89`).
- `androidAttachSurfaceAfterVideoParameters`: Android only.

**mpv option timeline as seen from Dart (desktop/iOS):**
1. `mpv_create`; `mpv_set_option_string("vid","no")` (+ iOS `audiounit-skip-session-management`); `mpv_initialize` (`media_kit/.../real.dart:2386-2428`, initializers).
2. Properties after init, concurrently via `Future.wait` of `_setPropertyString` (async API by default): `idle`, `pause`, `keep-open`, …, `scale/dscale=bilinear`, …, `vo=null` (PlayerConfiguration default), subtitle visibility, etc. (`:2458-2516`).
3. On `VideoController`: `vo=libmpv`, `hwdec=auto`, `vid=auto` (sync, in order), **then** native `Create` → render-context creation. The CHANGELOG records this ordering as a fix: `fix: set \`vo\` to \`libmpv\` before creating render context` (`media_kit_video/CHANGELOG.md:214`).
4. Native (Windows/Linux only): `video-sync=audio` (+ Windows `video-timing-offset=0`) inside output creation.

**Dispose:** `Player.dispose` → `super.dispose()` → release callbacks (`platform_player.dart:151-158`) → `NativeVideoController._dispose` → `VideoOutputManager.Dispose` (`native_video_controller/real.dart:239-250`). Then `mpv_terminate_destroy` follows 5 s later (`media_kit/.../real.dart:115-117`).

**UI:** `Texture(textureId: id, filterQuality: …)` is sized from `rect` and hidden behind a fill container while `rect` ≤ 1×1 (`video_texture.dart:400-436`). The comment there notes the native side may create a 1-pixel texture first.

---

## 6. Docs (repo's own)

- `README.md:730-745`: video uses hardware acceleration by default; example config `enableHardwareAcceleration: true`, `width: 640`, `height: 480`; says "In general situations, you will never require this."
- `README.md:2253-2255` (iOS): "shares much of it's implementation with macOS. Only difference is that OpenGL ES is used instead of OpenGL."
- `README.md:2257-2272` (macOS): (1) `hwdec` set to `auto`, H/W decoding does not depend on a pixel buffer; (2) "OpenGL rendering to an OpenGL texture backed by a pixel buffer, which makes it interoperable with METAL (CVPixelBuffer)". A hidden HTML comment lists possible improvements: render directly to Metal (via ANGLE or a future mpv Metal API) and share a Metal texture without a pixel buffer.
- `README.md:2274-2295` (Windows): libmpv OpenGL render API + Flutter D3D11 texture interop via ANGLE (GLES2 → D3D); requires DirectX 11+; otherwise a CPU pixel-buffer fallback "may not play higher resolution videos properly".
- `README.md:2297-2299` (Linux): Flutter Linux offers both OpenGL (H/W) and pixel buffer (S/W) texture APIs.
- `README.md:2021-2027`: the iOS and macOS class-diagram sections are `_TODO: documentation._`. The Windows/Linux mermaid diagrams are at `README.md:2029-2199`; the Windows diagram lists `d3d_11_texture_2D_` as `IDXGISwapChain` (`:2125`), which is stale versus code (`ID3D11Texture2D`, `angle_surface_manager.h:80`).
- `media_kit_video/lib/src/video_controller/video_controller.dart:31-53`: in-code docs for width/height/scale/enableHardwareAcceleration and platform limits.
- `media_kit_video/CHANGELOG.md:227-245`: initial platform matrix. macOS: Hardware = `MPV_RENDER_API_TYPE_OPENGL + pixel buffer + METAL`, Software = `MPV_RENDER_API_TYPE_SW + pixel buffer`. Windows: `OPENGL + ANGLE + DirectX 11` / `SW + pixel buffer`. Linux: `OPENGL + GDK/GL` / `SW + pixel buffer`. Also `:149-150` ("maintain aspect ratio in s/w rendering pixel-buffer size clamping"), `:127` (Linux GThread leak fix), `:4` (Linux Flutter 3.38 HW render fix).
- `media_kit_video/README.md` is an 11-line pointer to the root README.

---

## 7. License

- Root `LICENSE` (identical copy at `media_kit_video/LICENSE`): **MIT License**. Copyright line verbatim (`LICENSE:3`):
  `Copyright (c) 2021 & onwards Hitesh Kumar Saini <saini123hitesh@gmail.com>`
- README license section (`README.md:2305-2309`): `Copyright © 2021 & onwards, Hitesh Kumar Saini <<saini123hitesh@gmail.com>>` … "governed by MIT license that can be found in the LICENSE file."
- Per-file headers:
  - C/C++ (Windows and Linux files), verbatim (e.g. `windows/video_output.cc:1-7`):
    ```
    // This file is a part of media_kit
    // (https://github.com/media-kit/media-kit).
    //
    // Copyright © 2021 & onwards, Hitesh Kumar Saini <saini123hitesh@gmail.com>.
    // All rights reserved.
    // Use of this source code is governed by MIT license that can be found in the
    // LICENSE file.
    ```
    (`linux/utils.cc:1-8` has the same text doubly commented.)
  - Dart files: the same text with `///` (e.g. `native_video_controller/real.dart:1-5`).
  - **All Swift files (darwin/macOS/iOS) have no license header** (grep for "Copyright" in `*.swift` under common/macos/ios returns 0 files).
- Attribution a port needs: include the MIT permission notice and the copyright line `Copyright (c) 2021 & onwards Hitesh Kumar Saini <saini123hitesh@gmail.com>` in the Go port (e.g. a `LICENSE`/`NOTICE` entry plus a header comment in ported files stating "Ported from media_kit (https://github.com/media-kit/media-kit) commit 16ea556…, MIT License"). The podspec lists author `Hitesh Kumar Saini` (`macos/media_kit_video.podspec:22-23`). Swift sources carry no separate author lines (the darwin implementation's git authorship is not visible in a depth-1 clone; see Open questions).

---

## 8. Port mapping table

| Native class / file | Suggested Go concept | Notes |
|---|---|---|
| `MediaKitVideoPlugin.swift` (channel handler) | **dropped**; replaced by a Go API `Manager.Create/SetSize/Dispose` | Flutter method channel; keep the argument semantics (`width/height` optional, `enableHardwareAcceleration`). |
| `VideoOutputManager.swift` | `type VideoOutputManager struct{ outputs map[int64]*VideoOutput }` | Swift version has no lock (main-thread only); Go needs a mutex or a single owner goroutine. |
| `VideoOutputConfiguration.swift` | `type VideoOutputConfiguration struct{ Width, Height *int64; EnableHardwareAcceleration bool }` | Dart string "null" parsing becomes `nil`. |
| `VideoOutput.swift` | `type VideoOutput struct` with worker, texture, `currentSize`, `width/height`, `disposed` | Keep `_init`, `_updateCallback`, `videoSize` logic verbatim. Replace `textureUpdateCallback`/`textureFrameAvailable` (main.sync) with Go callbacks into the host (e.g. `OnResize(id, w, h)`, `OnFrameAvailable()`); decide whether to keep blocking "sync to main" semantics. |
| `Worker.swift` | goroutine locked to an OS thread (`runtime.LockOSThread`) + job channel/queue; `Cancel()` drops pending jobs | CGL "current context" is per-thread, so the render worker **must** be a locked OS thread. |
| `SafeResizableTexture.swift` | `sync.Mutex` wrapper (recursive lock not needed if no re-entrancy) | `CopyPixelBuffer` stays unlocked by this wrapper. |
| `ResizableTextureProtocol.swift` | `interface { Resize(Size); Render(Size); CopyPixelBuffer() CVPixelBufferRef }` | `FlutterTexture` part dropped; `CopyPixelBuffer` becomes the consumer API (returns +1 retained CVPixelBufferRef; caller must `CFRelease`). |
| `SwappableObjectManager.swift` | generic `SwappableObjectManager[T]` with mutex; same available/ready/current FIFO semantics | Port exactly (3 buffers, reinit clears all). |
| `TextureHW.swift` | `type TextureHW struct` (CGL pixel format/context, CVOpenGLTextureCache, mpv render ctx, manager of `TextureGLContext`) | Get-proc-address via CFBundle as in source (purego calls into CoreFoundation). Explicit `CFRelease` where Swift ARC released implicitly (CFString in getProcAddress, cache after deinit). |
| `TextureGLContext.swift` | `type TextureGLContext struct{ pixelBuffer, texture, renderBuffer, frameBuffer }` with `Close()` replicating `deinit` order, then `CFRelease(texture)`, `CFRelease(pixelBuffer)` (ARC order: properties released after deinit body; Swift releases stored properties in declaration order is not guaranteed, see Open questions) | |
| `OpenGLHelpers.swift` | package-level funcs `createPixelFormat`, `createContext`, … | `exit(1)` → `os.Exit(1)` for faithfulness (Layer 1), or a flagged deviation. |
| `TextureSW.swift`, `TextureSWContext.swift` | `TextureSW`, `TextureSWContext` | Note that `initMPV` runs async on "main". In Go, decide which thread stands in for main (see Open questions). |
| `MPVHelpers.swift`, `MPVVideoOutParams.swift` | `checkError(int)` (log + exit), `getVideoOutParams(handle) VideoOutParams` | mpv_node walking via purego structs. |
| `Utils.swift` / `UtilsProtocol.swift` | **dropped** | Window fullscreen, not video rendering. |
| stub `MediaKitVideoPlugin.swift`, `Package.swift`, podspec, Makefile | **dropped** | Build/packaging. |
| Flutter `FlutterTextureRegistry.register/unregister/textureFrameAvailable` | **dropped**; replaced by host callbacks | Texture id concept: Go can keep an `int64` id for API parity (macOS id is stable across resizes). |
| iOS `TextureHW`/`OpenGLESHelpers`/`TextureGLESContext` | not ported (iOS out of scope) | Reference only. |
| Windows `ANGLESurfaceManager` | `type ANGLESurfaceManager` (later phase) | EGL/GLES via purego on libEGL.dll/libGLESv2.dll; D3D11 via COM vtables. |
| Windows `VideoOutput`, `VideoOutputManager`, `ThreadPool(1)` | same names; `ThreadPool(1)` → one locked-OS-thread goroutine; detached `std::thread` per call → goroutine | Flutter `GpuSurfaceTexture`/`PixelBufferTexture`/`RunOnMainThread` dropped → host callbacks. |
| Linux `VideoOutput`, `TextureGL`, `TextureSW` | same names (later phase) | `FlTextureGL::populate`/`FlPixelBufferTexture::copy_pixels` are Flutter-driven pull callbacks; in Go they become methods the host calls on its render thread. GDK display query is kept only for the WL/X11 render param. |
| Dart `NativeVideoController` | Go `VideoController` that sets `vo=libmpv`, `hwdec=auto`, `vid=auto` (sync, in order) before creating the output, and forwards `video-params` dw/dh → `SetSize` | `scale` dropped (unused upstream). |

---

## 9. Complete native call inventory

### 9.1 macOS: OpenGL / CGL (OpenGL.framework)
| Symbol | Used at | Value / signature |
|---|---|---|
| `CGLChoosePixelFormat` | `OpenGLHelpers.swift:23` | `CGLError (const CGLPixelFormatAttribute*, CGLPixelFormatObj*, GLint*)` |
| `CGLCreateContext` | `OpenGLHelpers.swift:32` | `CGLError (CGLPixelFormatObj, CGLContextObj share, CGLContextObj*)` |
| `CGLErrorString` | `OpenGLHelpers.swift:34` | `const char* (CGLError)` |
| `CGLSetCurrentContext` | `TextureHW.swift:61,64,109,112,163,166`; `OpenGLHelpers.swift:107,110,136,139,191,218,221,232,235,246,249` | `CGLError (CGLContextObj)` |
| `CGLReleasePixelFormat` | `OpenGLHelpers.swift:187` | `void (CGLPixelFormatObj)` |
| `CGLReleaseContext` | `OpenGLHelpers.swift:192` | `void (CGLContextObj)` |
| `kCGLPFAOpenGLProfile` | `OpenGLHelpers.swift:9` | 99 |
| `kCGLOGLPVersion_3_2_Core` | `:10` | 0x3200 |
| `kCGLPFAAccelerated` | `:11` | 73 |
| `kCGLPFADoubleBuffer` | `:12` | 5 |
| `kCGLPFAColorSize` | `:13` | 8 (value arg 64) |
| `kCGLPFAColorFloat` | `:14` | 58 |
| `kCGLPFABackingStore` | `:15` | 76 |
| `kCGLPFAAllowOfflineRenderers` | `:16` | 96 |
| `kCGLPFASupportsAutomaticGraphicsSwitching` | `:17` | 101 |
| terminator | `:18` | 0 |
| `kCGLNoError` | `:33` | 0 |
| `glGenRenderbuffers` | `:114` | |
| `glBindRenderbuffer` | `:115,117` | |
| `glRenderbufferStorage` | `:120` | |
| `glBindTexture` | `:143,145` | |
| `glTexParameteri` | `:148,153` | |
| `glViewport` | `:159` | |
| `glGenFramebuffers` | `:162` | |
| `glBindFramebuffer` | `:163,165`; `TextureHW.swift:169,171` | |
| `glFramebufferTexture2D` | `OpenGLHelpers.swift:168` | |
| `glFramebufferRenderbuffer` | `:176` | |
| `glDeleteTextures` | `:225` | |
| `glDeleteRenderbuffers` | `:239` | |
| `glDeleteFramebuffers` | `:253` | |
| `glGetError` | `:257` | |
| `glFlush` | `TextureHW.swift:188` | |
| `GL_RENDERBUFFER` | `OpenGLHelpers.swift:115,117,120,179` | 0x8D41 |
| `GL_DEPTH24_STENCIL8` | `:122` | 0x88F0 |
| `GL_TEXTURE_RECTANGLE` | `:143,145,149,154,171` | 0x84F5 |
| `GL_TEXTURE_MAG_FILTER` | `:150` | 0x2800 |
| `GL_TEXTURE_MIN_FILTER` | `:155` | 0x2801 |
| `GL_LINEAR` | `:151,156` | 0x2601 |
| `GL_FRAMEBUFFER` | `:163,165,169,177`; `TextureHW.swift:169,171` | 0x8D40 |
| `GL_COLOR_ATTACHMENT0` | `OpenGLHelpers.swift:170` | 0x8CE0 |
| `GL_DEPTH_ATTACHMENT` | `:178` | 0x8D00 |
| `GL_NO_ERROR` | `:258` | 0 |

GL entry points: the Swift code links them from OpenGL.framework directly. mpv's own GL calls go through `getProcAddress` → `CFBundleGetFunctionPointerForName(com.apple.opengl)`.

### 9.2 macOS: CoreVideo
| Symbol | Used at | Value |
|---|---|---|
| `CVOpenGLTextureCacheCreate` | `OpenGLHelpers.swift:48` | `CVReturn (CFAllocatorRef, CFDictionaryRef cacheAttrs, CGLContextObj, CGLPixelFormatObj, CFDictionaryRef texAttrs, CVOpenGLTextureCacheRef*)` (`CVOpenGLTextureCache.h:71`) |
| `CVOpenGLTextureCacheCreateTextureFromImage` | `:88` | `CVReturn (CFAllocatorRef, CVOpenGLTextureCacheRef, CVImageBufferRef, CFDictionaryRef, CVOpenGLTextureRef*)` (`:89`) |
| `CVOpenGLTextureCacheFlush` | `:196` | `void (CVOpenGLTextureCacheRef, CVOptionFlags)`, called with 0 (`:105`) |
| `CVOpenGLTextureGetName` | `:142,224` | `GLuint (CVOpenGLTextureRef)` (`CVOpenGLTexture.h:73`) |
| `CVPixelBufferCreate` | `OpenGLHelpers.swift:69`; `TextureSWContext.swift:23` | |
| `CVPixelBufferLockBaseAddress` | `TextureSW.swift:116` | flags 0 |
| `CVPixelBufferUnlockBaseAddress` | `TextureSW.swift:121` | flags 0 |
| `CVPixelBufferGetBytesPerRow` | `TextureSW.swift:129` | returns size_t |
| `CVPixelBufferGetBaseAddress` | `TextureSW.swift:130` | |
| `kCVPixelFormatType_32BGRA` | `OpenGLHelpers.swift:73`; `TextureSWContext.swift:27` | `'BGRA'` = 0x42475241 (`CVPixelBuffer.h:56`) |
| `kCVPixelBufferMetalCompatibilityKey` | `OpenGLHelpers.swift:66`; `TextureSWContext.swift:19` | exported `CFStringRef` (`CVPixelBuffer.h:247`), value CFBoolean true; load via dlsym |
| `kCVReturnSuccess` | `OpenGLHelpers.swift:56,77,96`; `TextureSWContext.swift:31` | 0 (`CVReturn.h:61`) |
| implicit (ARC) `CVPixelBufferRelease` / `CVOpenGLTextureRelease` / `CVOpenGLTextureCacheRelease` (= `CFRelease`) | released when Swift objects die | Go must call explicitly |

### 9.3 macOS: CoreFoundation
| Symbol | Used at | Value |
|---|---|---|
| `CFStringCreateWithCString` | `TextureHW.swift:197` | |
| `kCFStringEncodingASCII` | `TextureHW.swift:200` | 0x0600 (`CFString.h:111`) |
| `CFBundleGetBundleWithIdentifier` | `TextureHW.swift:202` | arg CFString `"com.apple.opengl"` (Swift literal bridged; Go needs `CFStringCreateWithCString` + `CFRelease`) |
| `CFBundleGetFunctionPointerForName` | `TextureHW.swift:205` | |
| `kCFAllocatorDefault` | `OpenGLHelpers.swift:49,70,89`; `TextureSWContext.swift:24`; `TextureHW.swift:198` | exported `CFAllocatorRef` (`CFBase.h:594`); NULL is equivalent |
| `kCFBooleanTrue` (implicit via Swift `true` in CFDictionary) | `OpenGLHelpers.swift:66` | exported `CFBooleanRef` (`CFNumber.h:21`) |
| `CFDictionaryCreate` (implicit via `as CFDictionary`) | `OpenGLHelpers.swift:64-67`; `TextureSWContext.swift:17-20` | Go: `CFDictionaryCreate(NULL, keys, values, 1, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks)` |
| `CFRelease` (implicit ARC) | everywhere CF objects die | |

### 9.4 macOS: IOSurface
None. No IOSurface function or key is referenced anywhere in darwin code (IOSurface backing, if any, is implicit inside CoreVideo).

### 9.5 libmpv client API (all platforms)
| Symbol | Used at |
|---|---|
| `mpv_error_string` | `MPVHelpers.swift:11` |
| `mpv_get_property` (`"video-out-params"`, `MPV_FORMAT_NODE`) | `MPVHelpers.swift:24`; `windows/video_output.cc:376,425`; `linux/video_output.cc:382,432` |
| `mpv_free_node_contents` | `MPVHelpers.swift:21`; `windows/video_output.cc:395,444`; `linux/video_output.cc:401,451` |
| `mpv_set_option_string` | `windows/video_output.cc:35-36`; `linux/video_output.cc:138` (and Dart initializers) |
| `mpv_set_property_string` / `mpv_set_property_async` | Dart (`media_kit/.../real.dart:1250, 2616`) |
| `MPV_FORMAT_NODE` = 6, `MPV_FORMAT_NODE_MAP` = 8, `MPV_FORMAT_INT64` = 4, `MPV_FORMAT_STRING` = 1 | `client.h:740,748,703,672` |
| struct `mpv_node` / `mpv_node_list` | `MPVHelpers.swift:19-35`; `MPVVideoOutParams.swift:26-58` (layout from `client.h`) |
| C exit: `exit(1)` (libc) | `MPVHelpers.swift:12`; `OpenGLHelpers.swift:36` |

### 9.6 libmpv render API
| Symbol | Value | Used at |
|---|---|---|
| `mpv_render_context_create` | | `TextureHW.swift:93`; `TextureSW.swift:64`; `windows/video_output.cc:61,93`; `linux/video_output.cc:220,269` |
| `mpv_render_context_set_update_callback` | | `TextureHW.swift:96,115`; `TextureSW.swift:67,80`; `windows/video_output.cc:62,94`; `linux/video_output.cc:46,221,271` |
| `mpv_render_context_render` | | `TextureHW.swift:186`; `TextureSW.swift:150`; `windows/video_output.cc:173,190`; `linux/texture_gl.cc:250`; `linux/video_output.cc:293` |
| `mpv_render_context_free` | | `TextureHW.swift:116`; `TextureSW.swift:81`; `windows/video_output.cc:146`; `linux/video_output.cc:65,89` |
| `mpv_render_context_update` | | **not used** |
| `mpv_render_context_report_swap` | | **not used** |
| `MPV_RENDER_PARAM_INVALID` | 0 | all |
| `MPV_RENDER_PARAM_API_TYPE` | 1 | all |
| `MPV_RENDER_PARAM_OPENGL_INIT_PARAMS` | 2 | HW all |
| `MPV_RENDER_PARAM_OPENGL_FBO` | 3 | HW all |
| `MPV_RENDER_PARAM_FLIP_Y` | 4 | Linux only (`texture_gl.cc:246`) |
| `MPV_RENDER_PARAM_X11_DISPLAY` | 8 | Linux only (`video_output.cc:216`) |
| `MPV_RENDER_PARAM_WL_DISPLAY` | 9 | Linux only (`video_output.cc:213`) |
| `MPV_RENDER_PARAM_BLOCK_FOR_TARGET_TIME` | 12 | Linux only (`texture_gl.cc:247`) |
| `MPV_RENDER_PARAM_SW_SIZE` | 17 | SW all (`int[2]`) |
| `MPV_RENDER_PARAM_SW_FORMAT` | 18 | SW all (`"bgr0"` macOS, `"rgb0"` Windows/Linux) |
| `MPV_RENDER_PARAM_SW_STRIDE` | 19 | SW all (`size_t*` per header) |
| `MPV_RENDER_PARAM_SW_POINTER` | 20 | SW all |
| `MPV_RENDER_API_TYPE_OPENGL` | `"opengl"` | HW |
| `MPV_RENDER_API_TYPE_SW` | `"sw"` | SW |
| `struct mpv_render_param { int type; void *data; }` | 16 bytes on 64-bit (enum + padding + pointer) | `render.h:471-474` |
| `struct mpv_opengl_init_params { void *(*get_proc_address)(void*, const char*); void *get_proc_address_ctx; }` | | `render_gl.h:106-123` |
| `struct mpv_opengl_fbo { int fbo; int w, h; int internal_format; }` | macOS `{fb, w, h, 0}`; Windows `{0, w, h, 0}`; Linux `{fbo, w, h, 0}` | `render_gl.h:128-145` |
| `mpv_render_update_fn` = `void (*)(void *cb_ctx)` | | `render.h` |

### 9.7 Windows: EGL / GLES (ANGLE)
| Symbol | Value | Used at |
|---|---|---|
| `eglGetProcAddress` | | `angle_surface_manager.cc:243`; `video_output.cc:51` |
| `eglGetPlatformDisplayEXT` (via proc address) | | `angle_surface_manager.cc:245-259` |
| `eglInitialize` | | `:248,252,256,260` |
| `eglChooseConfig` | | `:278` |
| `eglCreateContext` | | `:283` |
| `eglCreatePbufferFromClientBuffer` | | `:294` |
| `eglBindTexImage` | | `:303` |
| `eglReleaseTexImage` | | `:104` |
| `eglMakeCurrent` | | `:71,73,129` |
| `eglDestroyContext` | | `:107` |
| `eglDestroySurface` | | `:111,131` |
| `eglTerminate` | | `:115` |
| `glFinish` | | `:78` |
| `glGenTextures`, `glBindTexture`, `glTexParameteri` | | `:301-305` |
| `EGL_PLATFORM_ANGLE_ANGLE` | 0x3202 | `:245` |
| `EGL_PLATFORM_ANGLE_TYPE_ANGLE` | 0x3203 | `.h:98-123` |
| `EGL_PLATFORM_ANGLE_TYPE_D3D11_ANGLE` | 0x3208 | `.h` |
| `EGL_PLATFORM_ANGLE_TYPE_D3D9_ANGLE` | 0x3207 | `.h:116` |
| `EGL_PLATFORM_ANGLE_MAX_VERSION_MAJOR_ANGLE` | 0x3204 | `.h:107` |
| `EGL_PLATFORM_ANGLE_MAX_VERSION_MINOR_ANGLE` | 0x3205 | `.h:109` |
| `EGL_PLATFORM_ANGLE_DEVICE_TYPE_ANGLE` | 0x3209 | `.h:118` |
| `EGL_PLATFORM_ANGLE_DEVICE_TYPE_HARDWARE_ANGLE` | 0x320A | `.h:119` |
| `EGL_PLATFORM_ANGLE_ENABLE_AUTOMATIC_TRIM_ANGLE` | 0x320F | `.h:100,111,125` |
| `EGL_D3D_TEXTURE_2D_SHARE_HANDLE_ANGLE` | 0x3200 | `.cc:295` |
| `EGL_RED/GREEN/BLUE/ALPHA/DEPTH/STENCIL_SIZE` | 0x3024/0x3023/0x3022/0x3021/0x3025/0x3026 | `.h:88-89` |
| `EGL_CONTEXT_CLIENT_VERSION` | 0x3098 | `.h:93` |
| `EGL_WIDTH` / `EGL_HEIGHT` | 0x3057 / 0x3056 | `.cc:290` |
| `EGL_TEXTURE_TARGET` / `EGL_TEXTURE_2D` | 0x3081 / 0x305F | `.cc:291` |
| `EGL_TEXTURE_FORMAT` / `EGL_TEXTURE_RGBA` | 0x3080 / 0x305E | `.cc:291` |
| `EGL_BACK_BUFFER` | 0x3084 | `.cc:104,303` |
| `EGL_NONE` | 0x3038 | |
| `EGL_TRUE` / `EGL_FALSE` | 1 / 0 | |
| `EGL_NO_CONTEXT` / `EGL_NO_SURFACE` / `EGL_NO_DISPLAY` / `EGL_DEFAULT_DISPLAY` | 0 (null) | |
| `GL_TEXTURE_2D` | 0x0DE1 | `.cc:302,304,305` |
| `GL_TEXTURE_MIN_FILTER` / `MAG_FILTER` | 0x2801 / 0x2800 | |
| `GL_NEAREST` | 0x2600 | |

### 9.8 Windows: D3D11 / DXGI / Win32
| Symbol | Value | Used at |
|---|---|---|
| `D3D11CreateDevice` | | `angle_surface_manager.cc:174` |
| `CreateDXGIFactory`, `IDXGIFactory::EnumAdapters`, `::Release` | | `:165-171` |
| `ID3D11Device::QueryInterface(IDXGIDevice)`, `IDXGIDevice::SetGPUThreadPriority(5)` | | `:182-185` |
| `ID3D11Device::GetFeatureLevel` | | `:188` |
| `ID3D11Device::CreateTexture2D` | | `:214,226` |
| `ComPtr::As<IDXGIResource>`, `IDXGIResource::GetSharedHandle` | | `:218-232` |
| `ID3D11Texture2D::AddRef/Release` | | `:223,234,137,141` |
| `ID3D11DeviceContext::CopyResource`, `::Flush`, `::Release`; `ID3D11Device::Release` | | `:62-64,120,124` |
| `D3D_FEATURE_LEVEL_11_0/10_1/10_0/9_3` | value to look up | `:150-153` |
| `D3D_DRIVER_TYPE_UNKNOWN` / `D3D_DRIVER_TYPE_HARDWARE` | value to look up | `:157,162` |
| `D3D11_SDK_VERSION` | value to look up | `:176` |
| `DXGI_FORMAT_B8G8R8A8_UNORM` | value to look up | `:195` |
| `D3D11_USAGE_DEFAULT` | value to look up | `:200` |
| `D3D11_BIND_RENDER_TARGET`, `D3D11_BIND_SHADER_RESOURCE` | value to look up | `:202` |
| `D3D11_RESOURCE_MISC_SHARED` | value to look up | `:204` |
| `__uuidof(IDXGIFactory)`, `__uuidof(IDXGIDevice)`, `IDXGIResource` IID | GUIDs to look up | `:165,183` |
| COM vtable slot indices for each method above | to look up | |
| `CreateMutex`, `WaitForSingleObject(INFINITE)`, `ReleaseMutex`, `CloseHandle` | | `:29,36-37,51,56,60,66` |
| `LoadLibraryW("ntdll.dll")`, `GetProcAddress("RtlGetVersion")`, `FreeLibrary` | | `utils.cc:86-96` |
| `SetThreadPriority(THREAD_PRIORITY_HIGHEST)` | value to look up | `thread_pool.h:56-57` |
| `PostMessage(WM_USER+1001)`, `SetWindowLongPtr(GWLP_WNDPROC)`, `CallWindowProc`, `GetAncestor(GA_ROOT)` | Flutter glue, dropped | `media_kit_video_plugin.cc` |

### 9.9 Linux: EGL / GL (epoxy) / GDK
| Symbol | Value | Used at |
|---|---|---|
| `eglGetCurrentDisplay`, `eglGetCurrentContext`, `eglGetCurrentSurface(EGL_DRAW/EGL_READ)` | EGL_DRAW 0x3059, EGL_READ 0x305A | `video_output.cc:55-58,144-147`; `texture_gl.cc:68-71,145-148,225-228` |
| `eglBindAPI(EGL_OPENGL_ES_API)` | 0x30A0 | `video_output.cc:153` |
| `eglQueryContext(EGL_CONFIG_ID)` | 0x3028 | `:159` |
| `eglChooseConfig` | | `:166` |
| `eglCreateContext` (`EGL_CONTEXT_CLIENT_VERSION` 2) | 0x3098 | `:184` |
| `eglMakeCurrent` | | `video_output.cc:63,70,189,242`; `texture_gl.cc:92,104,154,198,235,259` |
| `eglDestroyContext` | | `video_output.cc:76` |
| `eglGetError` | | `:244,247` |
| `eglGetProcAddress` | | `video_output.cc:198`; `texture_gl.cc:33-35` |
| `eglCreateImageKHR` (`EGL_GL_TEXTURE_2D_KHR`) | 0x30B1 | `texture_gl.cc:184-189` |
| `eglDestroyImageKHR` | | `texture_gl.cc:82,161` |
| `glEGLImageTargetTexture2DOES` | | `texture_gl.cc:212` |
| `glGenFramebuffers`, `glBindFramebuffer`, `glDeleteFramebuffers`, `glFramebufferTexture2D` | | `texture_gl.cc:99,159,166-167,179,191,238,253` |
| `glGenTextures`, `glBindTexture`, `glTexParameteri`, `glTexImage2D`, `glDeleteTextures`, `glFlush` | | `texture_gl.cc:75,95,158,169-176,195,203-213,256,269-272` |
| `GL_TEXTURE_2D` 0x0DE1, `GL_RGBA` 0x1908, `GL_UNSIGNED_BYTE` 0x1401, `GL_LINEAR` 0x2601, `GL_CLAMP_TO_EDGE` 0x812F, `GL_TEXTURE_WRAP_S/T` 0x2802/0x2803, `GL_FRAMEBUFFER` 0x8D40, `GL_COLOR_ATTACHMENT0` 0x8CE0 | | |
| `EGL_NO_IMAGE_KHR` | 0 | `texture_gl.cc:57,80,160` |
| `gdk_display_get_default`, `GDK_IS_WAYLAND_DISPLAY`, `gdk_wayland_display_get_wl_display`, `GDK_IS_X11_DISPLAY`, `gdk_x11_display_get_xdisplay` | | `video_output.cc:211-218` |
| `gdk_threads_add_idle`, `g_mutex_*`, `g_new0`, `g_free` | | `video_output.cc:274-298,260,86` |
| Flutter: `fl_texture_registrar_register_texture/unregister_texture/mark_texture_frame_available` | dropped | |

---

## 10. Open questions / undetermined

1. **IOSurface backing of the CVPixelBuffers.** The attrs dict has only `kCVPixelBufferMetalCompatibilityKey: true` (`OpenGLHelpers.swift:64-67`). Whether CoreVideo then backs the buffer with an IOSurface (needed for zero-copy Metal/Flutter and for `CVOpenGLTextureCache`) is not stated in the repo. Verify at runtime (`CVPixelBufferGetIOSurface != NULL`) before relying on it in Go.
2. **Texture target.** The code hard-codes `GL_TEXTURE_RECTANGLE` (`OpenGLHelpers.swift:143-171`) and never calls `CVOpenGLTextureGetTarget`. Confirm the cache returns RECTANGLE on current macOS.
3. **Vertical orientation.** No FLIP_Y on macOS. Confirm at runtime that row 0 of the CVPixelBuffer is the top of the video (as consumed by Flutter/Metal); the repo gives no evidence either way beyond shipping.
4. **Swift ARC release timing/order** of `TextureGLContext.pixelBuffer`/`texture` and `TextureHW.textureCache` relative to `deinit` bodies. Swift releases stored properties after `deinit` returns; the per-property order is not specified by the language. For a faithful port, choose: GL deletes (deinit body) → `CFRelease(texture)` → `CFRelease(pixelBuffer)`; and for `TextureHW`: deinit body → `CFRelease(textureCache)`. Undetermined exactly.
5. **Which thread `VideoOutput.deinit`/`TextureHW.deinit` run on** depends on who drops the last strong reference (worker job closures capture `self` strongly; Flutter retains the texture until `unregisterTexture` on main). Undetermined; a Go port needs an explicit choice (recommended: run teardown on the worker thread with the CGL context current, matching `disposeMPV`'s explicit `CGLSetCurrentContext`).
6. **Go substitute for "main thread".** darwin uses `DispatchQueue.main.async` (update callback hop, SW `initMPV`, `unregisterTexture`) and `DispatchQueue.main.sync` (resize notify, frame-available). With no Flutter there is no required main thread; decide whether to keep a host "main" executor to preserve ordering and blocking behaviour, or to collapse the hop.
7. **libmpv 0.42 vs headers v0.36.0** used by the build (`common/darwin/Makefile:6`). The render-param numeric values used are the same in the local client API 2.6 headers. Re-check `mpv_render_param` struct packing and any behaviour change in 0.42 (e.g. `vo=libmpv` requirements, the `video-out-params` key set).
8. **`vo=libmpv` with `vid=auto` set before the render context exists** (`native_video_controller/real.dart:156-188`): if a file is already loaded/playing when the controller is created, mpv may try to init the libmpv VO before `mpv_render_context_create`. The repo does not handle or document this.
9. **The fixed-size override by `video-params`** (Dart listener ignores configured width/height, `native_video_controller/real.dart:75-110`). Intentional or bug? Undetermined; a faithful port reproduces it.
10. **`bgr0` padding byte as alpha** in the macOS SW path (`TextureSW.swift:128`): mpv says the "0" byte is garbage, while BGRA consumers treat it as alpha. Whether Flutter's macOS compositor ignores alpha for texture layers is not determined from the repo.
11. **D3D11/DXGI constant values, GUIDs and COM vtable slot indices**: value to look up (headers unavailable locally).
12. **Darwin authorship.** Swift files have no headers. Upstream git blame (not available in a depth-1 clone) may show other contributors; the MIT notice in `LICENSE` covers the repo regardless.
