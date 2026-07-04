package discovery

import (
	"context"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/grandcat/zeroconf"
)

const serviceType = "_streamnest._tcp"
const domain = "local."

// PeerServer represents another StreamNest instance found on the LAN.
type PeerServer struct {
	Name string `json:"name"` // owner-chosen display name, e.g. "Dad's PC"
	Host string `json:"host"`
	Port int    `json:"port"`
	Addr string `json:"addr"` // best-guess reachable IP
}

// Registry holds discovered peers and is safe for concurrent access, since
// discovery runs continuously in the background while HTTP handlers read it.
type Registry struct {
	mu    sync.RWMutex
	peers map[string]PeerServer // keyed by instance name to dedupe
}

func NewRegistry() *Registry {
	return &Registry{peers: make(map[string]PeerServer)}
}

func (r *Registry) List() []PeerServer {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]PeerServer, 0, len(r.peers))
	for _, p := range r.peers {
		out = append(out, p)
	}
	return out
}

func (r *Registry) upsert(p PeerServer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.peers[p.Name] = p
}

func (r *Registry) remove(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.peers, name)
}

// lanInterfaces returns network interfaces likely to be real LAN adapters —
// excluding loopback, down interfaces, and common virtual adapter name
// patterns (VPNs, Hyper-V, WSL, etc).
func lanInterfaces() ([]net.Interface, error) {
	all, err := net.Interfaces()
	if err != nil {
		return nil, err
	}

	var out []net.Interface
	for _, iface := range all {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if iface.Flags&net.FlagMulticast == 0 {
			continue // mDNS requires multicast support
		}
		name := strings.ToLower(iface.Name)
		if strings.Contains(name, "vethernet") ||
			strings.Contains(name, "virtual") ||
			strings.Contains(name, "vpn") ||
			strings.Contains(name, "loopback") ||
			strings.Contains(name, "hamachi") ||
			strings.Contains(name, "radmin") ||
			strings.Contains(name, "vbox") ||
			strings.Contains(name, "vmware") ||
			strings.Contains(name, "docker") ||
			strings.Contains(name, "wsl") ||
			strings.Contains(name, "pseudo") ||
			strings.Contains(name, "hyper-v") ||
			strings.Contains(name, "tunnel") {
			continue
		}
		out = append(out, iface)
	}
	return out, nil
}

// Advertise announces this server on the LAN so other StreamNest instances
// can discover it. displayName should be something like "Porche's PC".
func Advertise(displayName string, port int) (io_Closer, error) {
	ifaces, err := lanInterfaces()
	if err != nil {
		log.Printf("mDNS: failed to detect LAN interfaces (falling back to all): %v", err)
		ifaces = nil
	}

	var names []string
	for _, i := range ifaces {
		names = append(names, i.Name)
	}
	log.Printf("mDNS: advertising %q on port %d via interfaces: %v", displayName, port, names)

	server, err := zeroconf.Register(
		displayName,
		serviceType,
		domain,
		port,
		[]string{"version=1"}, // TXT records, room to grow later
		ifaces,                 // explicit interfaces
	)
	if err != nil {
		return nil, err
	}
	return server, nil
}

// io_Closer avoids importing zeroconf's concrete type in callers.
type io_Closer interface {
	Shutdown()
}

// Browse continuously scans the LAN for other StreamNest instances and
// keeps the given Registry up to date. It runs until ctx is cancelled.
func Browse(ctx context.Context, registry *Registry, selfName string) error {
	ifaces, err := lanInterfaces()
	var opts []zeroconf.ClientOption
	if err != nil {
		log.Printf("mDNS browse: failed to detect LAN interfaces (falling back to all): %v", err)
	} else if len(ifaces) > 0 {
		var names []string
		for _, i := range ifaces {
			names = append(names, i.Name)
		}
		log.Printf("mDNS: browsing via interfaces: %v", names)
		opts = append(opts, zeroconf.SelectIfaces(ifaces))
	}

	resolver, err := zeroconf.NewResolver(opts...)
	if err != nil {
		return err
	}

	// Re-browse periodically since zeroconf's single browse call has a
	// limited window and doesn't natively notify on peer disappearance.
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	browseOnce := func() {
		browseCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()

		entries := make(chan *zeroconf.ServiceEntry)
		go func() {
			for entry := range entries {
				cleanedInstance := strings.ReplaceAll(entry.Instance, "\\", "")
				if cleanedInstance == selfName || entry.Instance == selfName {
					continue // don't list ourselves as a peer
				}
				addr := ""
				if len(entry.AddrIPv4) > 0 {
					addr = entry.AddrIPv4[0].String()
				}
				registry.upsert(PeerServer{
					Name: cleanedInstance,
					Host: entry.HostName,
					Port: entry.Port,
					Addr: addr,
				})
			}
		}()

		if err := resolver.Browse(browseCtx, serviceType, domain, entries); err != nil {
			log.Printf("mDNS browse error: %v", err)
		}
		<-browseCtx.Done()
	}

	browseOnce()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			browseOnce()
		}
	}
}
