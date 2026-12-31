package main

import (
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorcon/rcon"
)

const testRconPassword = "secret"

// testRconServer is a minimal RCON server that behaves like Factorio. The one from the library (rcontest) cannot close
// connections while a client is still connected, and that is exactly what happens when Factorio is restarted.
type testRconServer struct {
	address string
	// Called for every command, returns the response
	handler func(command string) string

	mu           sync.Mutex
	conns        []net.Conn
	commands     []string
	disconnected chan struct{} // Receives a value for every connection that is closed
}

func startTestRconServer(t *testing.T, handler func(command string) string) *testRconServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &testRconServer{address: listener.Addr().String(), handler: handler, disconnected: make(chan struct{}, 10)}
	t.Cleanup(func() {
		_ = listener.Close()
		server.closeConnections()
	})
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			server.mu.Lock()
			server.conns = append(server.conns, conn)
			server.mu.Unlock()
			go server.serve(conn)
		}
	}()
	return server
}

func (s *testRconServer) serve(conn net.Conn) {
	for {
		request := &rcon.Packet{}
		if _, err := request.ReadFrom(conn); err != nil {
			s.disconnected <- struct{}{}
			return
		}
		if request.Type == rcon.SERVERDATA_AUTH {
			id := request.ID
			if request.Body() != testRconPassword {
				id = -1
			}
			_, _ = rcon.NewPacket(rcon.SERVERDATA_AUTH_RESPONSE, id, "").WriteTo(conn)
			continue
		}
		s.mu.Lock()
		s.commands = append(s.commands, request.Body())
		s.mu.Unlock()
		_, _ = rcon.NewPacket(rcon.SERVERDATA_RESPONSE_VALUE, request.ID, s.handler(request.Body())).WriteTo(conn)
	}
}

func (s *testRconServer) closeConnections() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, conn := range s.conns {
		_ = conn.Close()
	}
}

// The number of connections made so far, and the commands received
func (s *testRconServer) received() (int, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns), append([]string(nil), s.commands...)
}

func echo(command string) string {
	return "re: " + command
}

func mustExecute(t *testing.T, client RconClient, command string) {
	t.Helper()
	got, err := client.Execute(command)
	if err != nil {
		t.Fatalf("Execute(%q) error = %v", command, err)
	}
	if want := echo(command); got != want {
		t.Fatalf("Execute(%q) = %q, want %q", command, got, want)
	}
}

func Test_factorioRcon_reusesConnection(t *testing.T) {
	server := startTestRconServer(t, echo)
	client := newFactorioRcon(server.address, testRconPassword, 5*time.Second)

	start := time.Now()
	for _, command := range []string{"one", "two", "three"} {
		mustExecute(t, client, command)
	}
	// The previous library waited for its timeout after every response
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Execute() took %v for 3 commands, it must not wait for the timeout", elapsed)
	}
	if conns, _ := server.received(); conns != 1 {
		t.Errorf("made %d connections, want 1", conns)
	}
}

func Test_factorioRcon_idleConnection(t *testing.T) {
	server := startTestRconServer(t, echo)
	client := newFactorioRcon(server.address, testRconPassword, 250*time.Millisecond)

	mustExecute(t, client, "one")
	// The timeout is for a single command, it must not end a connection that is just not used for a while
	time.Sleep(client.timeout + 100*time.Millisecond)
	mustExecute(t, client, "two")

	if conns, _ := server.received(); conns != 1 {
		t.Errorf("made %d connections, want 1", conns)
	}
}

func Test_factorioRcon_refusedCommand(t *testing.T) {
	server := startTestRconServer(t, echo)
	client := newFactorioRcon(server.address, testRconPassword, 5*time.Second)

	mustExecute(t, client, "one")
	if _, err := client.Execute(strings.Repeat("a", maxRconCommandLength+1)); !errors.Is(err, rcon.ErrCommandTooLong) {
		t.Errorf("Execute() error = %v, want %v", err, rcon.ErrCommandTooLong)
	}
	if _, err := client.Execute(""); !errors.Is(err, rcon.ErrCommandEmpty) {
		t.Errorf("Execute() error = %v, want %v", err, rcon.ErrCommandEmpty)
	}
	mustExecute(t, client, "two")

	conns, commands := server.received()
	if conns != 1 {
		t.Errorf("made %d connections, want 1", conns)
	}
	if want := []string{"one", "two"}; !reflect.DeepEqual(commands, want) {
		t.Errorf("server received %q, want %q", commands, want)
	}
}

func Test_factorioRcon_close(t *testing.T) {
	server := startTestRconServer(t, echo)
	client := newFactorioRcon(server.address, testRconPassword, 5*time.Second)

	if err := client.Close(); err != nil {
		t.Errorf("Close() error = %v without a connection", err)
	}
	mustExecute(t, client, "test")
	if err := client.Close(); err != nil {
		t.Errorf("Close() error = %v", err)
	}
	select {
	case <-server.disconnected:
	case <-time.After(5 * time.Second):
		t.Error("Close() did not close the connection")
	}
}

func Test_factorioRcon_closeDoesNotWait(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	server := startTestRconServer(t, func(command string) string {
		close(started)
		<-release
		return echo(command)
	})
	client := newFactorioRcon(server.address, testRconPassword, 5*time.Second)

	done := make(chan struct{})
	go func() {
		_, _ = client.Execute("slow")
		close(done)
	}()
	<-started

	start := time.Now()
	_ = client.Close()
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("Close() took %v, it must not wait for a command", elapsed)
	}
	close(release)
	<-done
}

func Test_factorioRcon_reconnects(t *testing.T) {
	server := startTestRconServer(t, echo)
	client := newFactorioRcon(server.address, testRconPassword, 5*time.Second)

	mustExecute(t, client, "before")
	server.closeConnections() // Factorio was restarted
	mustExecute(t, client, "after")

	conns, commands := server.received()
	if conns != 2 {
		t.Errorf("made %d connections, want 2", conns)
	}
	if want := []string{"before", "after"}; !reflect.DeepEqual(commands, want) {
		t.Errorf("server received %q, want %q", commands, want)
	}
}

func Test_factorioRcon_timeout(t *testing.T) {
	release := make(chan struct{})
	server := startTestRconServer(t, func(command string) string {
		if command == "slow" {
			<-release
		}
		return echo(command)
	})
	t.Cleanup(func() { close(release) })
	client := newFactorioRcon(server.address, testRconPassword, 250*time.Millisecond)

	mustExecute(t, client, "first")
	var netErr net.Error
	if _, err := client.Execute("slow"); !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("Execute() error = %v, want a timeout", err)
	}
	// The response to the slow command must not be mixed up with the response to this one
	mustExecute(t, client, "next")

	// The slow command must not be sent again, Factorio may still execute it
	if _, commands := server.received(); !reflect.DeepEqual(commands, []string{"first", "slow", "next"}) {
		t.Errorf("server received %q, every command must be sent once", commands)
	}
}

func Test_factorioRcon_errors(t *testing.T) {
	server := startTestRconServer(t, echo)

	if _, err := newFactorioRcon(server.address, "wrong", 5*time.Second).Execute("test"); !errors.Is(err, rcon.ErrAuthFailed) {
		t.Errorf("Execute() error = %v, want %v", err, rcon.ErrAuthFailed)
	}

	// Nothing is listening on this address (anymore)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = listener.Close()
	if _, err := newFactorioRcon(listener.Addr().String(), testRconPassword, 5*time.Second).Execute("test"); err == nil {
		t.Error("Execute() expected an error when Factorio cannot be reached")
	}
}

func Test_factorioRcon_concurrent(t *testing.T) {
	server := startTestRconServer(t, echo)
	client := newFactorioRcon(server.address, testRconPassword, 5*time.Second)

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			command := fmt.Sprintf("command %d", i)
			if got, err := client.Execute(command); err != nil || got != echo(command) {
				t.Errorf("Execute(%q) = %q, %v", command, got, err)
			}
		})
	}
	wg.Wait()
	if conns, _ := server.received(); conns != 1 {
		t.Errorf("made %d connections, want 1", conns)
	}
}
