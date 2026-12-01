// Package bus runs the embedded NATS server: a real NATS server in-process
// with no network listener, core NATS only (brief R54).
package bus

import (
	"fmt"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

// Bus wraps the in-process NATS server.
type Bus struct {
	srv *server.Server
}

// Start boots the embedded server. It never opens a network listener.
func Start() (*Bus, error) {
	opts := &server.Options{
		ServerName: "gridrc-embedded",
		DontListen: true,
		JetStream:  false,
		NoLog:      true,
		NoSigs:     true,
		MaxPayload: 1 << 20,
	}
	srv, err := server.NewServer(opts)
	if err != nil {
		return nil, fmt.Errorf("embedded nats: %w", err)
	}
	go srv.Start()
	if !srv.ReadyForConnections(10 * time.Second) {
		return nil, fmt.Errorf("embedded nats: not ready within 10s")
	}
	return &Bus{srv: srv}, nil
}

// Connect opens an in-process client connection.
func (b *Bus) Connect(name string) (*nats.Conn, error) {
	nc, err := nats.Connect("", nats.InProcessServer(b.srv), nats.Name(name), nats.NoReconnect())
	if err != nil {
		return nil, fmt.Errorf("embedded nats connect %s: %w", name, err)
	}
	return nc, nil
}

// Listening reports whether the server has any client listener; always false.
func (b *Bus) Listening() bool { return b.srv.Addr() != nil }

// Shutdown stops the server.
func (b *Bus) Shutdown() {
	b.srv.Shutdown()
	b.srv.WaitForShutdown()
}

// Subject returns a workspace-scoped subject (one prefix per workspace, R54).
func Subject(workspaceID, rest string) string {
	return "ws." + workspaceID + "." + rest
}
