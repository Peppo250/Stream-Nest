package network

import "net"

type LANProvider struct {
	addr string
	ln   net.Listener
}

func NewLANProvider(addr string) *LANProvider {
	return &LANProvider{addr: addr}
}

func (p *LANProvider) Listen() (net.Listener, error) {
	ln, err := net.Listen("tcp", p.addr)
	if err != nil {
		return nil, err
	}
	p.ln = ln
	return ln, nil
}

func (p *LANProvider) Name() string {
	return "LAN"
}

func (p *LANProvider) Close() error {
	if p.ln != nil {
		return p.ln.Close()
	}
	return nil
}
