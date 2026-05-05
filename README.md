# waycast

A small CLI that streams a Wayland desktop to a browser over the local
network. You run `waycast connect` on the workstation, open the printed URL on
another device on the same LAN, and the screen shows up.

## What it does

- Captures a single output of a wlroots-based compositor (sway, Hyprland, ...)
- Encodes to H.264 (libx264, CPU)
- Wraps in RTP and sends to localhost
- A Go HTTP server reads those packets and serves them to a browser over
  WebRTC at `/tv`

LAN only. Video only (no audio). One viewer at a time works fine; multiple
viewers also work but share the same encoded stream.

## Requirements

- A wlroots compositor (sway, Hyprland, river, niri, ...)
- `wf-recorder` (uses the wlr-screencopy protocol; no portal/picker)
- `gstreamer-1.0` and the gst plugins providing `fdsrc`, `h264parse`,
  `rtph264pay`, `udpsink`, `x264enc` (gst-plugins-base/good/ugly on most
  distros)
- One of: `swaymsg`, `hyprctl`, or `wlr-randr` (for monitor enumeration)
- Go 1.26+

`waycast doctor` will tell you which of those are missing.

## How it works

```
compositor monitor
       |  wlr-screencopy
       v
   wf-recorder
       |  raw H.264 (libx264 ultrafast/zerolatency, baseline) on stdout
       v
   gst-launch-1.0 fdsrc fd=0
       |  h264parse + rtph264pay
       v
   udpsink -> 127.0.0.1:5004
       |
       v
   pion/webrtc receiver -> served at /tv
       |
       v
   browser <video> element on a LAN client
```

The Go binary orchestrates the two child processes (`wf-recorder` and
`gst-launch-1.0`), runs the HTTP server, and wires the WebRTC offer/answer
exchange.

## Build

```
go build ./cmd/waycast
```

## Usage

```
waycast doctor             # check the environment
waycast list               # list connected monitors
waycast connect            # start streaming
```

Connect flags:

- `--monitor <id|name>`: which output to capture. If omitted, uses the only
  monitor when there's one, or prompts for a numbered choice when there are
  several.
- `--profile low|balanced|high|auto`: framerate + bitrate tier (1500/4000/8000
  kbps; 30/30/60 fps). `auto` picks one based on host CPU. The capture
  resolution is always the monitor's native resolution; we don't scale.
- `--port N`: HTTP port (default 8080).
- `--verbose`: re-enables `gst-launch -v` and the per-connection diagnostic
  logs (ICE candidates, packet counters, state changes).

When the stream is running, open `http://<workstation-lan-ip>:8080/tv` from a
browser on the same network. Double-click the video to toggle fullscreen.

## Layout

```
cmd/waycast/             CLI entry
internal/capture/        wf-recorder subprocess wrapper
internal/pipeline/       gst-launch arg builder + spawn helpers
internal/server/         pion/webrtc, HTTP mux, RTP listener
internal/server/web/     index.html embedded into the binary
internal/sources/        monitor enumeration (sway / hyprland / wlr-randr)
internal/profile/        Low / Balanced / High presets
internal/doctor/         environment checks for `waycast doctor`
internal/netutil/        LAN IP detection for the printed URL
```

## Notes / limitations

- LAN only. No STUN/TURN configured, so the WebRTC connection won't traverse
  NAT.
- Hardware H.264 (VAAPI/NVENC) is intentionally not wired up. AMD VAAPI in
  particular added unacceptable latency on the development machine; libx264
  ultrafast on a modern CPU was both faster and simpler.
- The browser sees the monitor's native aspect ratio. Letterboxing on a
  client whose screen is a different shape is expected; double-click the
  video for fullscreen.
- Some Chromium-based browsers (Vivaldi, Brave on aggressive settings) strip
  UDP candidates in WebRTC and won't connect. Firefox and stock Chrome work.

## License

MIT. See [LICENSE](LICENSE).
