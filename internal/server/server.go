package server

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

const (
	// RTPListenAddr is where pion listens for RTP packets coming from the
	// local gst pipeline.
	RTPListenAddr = ":5004"
	// RTPPort is the port pipeline.Build's udpsink should target. Must match
	// RTPListenAddr's port.
	RTPPort = 5004

	// logEvery throttles the verbose RTP packet counter.
	logEvery = 300
)

//go:embed web/index.html
var indexHTML []byte

type Server struct {
	mu       sync.Mutex
	tracks   []*webrtc.TrackLocalStaticRTP
	api      *webrtc.API
	pktCount uint64
	verbose  bool
}

// New builds a Server with the given H264 SDP fmtp line registered on its
// MediaEngine. The resulting *webrtc.API is reused for every incoming offer.
func New(h264Fmtp string, verbose bool) (*Server, error) {
	me := &webrtc.MediaEngine{}
	err := me.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:    webrtc.MimeTypeH264,
			ClockRate:   90000,
			SDPFmtpLine: h264Fmtp,
		},
		PayloadType: 96,
	}, webrtc.RTPCodecTypeVideo)
	if err != nil {
		return nil, fmt.Errorf("register h264 codec: %w", err)
	}
	return &Server{
		api:     webrtc.NewAPI(webrtc.WithMediaEngine(me)),
		verbose: verbose,
	}, nil
}

// Start binds the RTP UDP listener (validating the bind synchronously) and
// spawns goroutines for the RTP read loop and the HTTP server. Errors from
// the HTTP server are logged. Returns nil after a successful bind.
func (s *Server) Start(httpPort int) error {
	conn, err := net.ListenPacket("udp", RTPListenAddr)
	if err != nil {
		return fmt.Errorf("rtp bind: %w", err)
	}
	if s.verbose {
		log.Printf("rtp listening on %s", conn.LocalAddr())
	}
	go s.readRTP(conn)
	go s.runHTTP(httpPort)
	return nil
}

func (s *Server) readRTP(conn net.PacketConn) {
	buf := make([]byte, 1600)
	var udpCount, badCount uint64
	for {
		n, src, err := conn.ReadFrom(buf)
		if err != nil {
			continue
		}
		udpCount++
		if s.verbose && (udpCount == 1 || udpCount%logEvery == 0) {
			log.Printf("rtp: %d UDP packets from %s, %d unparseable", udpCount, src, badCount)
		}
		var pkt rtp.Packet
		if err := pkt.Unmarshal(buf[:n]); err != nil {
			badCount++
			continue
		}
		s.fanout(&pkt)
	}
}

func (s *Server) runHTTP(port int) {
	mux := http.NewServeMux()
	mux.HandleFunc("/tv", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.Handle("/", http.RedirectHandler("/tv", http.StatusFound))
	mux.HandleFunc("/offer", s.handleOffer)

	addr := fmt.Sprintf(":%d", port)
	if s.verbose {
		log.Println("HTTP server on", addr)
	}
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Println("http server stopped:", err)
	}
}

func (s *Server) fanout(pkt *rtp.Packet) {
	s.mu.Lock()
	tracks := make([]*webrtc.TrackLocalStaticRTP, len(s.tracks))
	copy(tracks, s.tracks)
	s.pktCount++
	count := s.pktCount
	s.mu.Unlock()

	if s.verbose && (count == 1 || count%logEvery == 0) {
		log.Printf("RTP in: %d packets, active tracks: %d", count, len(tracks))
	}

	for _, t := range tracks {
		if err := t.WriteRTP(pkt); err != nil {
			go s.removeTrack(t)
		}
	}
}

func (s *Server) handleOffer(w http.ResponseWriter, r *http.Request) {
	var offer webrtc.SessionDescription
	if err := json.NewDecoder(r.Body).Decode(&offer); err != nil {
		http.Error(w, "invalid offer", http.StatusBadRequest)
		return
	}
	pc, err := s.api.NewPeerConnection(webrtc.Configuration{ICEServers: []webrtc.ICEServer{}})
	if err != nil {
		http.Error(w, "pc error", http.StatusInternalServerError)
		return
	}
	if s.verbose {
		pc.OnICECandidate(func(c *webrtc.ICECandidate) {
			if c != nil {
				log.Println("ICE candidate:", c.String())
			}
		})
		pc.OnICEConnectionStateChange(func(state webrtc.ICEConnectionState) {
			log.Println("ICE state:", state)
		})
	}

	track, err := webrtc.NewTrackLocalStaticRTP(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264, ClockRate: 90000},
		"video", "waycast",
	)
	if err != nil {
		http.Error(w, "track error", http.StatusInternalServerError)
		return
	}

	var once sync.Once
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if s.verbose {
			log.Println("connection state:", state)
		}
		if state == webrtc.PeerConnectionStateFailed ||
			state == webrtc.PeerConnectionStateClosed ||
			state == webrtc.PeerConnectionStateDisconnected {
			once.Do(func() {
				s.removeTrack(track)
				pc.Close()
			})
		}
	})

	if err := pc.SetRemoteDescription(offer); err != nil {
		http.Error(w, "remote desc error", http.StatusBadRequest)
		return
	}

	sender, err := pc.AddTrack(track)
	if err != nil {
		http.Error(w, "add track error", http.StatusInternalServerError)
		return
	}
	go func() {
		buf := make([]byte, 1500)
		for {
			if _, _, err := sender.Read(buf); err != nil {
				return
			}
		}
	}()

	s.mu.Lock()
	s.tracks = append(s.tracks, track)
	s.mu.Unlock()

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		http.Error(w, "answer error", http.StatusInternalServerError)
		return
	}
	if err := pc.SetLocalDescription(answer); err != nil {
		http.Error(w, "local desc error", http.StatusInternalServerError)
		return
	}
	<-webrtc.GatheringCompletePromise(pc)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(pc.LocalDescription())
}

func (s *Server) removeTrack(target *webrtc.TrackLocalStaticRTP) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, t := range s.tracks {
		if t == target {
			s.tracks = append(s.tracks[:i], s.tracks[i+1:]...)
			if s.verbose {
				log.Println("track removed, active:", len(s.tracks))
			}
			return
		}
	}
}
