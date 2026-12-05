package runtime

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// guardedTransport gives the memory HTML driver the same address rules as
// Ferret's network policy. The driver uses its own HTTP client, so the engine
// policy does not reach it. The check runs on the resolved address of every
// connection, including redirects.
func guardedTransport(allowLoopback bool) *http.Transport {
	dialer := &net.Dialer{
		Timeout: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			return checkAddress(address, allowLoopback)
		},
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext

	return transport
}

func checkAddress(address string, allowLoopback bool) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("network policy: invalid address %q: %w", address, err)
	}

	ip := addrPort.Addr().Unmap()
	switch {
	case ip.IsLoopback():
		if allowLoopback {
			return nil
		}
		return fmt.Errorf("network policy: loopback address %s is not allowed", ip)
	case ip.IsPrivate(), ip.IsLinkLocalUnicast(), ip.IsLinkLocalMulticast(), ip.IsUnspecified(), ip.IsMulticast():
		return fmt.Errorf("network policy: address %s is not allowed", ip)
	}

	return nil
}
