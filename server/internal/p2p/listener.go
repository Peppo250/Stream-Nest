package p2p

import (
	"net"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
)

const ProtocolID = "/streamnest/1.0.0"

// streamConn adapts a libp2p network.Stream to the net.Conn interface so
// it can be handed to Go's standard http.Serve, which only knows how to
// read/write net.Conn — it has no idea this connection travelled over a
// P2P mesh instead of a plain TCP socket.
type streamConn struct {
	network.Stream
}

func (s *streamConn) LocalAddr() net.Addr  { return fakeAddr{s.Conn().LocalPeer().String()} }
func (s *streamConn) RemoteAddr() net.Addr { return fakeAddr{s.Conn().RemotePeer().String()} }

type fakeAddr struct{ id string }

func (a fakeAddr) Network() string { return "libp2p" }
func (a fakeAddr) String() string  { return a.id }

// StreamListener implements net.Listener by handing out incoming libp2p
// streams as connections. This is what lets your existing http.Server
// (which only knows net.Listener) work unmodified over P2P.
type StreamListener struct {
	host    host.Host
	connCh  chan network.Stream
	closeCh chan struct{}
}

func NewStreamListener(h host.Host) *StreamListener {
	l := &StreamListener{
		host:    h,
		connCh:  make(chan network.Stream, 16),
		closeCh: make(chan struct{}),
	}
	h.SetStreamHandler(ProtocolID, func(s network.Stream) {
		select {
		case l.connCh <- s:
		case <-l.closeCh:
			s.Close()
		}
	})
	return l
}

func (l *StreamListener) Accept() (net.Conn, error) {
	select {
	case s := <-l.connCh:
		return &streamConn{s}, nil
	case <-l.closeCh:
		return nil, net.ErrClosed
	}
}

func (l *StreamListener) Close() error {
	close(l.closeCh)
	return nil
}

func (l *StreamListener) Addr() net.Addr {
	return fakeAddr{l.host.ID().String()}
}
