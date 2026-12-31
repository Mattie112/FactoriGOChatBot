package main

import (
	"errors"
	"net"
	"sync"
	"time"

	"github.com/gorcon/rcon"
)

// factorioRCON owns one lazily authenticated connection. gorcon uses the
// same request ID for every command, so serialize the entire round trip.
type factorioRCON struct {
	address  string
	password string
	timeout  time.Duration

	mu     sync.Mutex
	conn   *rcon.Conn
	closed bool
}

func newFactorioRCON(address, password string, timeout time.Duration) *factorioRCON {
	return &factorioRCON{address: address, password: password, timeout: timeout}
}

func (c *factorioRCON) Execute(command string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return "", net.ErrClosed
	}

	if c.conn == nil {
		conn, err := rcon.Dial(c.address, c.password,
			rcon.SetDialTimeout(c.timeout), rcon.SetDeadline(c.timeout))
		if err != nil {
			return "", err
		}
		c.conn = conn
	}

	reply, err := c.conn.Execute(command)
	if err != nil {
		if !errors.Is(err, rcon.ErrCommandEmpty) && !errors.Is(err, rcon.ErrCommandTooLong) {
			// A late response could be mistaken for the next command's reply.
			// Reconnect on the next call. Replaying chat could duplicate it.
			_ = c.conn.Close()
			c.conn = nil
		}
		return "", err
	}
	return reply, nil
}

func (c *factorioRCON) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.closed = true
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
}
