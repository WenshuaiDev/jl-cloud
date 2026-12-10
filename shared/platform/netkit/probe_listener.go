// Package netkit provides small networking utilities shared by platform
// lifecycle components.
package netkit

import (
	"net"
	"sync"
)

// ListenerProbe wraps a listener and closes Ready when the serving loop makes
// its first Accept call. Unlike signaling before invoking a blocking Serve
// method, this observes that the server has actually entered its accept loop.
type ListenerProbe struct {
	net.Listener

	ready chan struct{}
	once  sync.Once
}

func NewListenerProbe(listener net.Listener) *ListenerProbe {
	return &ListenerProbe{
		Listener: listener,
		ready:    make(chan struct{}),
	}
}

func (l *ListenerProbe) Ready() <-chan struct{} {
	return l.ready
}

func (l *ListenerProbe) Accept() (net.Conn, error) {
	l.once.Do(func() { close(l.ready) })
	return l.Listener.Accept()
}
