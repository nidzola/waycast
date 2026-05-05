package pipeline

import "fmt"

const (
	rtpHost = "127.0.0.1"
	// rtpMTU keeps RTP packets under standard Ethernet MTU (1500 bytes) once
	// you account for IP/UDP/RTP headers; avoids IP fragmentation that can
	// drop frames on Wi-Fi.
	rtpMTU = 1200
	// queueTimeNs is the non-leaky pre-h264parse buffer size in nanoseconds.
	// Absorbs encoder bursts via backpressure rather than dropping.
	queueTimeNs = 200_000_000
	// leakyQueueTimeNs caps the post-RTP-payloader queue. Leaky=downstream
	// drops old packets if the network can't keep up.
	leakyQueueTimeNs = 50_000_000
)

type Options struct {
	Port    int
	Verbose bool
}

// Build returns the gst-launch-1.0 argv that reads a raw H.264 byte stream
// from stdin (fd=0, fed by wf-recorder), parses it, packetises it as RTP
// payload type 96, and ships it to udpsink at rtpHost:opts.Port.
func Build(opts Options) []string {
	gstFlag := "-q"
	if opts.Verbose {
		gstFlag = "-v"
	}
	return []string{
		"gst-launch-1.0", gstFlag,
		"fdsrc", "fd=0", "do-timestamp=true",
		"!",
		"queue", "max-size-buffers=0", "max-size-bytes=0",
		fmt.Sprintf("max-size-time=%d", queueTimeNs),
		"!",
		"h264parse", "config-interval=1",
		"!",
		"video/x-h264,stream-format=byte-stream,alignment=au",
		"!",
		"rtph264pay", "pt=96", fmt.Sprintf("mtu=%d", rtpMTU), "config-interval=1",
		"!",
		"queue", "leaky=downstream", "max-size-buffers=0", "max-size-bytes=0",
		fmt.Sprintf("max-size-time=%d", leakyQueueTimeNs),
		"!",
		"udpsink", "sync=false", "async=false",
		fmt.Sprintf("host=%s", rtpHost),
		fmt.Sprintf("port=%d", opts.Port),
	}
}
