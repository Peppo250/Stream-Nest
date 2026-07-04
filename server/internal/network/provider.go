package network

import "net"

// Provider defines the interface for network transports.
type Provider interface {
	Listen() (net.Listener, error)
	Name() string
	Close() error
}
