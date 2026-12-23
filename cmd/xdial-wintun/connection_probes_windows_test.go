package main

import (
	"context"
	"crypto/rand"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Exercise separate process address spaces and the real named Windows objects
// without opening an adapter, requesting elevation or sending network traffic.
func TestProbeWorkerProcess(t *testing.T) {
	const keyEnv = "XDIAL_TEST_PROBE_KEY"
	if key := os.Getenv(keyEnv); key != "" {
		channel, err := openProbeChannel(key, false)
		if err != nil {
			t.Fatal(err)
		}
		defer channel.close()
		ctx, cancel := context.WithCancel(context.Background())
		wait := channel.serve(ctx, probeFixture(), fakeProber{t})
		var end [1]byte
		_, _ = os.Stdin.Read(end[:])
		cancel()
		wait()
		return
	}
	key := systemSignalID(rand.Text(), "synthetic")
	channel, err := openProbeChannel(key, true)
	if err != nil {
		t.Fatal(err)
	}
	defer channel.close()
	if other, e := openProbeChannel(key, true); e == nil {
		other.close()
		t.Fatal("reused live channel")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProbeWorkerProcess$")
	cmd.Env = append(os.Environ(), keyEnv+"="+key)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	stop, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stop.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	}()
	for _, flags := range []uint32{probeAddress | probeLatency, probeLatency} {
		for _, slot := range channel.slots {
			if err := slot.send(probeRequest{1, flags}); err != nil {
				t.Fatal(err)
			}
		}
		for _, slot := range channel.slots {
			for {
				if res, ok := slot.receive(); ok {
					want := probeReply{ms: 45}
					if flags&probeAddress != 0 {
						want.ipv4 = [4]byte{203, 0, 113, 42}
					}
					if res != want {
						t.Fatal(res, want)
					}
					break
				}
				if ctx.Err() != nil {
					t.Fatal(ctx.Err())
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
	}
}
