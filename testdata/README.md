# testdata

- `rgb.mp4`: 64x48 clip, red/green/blue for 0.4s each. Copied from the mygo
  repository (`ui/video/testdata/rgb.mp4`), which is MIT licensed.
- `garbage.mkv`: 64 KiB of random bytes (Python `random.Random(4)`), not a
  video: the engine must report it as Failed.
- `anamorphic.mkv`: 64x48 pixels with a sample aspect ratio of 4:3, so it
  displays 85x48. Made with MacPorts ffmpeg
  (`ffmpeg -f lavfi -i testsrc=size=64x48:rate=10:duration=1 -vf setsar=4/3 -c:v libx264 -pix_fmt yuv420p -fflags +bitexact -map_metadata -1 anamorphic.mkv`).
- `matrix/`: seven samples copied from the mygo repository
  (`ui/video/testdata/matrix/`, upstream main), which is MIT licensed. They are
  the formats macOS's system engine fails on or plays inconsistently
  (MKV, WebM, HEVC in TS, VP9 in MP4, MJPEG in AVI).
- `two_audio.mkv`: 64x48 testsrc video with two sine audio streams titled
  "one" and "two". Made with MacPorts ffmpeg
  (`ffmpeg -f lavfi -i testsrc=size=64x48:rate=10:duration=2 -f lavfi -i sine=frequency=440:duration=2 -f lavfi -i sine=frequency=880:duration=2 -map 0:v -map 1:a -map 2:a -c:v libx264 -pix_fmt yuv420p -c:a aac -metadata:s:a:0 title=one -metadata:s:a:1 title=two -fflags +bitexact -map_metadata -1 two_audio.mkv`).
- `subtitle.mkv`: 64x48 testsrc video with one SubRip subtitle track, marked
  default, saying "Hello"
  (`printf '1\n00:00:00,000 --> 00:00:02,000\nHello\n' > s.srt; ffmpeg -f lavfi -i testsrc=size=64x48:rate=10:duration=2 -i s.srt -map 0:v -map 1:s -c:v libx264 -pix_fmt yuv420p -c:s srt -disposition:s:0 default -fflags +bitexact -map_metadata -1 subtitle.mkv`).
- `mediakit/`: inputs of the mediakit integration tests. Made with the
  local ffmpeg 9.1 (`/usr/local/bin/ffmpeg`).
  - `quadrants.mkv`: 64x48 H.264 yuv420p, 1 s at 10 fps; red top-left, green
    (`lime`, 0/255/0) top-right, blue bottom-left, white bottom-right
    (`ffmpeg -f lavfi -i color=c=red:s=32x24:r=10:d=1 -f lavfi -i color=c=lime:s=32x24:r=10:d=1 -f lavfi -i color=c=blue:s=32x24:r=10:d=1 -f lavfi -i color=c=white:s=32x24:r=10:d=1 -filter_complex "[0][1][2][3]xstack=inputs=4:layout=0_0|w0_0|0_h0|w0_h0" -c:v libx264 -pix_fmt yuv420p -fflags +bitexact -map_metadata -1 quadrants.mkv`).
  - `quadrants_rot90.mp4`: the same stream with a display matrix of rotation
    90 (`ffmpeg -display_rotation 90 -i quadrants.mkv -c copy -fflags +bitexact -map_metadata -1 quadrants_rot90.mp4`).
    `ffprobe -show_streams` reports `side_data_type=Display Matrix`,
    `rotation=90`.
  - `resize.mkv`: one H.264 stream, 0.5 s of 64x48 testsrc then 0.5 s of
    96x64 testsrc. The halves are encoded with in-band SPS/PPS and joined
    with the concat demuxer, so the second SPS survives the stream copy:
    `ffmpeg -f lavfi -i testsrc=size=64x48:rate=10:duration=0.5 -c:v libx264 -pix_fmt yuv420p -x264-params repeat-headers=1 -fflags +bitexact -map_metadata -1 a.mkv`,
    the same with `size=96x64` into `b.mkv`, then
    `printf "file 'a.mkv'\nfile 'b.mkv'\n" > list.txt; ffmpeg -f concat -safe 0 -i list.txt -c copy -fflags +bitexact -map_metadata -1 resize.mkv`.
    `ffprobe -show_frames` reports frames 0-4 at 64x48 and frames 5-9 at
    96x64.
