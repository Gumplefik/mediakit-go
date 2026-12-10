# mediakit-go

A faithful Go port of the native video rendering core of [media_kit](https://github.com/media-kit/media-kit) (`media_kit_video`, commit `16ea556`). Names, steps, parameters and call order follow upstream.

- **Platforms:** macOS is ported, with both the hardware path (OpenGL into an IOSurface-backed texture) and the software path (`MPV_RENDER_API_TYPE_SW`). Windows and Linux are stubs for now.
- **Dependencies:** libmpv at run time, loaded through [purego](https://github.com/ebitengine/purego); no cgo.
- **Docs:** an overview in Chinese is `docs/OVERVIEW.md`. The research is in `docs/research/`, and the port plan and report are in `docs/plans/`. The plan and report predate the move to this repository and still call the package `pkg/mediakit`.

## Layout

| Path | What it is |
|---|---|
| `video/` | The ported core, package `video` (media_kit_video). File names follow the upstream files. |
| `video/testdata/trace/` | The golden call sequences, written by hand from the Swift source. |
| `internal/cf`, `internal/cgl`, `internal/cv`, `internal/libmpv` | purego bindings for CoreFoundation, CGL/OpenGL, CoreVideo and libmpv. |
| `internal/trace/` | The native-call recorder the consistency tests use; it records only with the `mediakit_trace` tag. |
| `testdata/` | Test videos. |

```go
import "github.com/Gumplefik/mediakit-go/video"
```

## Tests

```bash
go test ./...
go test -tags mediakit_trace ./...   # adds the golden call-sequence checks
```

Tests that need libmpv skip when it can't be loaded.

## License

MIT (`LICENSE`). The ported code comes from media_kit, which is MIT licensed; see `LICENSE.media_kit`.
