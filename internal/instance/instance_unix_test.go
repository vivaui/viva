//go:build (darwin || linux) && !android

package instance

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// isolate gives a test its own claim directory.
func isolate(t testing.TB) {
	t.Helper()
	dir := t.TempDir()
	previous := claimDirectory
	claimDirectory = func() (string, error) { return dir, nil }
	t.Cleanup(func() { claimDirectory = previous })
}

// A copy started from a desktop and one started from a terminal can carry
// different temporary directories. The claim must not move with the environment:
// if it did, each copy would bind its own socket, both would become primary, and
// both would hold the same saved data.
func TestTheClaimDirectoryDoesNotFollowTheEnvironment(t *testing.T) {
	before, err := defaultClaimDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(before) {
		t.Fatalf("the claim directory %q is not absolute", before)
	}
	other := filepath.Join(t.TempDir(), strings.Repeat("deep-directory-", 6))
	t.Setenv("XDG_RUNTIME_DIR", other)
	t.Setenv("TMPDIR", other)
	t.Setenv("TEMP", other)
	t.Setenv("TMP", other)
	after, err := defaultClaimDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("the claim directory moved from %q to %q with the environment", before, after)
	}
}

// A claim directory too deep for a socket path must still claim: the path falls
// back to a short one instead of failing to bind, and both launches agree on it.
func TestALongClaimDirectoryKeepsTheSocketPathShort(t *testing.T) {
	base := t.TempDir()
	deep := filepath.Join(base, strings.Repeat("deep-directory-", 6), strings.Repeat("x", 40))
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if len(deep) <= maxSocketPath {
		t.Fatalf("the test needs a directory over %d bytes, got %d", maxSocketPath, len(deep))
	}

	path, err := socketPathIn(deep, "dev.test.deep")
	if err != nil {
		t.Fatalf("a deep claim directory leaves no socket path: %v", err)
	}
	if len(path) > maxSocketPath {
		t.Fatalf("socket path %q is %d bytes, over the %d-byte limit", path, len(path), maxSocketPath)
	}
	short := filepath.Join("/tmp", fmt.Sprintf("viva-%d", os.Getuid()))
	if !strings.HasPrefix(path, short+string(os.PathSeparator)) {
		t.Fatalf("a deep directory did not fall back to %s: %q", short, path)
	}
	if again, err := socketPathIn(deep, "dev.test.deep"); err != nil || again != path {
		t.Fatalf("the socket path is not stable: %q then %q (%v)", path, again, err)
	}

	// Claim goes through the same fallback: the directory the platform would
	// give is replaced by the deep one, so both launches below must still agree.
	previous := claimDirectory
	claimDirectory = func() (string, error) { return deep, nil }
	t.Cleanup(func() { claimDirectory = previous })

	got := make(chan []string, 1)
	first, primary, err := Claim("dev.test.deep", nil, false, func(launch Launch) { got <- launch.Args })
	if err != nil || !primary {
		t.Fatalf("claim with a deep directory: primary %v, err %v", primary, err)
	}
	defer first.Close()
	if second, primary, err := Claim("dev.test.deep", []string{"handoff"}, false, func(Launch) {
		t.Error("the second process must not serve")
	}); err != nil || primary || second != nil {
		t.Fatalf("second claim: primary %v, err %v", primary, err)
	}
	select {
	case args := <-got:
		if len(args) != 1 || args[0] != "handoff" {
			t.Fatalf("handler got %q", args)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the arguments never arrived")
	}
}

func TestCloseDoesNotRemoveNewerClaimSocket(t *testing.T) {
	isolate(t)
	const id = "dev.test.close-race"

	first, primary, err := Claim(id, nil, false, func(Launch) {})
	if err != nil || !primary {
		t.Fatalf("first claim: primary=%v err=%v", primary, err)
	}
	// Simulate the window after first's listener stopped accepting and another
	// process claimed the address before first.Close finishes removing the path.
	first.listener.Close()
	<-first.done

	got := make(chan []string, 1)
	second, primary, err := Claim(id, nil, false, func(launch Launch) { got <- launch.Args })
	if err != nil || !primary {
		t.Fatalf("second claim: primary=%v err=%v", primary, err)
	}
	defer second.Close()

	first.Close()

	third, primary, err := Claim(id, []string{"handoff"}, false, func(Launch) {
		t.Error("third process became primary while second is still running")
	})
	if third != nil {
		third.Close()
	}
	if err != nil || primary {
		t.Fatalf("third claim after first.Close(): primary=%v err=%v", primary, err)
	}
	select {
	case args := <-got:
		if len(args) != 1 || args[0] != "handoff" {
			t.Fatalf("second handler got %q, want [handoff]", args)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handoff to second never arrived")
	}
}

func TestConcurrentStaleClaimProducesSinglePrimary(t *testing.T) {
	isolate(t)
	const id = "dev.test.stale-race"
	const workers = 8
	const rounds = 20

	addr, err := claimAddress(id)
	if err != nil {
		t.Fatal(err)
	}

	for round := range rounds {
		stale, err := net.Listen("unix", addr)
		if err != nil {
			t.Fatalf("round %d: create stale socket: %v", round, err)
		}
		if ul, ok := stale.(*net.UnixListener); ok {
			ul.SetUnlinkOnClose(false)
		}
		stale.Close()

		var ready sync.WaitGroup
		ready.Add(workers)
		start := make(chan struct{})
		type result struct {
			inst    *Instance
			primary bool
			err     error
		}
		results := make([]result, workers)
		delivered := make(chan string, workers)

		var done sync.WaitGroup
		done.Add(workers)
		for i := range workers {
			go func(idx int) {
				defer done.Done()
				ready.Done()
				<-start
				inst, primary, err := Claim(id, []string{fmt.Sprintf("worker-%d", idx)}, false, func(launch Launch) {
					if len(launch.Args) == 1 {
						delivered <- launch.Args[0]
					}
				})
				results[idx] = result{inst: inst, primary: primary, err: err}
			}(i)
		}
		ready.Wait()
		close(start)
		done.Wait()

		var primaries []*Instance
		for idx, res := range results {
			if res.err != nil {
				for _, p := range primaries {
					p.Close()
				}
				t.Fatalf("round %d worker %d: claim err=%v", round, idx, res.err)
			}
			if res.primary {
				primaries = append(primaries, res.inst)
			}
		}
		if len(primaries) != 1 {
			for _, p := range primaries {
				p.Close()
			}
			t.Fatalf("round %d: got %d primaries, want 1", round, len(primaries))
		}
		if len(delivered) != workers-1 {
			primaries[0].Close()
			t.Fatalf("round %d: delivered %d launches, want %d", round, len(delivered), workers-1)
		}

		// Verify the winner's socket is still present by handing off one more launch.
		probe, primary, err := Claim(id, []string{"probe"}, false, func(Launch) {})
		if probe != nil {
			probe.Close()
		}
		if err != nil || primary {
			primaries[0].Close()
			t.Fatalf("round %d: probe after race: primary=%v err=%v", round, primary, err)
		}
		primaries[0].Close()
	}
}

func TestConcurrentClaimAndCloseKeepsLiveSocket(t *testing.T) {
	isolate(t)
	const id = "dev.test.concurrent-close"
	const rounds = 25

	for round := range rounds {
		first, primary, err := Claim(id, nil, false, func(Launch) {})
		if err != nil || !primary {
			t.Fatalf("round %d: initial claim: primary=%v err=%v", round, primary, err)
		}

		var ready sync.WaitGroup
		ready.Add(2)
		start := make(chan struct{})

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			ready.Done()
			<-start
			first.Close()
		}()

		var second *Instance
		var secondPrimary bool
		var secondErr error
		go func() {
			defer wg.Done()
			ready.Done()
			<-start
			second, secondPrimary, secondErr = Claim(id, []string{"from-second"}, false, func(Launch) {})
		}()

		ready.Wait()
		close(start)
		wg.Wait()

		if secondErr != nil {
			if second != nil {
				second.Close()
			}
			t.Fatalf("round %d: second claim err=%v", round, secondErr)
		}
		if secondPrimary {
			// If second became primary, first.Close() must not have unlinked second's socket.
			probe, probePrimary, probeErr := Claim(id, []string{"probe"}, false, func(Launch) {})
			if probe != nil {
				probe.Close()
			}
			second.Close()
			if probeErr != nil || probePrimary {
				t.Fatalf("round %d: probe while second primary: primary=%v err=%v", round, probePrimary, probeErr)
			}
		}
	}
}

func TestPeerDisconnectedDuringHandoff(t *testing.T) {
	for _, cause := range []error{io.EOF, syscall.EPIPE, syscall.ECONNRESET, syscall.ENOTCONN} {
		err := &net.OpError{Op: "write", Net: "unix", Err: os.NewSyscallError("write", cause)}
		if !peerDisconnected(err) {
			t.Errorf("missed disconnected listener: %v", err)
		}
	}
	for _, cause := range []error{os.ErrDeadlineExceeded, syscall.EACCES, syscall.EAGAIN, io.ErrUnexpectedEOF} {
		if peerDisconnected(cause) {
			t.Errorf("would discard a possibly live socket on %v", cause)
		}
	}
}
