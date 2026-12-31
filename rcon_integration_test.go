package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	legacy "github.com/forewing/csgo-rcon"
	"github.com/gorcon/rcon"
)

const testPassword = "loopback"

type rconServer struct {
	address     string
	connections atomic.Int64
	commands    atomic.Int64
}

// Serve one client at a time over real TCP. Frame packets independently
// of either library and keep the socket open after each single reply.
func startRCONServer(t testing.TB) *rconServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &rconServer{address: listener.Addr().String()}
	done := make(chan struct{})
	var mu sync.Mutex
	var active net.Conn
	var stopped bool
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			if stopped {
				mu.Unlock()
				_ = conn.Close()
				return
			}
			active = conn
			mu.Unlock()
			s.connections.Add(1)
			s.serve(conn)
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		mu.Lock()
		stopped = true
		if active != nil {
			_ = active.Close()
		}
		mu.Unlock()
		<-done
	})
	return s
}

func (s *rconServer) serve(conn net.Conn) {
	authenticated := false
	for {
		var size uint32
		if binary.Read(conn, binary.LittleEndian, &size) != nil || size < 10 || size > 65536 {
			return
		}
		packet := make([]byte, size)
		if _, err := io.ReadFull(conn, packet); err != nil {
			return
		}
		id := binary.LittleEndian.Uint32(packet)
		kind := binary.LittleEndian.Uint32(packet[4:])
		body := string(packet[8 : size-2])
		var replyType uint32
		switch {
		case kind == 3 && !authenticated:
			authenticated = body == testPassword
			if !authenticated {
				id = ^uint32(0)
			}
			replyType, body = 2, ""
		case kind == 2 && authenticated:
			s.commands.Add(1)
			switch body {
			case "disconnect":
				return
			case "no reply":
				continue
			case "/players online count":
				body = "Online players (3):"
			case "chat":
				body = ""
			}
		default:
			return
		}
		reply := make([]byte, 14+len(body))
		binary.LittleEndian.PutUint32(reply, uint32(len(reply)-4))
		binary.LittleEndian.PutUint32(reply[4:], id)
		binary.LittleEndian.PutUint32(reply[8:], replyType)
		copy(reply[12:], body)
		if _, err := conn.Write(reply); err != nil || !authenticated {
			return
		}
	}
}

func TestRCONReuse(t *testing.T) {
	s := startRCONServer(t)
	client := newFactorioRCON(s.address, testPassword, 500*time.Millisecond)
	defer client.Close()

	if reply, err := client.Execute("chat"); err != nil || reply != "" {
		t.Fatalf("empty chat reply = %q, %v", reply, err)
	}
	// A connection-wide deadline set only at dial would now have expired.
	time.Sleep(client.timeout + 50*time.Millisecond)
	if n, err := getPlayersOnlineFromFactorio(client); err != nil || n != 3 {
		t.Fatalf("player count = %d, %v", n, err)
	}
	if got := s.connections.Load(); got != 1 {
		t.Fatalf("opened %d connections, want 1", got)
	}
	client.Close()
	if _, err := client.Execute("/seed"); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("after Close: %v", err)
	}
}

func TestRCONConcurrent(t *testing.T) {
	s := startRCONServer(t)
	client := newFactorioRCON(s.address, testPassword, 2*time.Second)
	defer client.Close()
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			command := fmt.Sprintf("player %d %s", i, strings.Repeat("ø", 300))
			if got, err := client.Execute(command); err != nil || got != command {
				t.Errorf("request %d received wrong reply or error: %v", i, err)
			}
		})
	}
	wg.Wait()
	if got := s.connections.Load(); got != 1 {
		t.Fatalf("opened %d connections, want 1", got)
	}
}

func TestRCONAuthFailure(t *testing.T) {
	s := startRCONServer(t)
	client := newFactorioRCON(s.address, "wrong", time.Second)
	defer client.Close()
	if _, err := client.Execute("/seed"); !errors.Is(err, rcon.ErrAuthFailed) {
		t.Fatalf("expected authentication failure, got %v", err)
	}
}

func TestRCONReconnectWithoutReplay(t *testing.T) {
	for _, failure := range []string{"disconnect", "no reply"} {
		t.Run(failure, func(t *testing.T) {
			s := startRCONServer(t)
			client := newFactorioRCON(s.address, testPassword, 500*time.Millisecond)
			defer client.Close()
			if _, err := client.Execute(failure); err == nil {
				t.Fatal("expected a connection error")
			}
			if got, err := client.Execute("next"); err != nil || got != "next" {
				t.Fatalf("after reconnect: %q, %v", got, err)
			}
			if s.connections.Load() != 2 || s.commands.Load() != 2 {
				t.Fatalf("expected two connections and no replay, got %d connections and %d commands",
					s.connections.Load(), s.commands.Load())
			}
		})
	}
}

// Use a shorter deadline than production to keep CI fast. Both clients
// receive the same immediate reply, with no trailing packet or EOF.
func BenchmarkRCON(b *testing.B) {
	const timeout = 100 * time.Millisecond
	for _, name := range []string{"forewing", "gorcon"} {
		b.Run(name, func(b *testing.B) {
			s := startRCONServer(b)
			var client RconClient
			if name == "forewing" {
				client = legacy.New(s.address, testPassword, timeout)
			} else {
				c := newFactorioRCON(s.address, testPassword, timeout)
				defer c.Close()
				client = c
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				got, err := client.Execute("/players online count")
				if err != nil || got != "Online players (3):" {
					b.Fatalf("reply = %q, %v", got, err)
				}
			}
			b.StopTimer()
			b.ReportMetric(float64(s.connections.Load())/float64(b.N), "connections/op")
		})
	}
}
