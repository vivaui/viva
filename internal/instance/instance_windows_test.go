//go:build windows

package instance

import (
	"os"
	"os/exec"
	"strconv"
	"testing"
)

// isolate has nothing to hand out on Windows: a claim is a named pipe, not a
// file in a directory, so the tests share the machine's pipe namespace. Each
// test names an application of its own, which is what keeps them apart.
func isolate(t testing.TB) { t.Helper() }

// The address must be a pipe and must not move between calls: every copy of the
// application computes it on its own and has to arrive at the same one.
func TestTheClaimAddressIsAStablePipe(t *testing.T) {
	address, err := claimAddress("dev.test.pipe")
	if err != nil {
		t.Fatal(err)
	}
	if len(address) <= len(pipePrefix) || address[:len(pipePrefix)] != pipePrefix {
		t.Fatalf("the claim address %q is not a named pipe", address)
	}
	if again, err := claimAddress("dev.test.pipe"); err != nil || again != address {
		t.Fatalf("the claim address is not stable: %q then %q (%v)", address, again, err)
	}
	if other, _ := claimAddress("dev.test.other"); other == address {
		t.Fatalf("two applications share the claim address %q", address)
	}
}

func TestForegroundHandoffGrantsOnlyTheConnectedPrimary(t *testing.T) {
	const childPID = "VIVA_TEST_PRIMARY_PID"
	const idPrefix = "dev.test.foreground."
	if parent := os.Getenv(childPID); parent != "" {
		var grants []uint32
		grantForeground = func(pid uint32) { grants = append(grants, pid) }
		for _, allow := range []bool{false, true} {
			if claim, primary, err := Claim(idPrefix+parent, nil, allow, nil); err != nil || primary || claim != nil {
				t.Fatalf("secondary claim: primary=%v err=%v", primary, err)
			}
		}
		if len(grants) != 1 || strconv.Itoa(int(grants[0])) != parent {
			t.Fatalf("granted %v; want only the server process %s", grants, parent)
		}
		return
	}
	pid := strconv.Itoa(os.Getpid())
	delivered := make(chan struct{}, 2)
	claim, primary, err := Claim(idPrefix+pid, nil, false, func([]string) { delivered <- struct{}{} })
	if err != nil || !primary {
		t.Fatalf("primary claim: primary=%v err=%v", primary, err)
	}
	defer claim.Close()
	cmd := exec.Command(os.Args[0], "-test.run=^TestForegroundHandoffGrantsOnlyTheConnectedPrimary$")
	cmd.Env = append(os.Environ(), childPID+"="+pid)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("secondary: %v\n%s", err, out)
	}
	if len(delivered) != 2 {
		t.Fatalf("received %d launches, want two", len(delivered))
	}
}
