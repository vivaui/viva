//go:build windows

package instance

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"golang.org/x/sys/windows"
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
	claim, primary, err := Claim(idPrefix+pid, nil, false, func(Launch) { delivered <- struct{}{} })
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

func TestSendRejectsMismatchedPipeServerOwner(t *testing.T) {
	id := "dev.test.owner.mismatch." + strconv.Itoa(os.Getpid())
	delivered := make(chan []string, 2)
	claim, primary, err := Claim(id, nil, false, func(launch Launch) { delivered <- launch.Args })
	if err != nil || !primary {
		t.Fatalf("primary claim: primary=%v err=%v", primary, err)
	}
	defer claim.Close()

	foreignSID, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		t.Fatalf("CreateWellKnownSid: %v", err)
	}

	origProcessUserSID := processUserSID
	origGrantForeground := grantForeground
	t.Cleanup(func() {
		processUserSID = origProcessUserSID
		grantForeground = origGrantForeground
	})

	granted := 0
	grantForeground = func(uint32) { granted++ }
	processUserSID = func(uint32) (*windows.SID, error) { return foreignSID, nil }

	for _, allow := range []bool{false, true} {
		second, secondPrimary, sendErr := Claim(id, []string{"secret"}, allow, func(Launch) {
			t.Error("secondary process must not become primary on owner mismatch")
		})
		if second != nil {
			second.Close()
		}
		if sendErr == nil || secondPrimary {
			t.Fatalf("allow=%v: expected owner mismatch error, got primary=%v err=%v", allow, secondPrimary, sendErr)
		}
		if errors.Is(sendErr, errNobody) {
			t.Fatalf("allow=%v: owner mismatch error must not wrap errNobody: %v", allow, sendErr)
		}
	}
	if granted != 0 {
		t.Fatalf("grantForeground called %d times, want 0", granted)
	}
	if len(delivered) != 0 {
		t.Fatalf("delivered %d launches on mismatch, want 0", len(delivered))
	}

	// Restore real lookup and confirm the server still handles valid same-user launches.
	processUserSID = origProcessUserSID
	if second, secondPrimary, err := Claim(id, []string{"ok"}, false, nil); err != nil || secondPrimary || second != nil {
		t.Fatalf("valid follow-up claim: primary=%v err=%v", secondPrimary, err)
	}
	if len(delivered) != 1 {
		t.Fatalf("received %d valid launches, want 1", len(delivered))
	}
}

func TestSendRejectsPipeServerLookupFailure(t *testing.T) {
	id := "dev.test.owner.lookup." + strconv.Itoa(os.Getpid())
	delivered := make(chan []string, 1)
	claim, primary, err := Claim(id, nil, false, func(launch Launch) { delivered <- launch.Args })
	if err != nil || !primary {
		t.Fatalf("primary claim: primary=%v err=%v", primary, err)
	}
	defer claim.Close()

	origPipeServerPID := pipeServerPID
	origProcessUserSID := processUserSID
	origGrantForeground := grantForeground
	t.Cleanup(func() {
		pipeServerPID = origPipeServerPID
		processUserSID = origProcessUserSID
		grantForeground = origGrantForeground
	})

	granted := 0
	grantForeground = func(uint32) { granted++ }

	cases := []struct {
		name  string
		setup func()
	}{
		{
			name: "pid lookup error",
			setup: func() {
				pipeServerPID = func(windows.Handle) (uint32, error) { return 0, errors.New("lookup failed") }
				processUserSID = origProcessUserSID
			},
		},
		{
			name: "zero pid",
			setup: func() {
				pipeServerPID = func(windows.Handle) (uint32, error) { return 0, nil }
				processUserSID = origProcessUserSID
			},
		},
		{
			name: "invalid sentinel pid",
			setup: func() {
				pipeServerPID = func(windows.Handle) (uint32, error) { return ^uint32(0), nil }
				processUserSID = origProcessUserSID
			},
		},
		{
			name: "token lookup error",
			setup: func() {
				pipeServerPID = origPipeServerPID
				processUserSID = func(uint32) (*windows.SID, error) { return nil, windows.ERROR_ACCESS_DENIED }
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup()
			second, secondPrimary, sendErr := Claim(id, []string{"blocked"}, true, func(Launch) {
				t.Error("secondary process must not become primary on lookup failure")
			})
			if second != nil {
				second.Close()
			}
			if sendErr == nil || secondPrimary {
				t.Fatalf("expected lookup failure error, got primary=%v err=%v", secondPrimary, sendErr)
			}
			if errors.Is(sendErr, errNobody) {
				t.Fatalf("lookup failure must not wrap errNobody: %v", sendErr)
			}
		})
	}
	if granted != 0 {
		t.Fatalf("grantForeground called %d times, want 0", granted)
	}
	if len(delivered) != 0 {
		t.Fatalf("delivered %d launches on lookup failure, want 0", len(delivered))
	}
}

func TestLaunchReportsWhetherTheRequesterIsElevated(t *testing.T) {
	id := "dev.test.peer.elevation." + strconv.Itoa(os.Getpid())
	delivered := make(chan Launch, 2)
	claim, primary, err := Claim(id, nil, false, func(launch Launch) { delivered <- launch })
	if err != nil || !primary {
		t.Fatalf("primary claim: primary=%v err=%v", primary, err)
	}
	defer claim.Close()

	selfElevated, err := processElevated(uint32(os.Getpid()))
	if err != nil {
		t.Fatalf("current process elevation: %v", err)
	}
	if second, secondPrimary, err := Claim(id, []string{"hello"}, false, nil); err != nil || secondPrimary || second != nil {
		t.Fatalf("secondary claim: primary=%v err=%v", secondPrimary, err)
	}
	launch := <-delivered
	if len(launch.Args) != 1 || launch.Args[0] != "hello" || launch.Elevated != selfElevated {
		t.Fatalf("launch = %+v, want args [hello] and elevated=%v", launch, selfElevated)
	}

	original := pipeClientPID
	pipeClientPID = func(windows.Handle) (uint32, error) { return 0, errors.New("lookup failed") }
	t.Cleanup(func() { pipeClientPID = original })
	if second, secondPrimary, err := Claim(id, []string{"unidentified"}, false, nil); err != nil || secondPrimary || second != nil {
		t.Fatalf("secondary claim with failed lookup: primary=%v err=%v", secondPrimary, err)
	}
	if launch := <-delivered; launch.Elevated || len(launch.Args) != 1 || launch.Args[0] != "unidentified" {
		t.Fatalf("unidentified requester = %+v, want not elevated", launch)
	}
}

func TestVerifyPipeServerRunsWhenAllowForegroundIsFalse(t *testing.T) {
	id := "dev.test.owner.verify." + strconv.Itoa(os.Getpid())
	delivered := make(chan []string, 1)
	claim, primary, err := Claim(id, nil, false, func(launch Launch) { delivered <- launch.Args })
	if err != nil || !primary {
		t.Fatalf("primary claim: primary=%v err=%v", primary, err)
	}
	defer claim.Close()

	origPipeServerPID := pipeServerPID
	origProcessUserSID := processUserSID
	origGrantForeground := grantForeground
	t.Cleanup(func() {
		pipeServerPID = origPipeServerPID
		processUserSID = origProcessUserSID
		grantForeground = origGrantForeground
	})

	pidCalls := 0
	sidCalls := 0
	granted := 0
	pipeServerPID = func(h windows.Handle) (uint32, error) {
		pidCalls++
		return origPipeServerPID(h)
	}
	processUserSID = func(pid uint32) (*windows.SID, error) {
		sidCalls++
		return origProcessUserSID(pid)
	}
	grantForeground = func(uint32) { granted++ }

	if second, secondPrimary, err := Claim(id, []string{"ok"}, false, nil); err != nil || secondPrimary || second != nil {
		t.Fatalf("secondary claim: primary=%v err=%v", secondPrimary, err)
	}
	if pidCalls != 1 || sidCalls != 1 {
		t.Fatalf("verification calls: pidCalls=%d sidCalls=%d, want 1 and 1", pidCalls, sidCalls)
	}
	if granted != 0 {
		t.Fatalf("grantForeground called %d times when allowForeground=false, want 0", granted)
	}
	if len(delivered) != 1 {
		t.Fatalf("received %d launches, want 1", len(delivered))
	}
}
