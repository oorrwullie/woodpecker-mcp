package main

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
)

type ingressConfig struct {
	address     string
	local, peer netip.Addr
}

// Loopback is the default. Temporary cleartext LAN ingress requires explicit
// distinct private IPv4 addresses for both the local listener and the proxy.
func configureIngress(lan, peer string) (ingressConfig, error) {
	if lan == "" && peer == "" {
		return ingressConfig{address: "127.0.0.1:8192"}, nil
	}
	localIP, localErr := netip.ParseAddr(lan)
	peerIP, peerErr := netip.ParseAddr(peer)
	if localErr != nil || peerErr != nil || !localIP.Is4() || !localIP.IsPrivate() || !peerIP.Is4() || !peerIP.IsPrivate() || localIP == peerIP {
		return ingressConfig{}, fmt.Errorf("LAN ingress requires distinct private IPv4 listener and proxy addresses")
	}
	return ingressConfig{address: net.JoinHostPort(localIP.String(), "8192"), local: localIP, peer: peerIP}, nil
}

func (c ingressConfig) restrict(next http.Handler) http.Handler {
	if !c.peer.IsValid() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip, parseErr := netip.ParseAddr(host)
		// Check the actual TCP peer, never proxy-supplied headers. The local
		// interface address permits Terry's own authenticated health check.
		if err != nil || parseErr != nil || (ip != c.peer && ip != c.local) {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
