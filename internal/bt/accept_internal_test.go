package bt

import (
	"errors"
	"net"
	"testing"
)

type nilAddrConn struct {
	net.Conn
	addr   net.Addr
	closed *int
}

func (c nilAddrConn) RemoteAddr() net.Addr { return c.addr }
func (c nilAddrConn) Close() error         { *c.closed++; return nil }

type fakeListener struct {
	net.Listener
	conns []net.Conn
}

func (l *fakeListener) Accept() (net.Conn, error) {
	if len(l.conns) == 0 {
		return nil, errors.New("closed")
	}
	c := l.conns[0]
	l.conns = l.conns[1:]
	return c, nil
}

// Connections without a remote address are closed and skipped, not handed
// to the torrent library (which crashed on them).
func TestAcceptSkipsConnectionsWithoutAnAddress(t *testing.T) {
	closed := 0
	var nilTCP *net.TCPAddr
	good := nilAddrConn{addr: &net.TCPAddr{IP: net.IPv4(10, 0, 0, 2), Port: 51413}, closed: &closed}
	l := addrListener{&fakeListener{conns: []net.Conn{
		nilAddrConn{addr: nil, closed: &closed},
		nilAddrConn{addr: nilTCP, closed: &closed},
		good,
	}}}
	c, err := l.Accept()
	if err != nil || c.RemoteAddr().String() != "10.0.0.2:51413" {
		t.Fatalf("got %v %v", c, err)
	}
	if closed != 2 {
		t.Fatalf("closed %d, want 2", closed)
	}
	if _, err := l.Accept(); err == nil {
		t.Fatal("the listener's error must come through")
	}
}
