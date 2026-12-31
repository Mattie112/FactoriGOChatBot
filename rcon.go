package main

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/gorcon/rcon"
)

const (
	// Factorio only answers between two game updates, so leave some room for e.g. an autosave
	rconTimeout = 5 * time.Second
	// In bytes, this is a limit of the RCON library (Factorio itself accepts more)
	maxRconCommandLength = rcon.MaxCommandLen
)

// factorioRcon keeps a single RCON connection open and reconnects when needed (e.g. when Factorio was restarted).
// It is safe for concurrent use, the connection of the library is not.
type factorioRcon struct {
	address  string
	password string
	timeout  time.Duration

	mu   sync.Mutex
	conn *rcon.Conn // nil = not connected
}

func newFactorioRcon(address string, password string, timeout time.Duration) *factorioRcon {
	return &factorioRcon{address: address, password: password, timeout: timeout}
}

func (f *factorioRcon) Execute(command string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	reusedConnection := f.conn != nil
	response, err := f.execute(command)
	// Only a connection that was already open can be stale. A new connection that fails will not work the second time.
	if reusedConnection && isConnectionClosed(err) {
		log.WithError(err).Debug("RCON connection was closed, reconnecting")
		return f.execute(command)
	}
	return response, err
}

func (f *factorioRcon) execute(command string) (string, error) {
	if f.conn == nil {
		conn, err := rcon.Dial(f.address, f.password, rcon.SetDialTimeout(f.timeout), rcon.SetDeadline(f.timeout))
		if err != nil {
			return "", err
		}
		f.conn = conn
	}

	response, err := f.conn.Execute(command)
	if err != nil {
		// These commands are refused before anything is sent, so the connection is still fine
		if !errors.Is(err, rcon.ErrCommandTooLong) && !errors.Is(err, rcon.ErrCommandEmpty) {
			// Never reuse this connection: a late response would be seen as the response to the next command
			_ = f.conn.Close()
			f.conn = nil
		}
		return "", err
	}
	return response, nil
}

// Close closes the connection (if there is one), a next command would open a new one.
// It does not wait for a command that is still in progress: that could take as long as the timeout, and this is used
// when the bot stops, which closes the connection anyway.
func (f *factorioRcon) Close() error {
	if !f.mu.TryLock() {
		return nil
	}
	defer f.mu.Unlock()

	if f.conn == nil {
		return nil
	}
	err := f.conn.Close()
	f.conn = nil
	return err
}

// Did the other side close the connection? A timeout does not count: Factorio may still execute that command, so sending
// it again could show a message twice.
func isConnectionClosed(err error) bool {
	if errors.Is(err, io.EOF) {
		return true
	}
	var opErr *net.OpError
	return errors.As(err, &opErr) && !opErr.Timeout()
}
