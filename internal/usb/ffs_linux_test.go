package usb

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"ewdb/internal/wire"
)

type fakeFFS struct {
	t          *testing.T
	e          *ffsEndpoint
	mu         sync.Mutex
	reconnects int
	opens      []uint64
	hosts      []int
	onReconn   func()
}

func newFakeFFS(t *testing.T) *fakeFFS {
	f := &fakeFFS{t: t}
	f.e = newFFSEndpoint("/nonexistent", -1, devNull(t))
	f.e.open = func(gen uint64) (*transport, error) {
		dev, host := seqpacket(t)
		f.mu.Lock()
		f.opens = append(f.opens, gen)
		f.hosts = append(f.hosts, host)
		f.mu.Unlock()
		tr := newFFSTransport(dev, dev, f.e.devnull)
		tr.gen = gen
		return tr, nil
	}
	f.e.reconnect = func(ctx context.Context) bool {
		f.mu.Lock()
		f.reconnects++
		hook := f.onReconn
		f.mu.Unlock()
		if hook != nil {
			hook()
		}
		return true
	}
	t.Cleanup(func() {
		if f.e.last != nil {
			f.e.last.Close()
		}
		for _, h := range f.hosts {
			unix.Close(h)
		}
	})
	return f
}

func (f *fakeFFS) send(typ byte) {
	ev := make([]byte, eventSize)
	ev[8] = typ
	f.e.event(ev)
}

func (f *fakeFFS) counts() (int, []uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reconnects, append([]uint64(nil), f.opens...)
}

func (f *fakeFFS) next(ctx context.Context) *transport {
	f.t.Helper()
	type result struct {
		tr  *transport
		err error
	}
	rc := make(chan result, 1)
	go func() {
		tr, err := f.e.Next(ctx)
		if err != nil {
			rc <- result{nil, err}
			return
		}
		rc <- result{tr.(*transport), nil}
	}()
	select {
	case r := <-rc:
		if r.err != nil {
			f.t.Fatalf("Next: %v", r.err)
		}
		return r.tr
	case <-time.After(3 * reconnectWait):
		f.t.Fatal("Next did not return")
	}
	return nil
}

func TestFFSDisableEnableOpensNewGenerationWithoutReconnect(t *testing.T) {
	f := newFakeFFS(t)
	f.send(evBind)
	f.send(evEnable)
	t1 := f.next(context.Background())
	if t1.gen != 1 {
		t.Fatalf("first transport gen %d", t1.gen)
	}
	f.send(evDisable)
	if !t1.isClosed() {
		t.Fatal("DISABLE did not fail the transport")
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		f.send(evEnable)
	}()
	t2 := f.next(context.Background())
	reconnects, opens := f.counts()
	if t2.gen != 2 || reconnects != 0 || len(opens) != 2 {
		t.Fatalf("gen %d, reconnects %d, opens %v", t2.gen, reconnects, opens)
	}
}

func TestFFSSameGenerationExitReconnectsOnce(t *testing.T) {
	f := newFakeFFS(t)
	f.onReconn = func() {
		f.send(evDisable)
		f.send(evEnable)
	}
	f.send(evEnable)
	t1 := f.next(context.Background())
	t1.Close()
	t2 := f.next(context.Background())
	reconnects, opens := f.counts()
	if reconnects != 1 || t2.gen != 2 || len(opens) != 2 {
		t.Fatalf("reconnects %d, gen %d, opens %v", reconnects, t2.gen, opens)
	}
}

func TestFFSSuspendResumeChangesNothing(t *testing.T) {
	f := newFakeFFS(t)
	f.send(evEnable)
	tr := f.next(context.Background())
	f.send(evSuspend)
	f.send(evResume)
	if tr.isClosed() {
		t.Fatal("SUSPEND or RESUME failed the transport")
	}
	if err := tr.Write(wire.Message{Command: wire.OKAY, Arg0: 1, Arg1: 2}); err != nil {
		t.Fatalf("Write after RESUME: %v", err)
	}
	f.mu.Lock()
	host := f.hosts[0]
	f.mu.Unlock()
	buf := make([]byte, chunk)
	if n, err := unix.Read(host, buf); err != nil || n != headerLen {
		t.Fatalf("host read %d, %v", n, err)
	}
	reconnects, opens := f.counts()
	if reconnects != 0 || len(opens) != 1 {
		t.Fatalf("reconnects %d, opens %v", reconnects, opens)
	}
}

func TestFFSNextReturnsWhenContextEnds(t *testing.T) {
	f := newFakeFFS(t)
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() {
		_, err := f.e.Next(ctx)
		errc <- err
	}()
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	cancel()
	select {
	case err := <-errc:
		if err != context.Canceled {
			t.Fatalf("Next = %v", err)
		}
		if d := time.Since(start); d > 100*time.Millisecond {
			t.Fatalf("Next took %v after cancel", d)
		}
	case <-time.After(time.Second):
		t.Fatal("Next ignored ctx")
	}
}

func TestSoftConnectRetriesConnectAfterContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var writes []string
	connectFails := 1
	write := func(v string) error {
		writes = append(writes, v)
		if v == "disconnect" {
			cancel()
			return nil
		}
		if connectFails > 0 {
			connectFails--
			return unix.EBUSY
		}
		return nil
	}
	if !cycleSoftConnect(ctx, "", write) {
		t.Fatal("cycleSoftConnect reported no reconnect")
	}
	want := []string{"disconnect", "connect", "connect"}
	if len(writes) != len(want) || writes[0] != want[0] || writes[1] != want[1] || writes[2] != want[2] {
		t.Fatalf("writes %v, want %v", writes, want)
	}
}

func TestSoftConnectStopsWhenUDCUnboundAndReportsFailure(t *testing.T) {
	udcFile := t.TempDir() + "/UDC"
	if err := os.WriteFile(udcFile, []byte("\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var connects int
	write := func(v string) error {
		if v == "connect" {
			connects++
			return unix.ENODEV
		}
		return nil
	}
	if cycleSoftConnect(context.Background(), udcFile, write) {
		t.Fatal("cycleSoftConnect reported success without a connect")
	}
	if connects != 1 {
		t.Fatalf("connect attempts %d, want 1", connects)
	}
}

func (f *fakeFFS) host(i int) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hosts[i]
}

func waitClosed(tr *transport, d time.Duration) bool {
	select {
	case <-tr.done:
		return true
	case <-time.After(d):
		return false
	}
}

func TestFFSSilentHostAfterResetReconnectsOnce(t *testing.T) {
	f := newFakeFFS(t)
	f.e.helloWait = 200 * time.Millisecond
	f.onReconn = func() {
		f.send(evDisable)
		f.send(evEnable)
	}
	f.send(evEnable)
	t1 := f.next(context.Background())
	sendRecord(t, f.host(0), encode(t, wire.Message{Command: wire.CNXN, Arg0: wire.Version, Arg1: wire.MaxPayload}))
	readWithin(t, t1)
	f.send(evEnable)
	t2 := f.next(context.Background())
	if reconnects, _ := f.counts(); reconnects != 0 || t2.gen != 2 {
		t.Fatalf("after reset: reconnects %d, gen %d", reconnects, t2.gen)
	}
	if !waitClosed(t2, 2*time.Second) {
		t.Fatal("transport kept waiting for a host that never spoke")
	}
	if _, err := t2.Read(); err != errNoHello {
		t.Fatalf("Read = %v, want %v", err, errNoHello)
	}
	t3 := f.next(context.Background())
	if reconnects, _ := f.counts(); reconnects != 1 || t3.gen != 3 {
		t.Fatalf("after silence: reconnects %d, gen %d", reconnects, t3.gen)
	}
	if waitClosed(t3, 4*f.e.helloWait) {
		t.Fatal("transport after a reconnect gave up on the host too")
	}
}

func TestFFSFirstTransportSilentHostReconnectsOncePerRun(t *testing.T) {
	f := newFakeFFS(t)
	f.e.firstHelloWait = 100 * time.Millisecond
	f.onReconn = func() {
		f.send(evDisable)
		f.send(evEnable)
	}
	f.send(evBind)
	f.send(evEnable)
	t1 := f.next(context.Background())
	if !waitClosed(t1, 2*time.Second) {
		t.Fatal("first transport kept waiting for a configured host that never spoke")
	}
	if _, err := t1.Read(); err != errNoHello {
		t.Fatalf("Read = %v, want %v", err, errNoHello)
	}
	t2 := f.next(context.Background())
	if reconnects, _ := f.counts(); reconnects != 1 || t2.gen != 2 {
		t.Fatalf("after silence: reconnects %d, gen %d", reconnects, t2.gen)
	}
	if waitClosed(t2, 4*f.e.firstHelloWait) {
		t.Fatal("transport after the reconnect gave up on the host too")
	}
	f.send(evDisable)
	f.send(evEnable)
	t3 := f.next(context.Background())
	if waitClosed(t3, 4*f.e.firstHelloWait) {
		t.Fatal("silent host was cycled a second time in one run")
	}
	if reconnects, _ := f.counts(); reconnects != 1 {
		t.Fatalf("reconnects %d, want 1", reconnects)
	}
}

func TestFFSFirstTransportKeepsHostThatSpoke(t *testing.T) {
	f := newFakeFFS(t)
	f.e.firstHelloWait = 100 * time.Millisecond
	f.send(evEnable)
	t1 := f.next(context.Background())
	sendRecord(t, f.host(0), encode(t, wire.Message{Command: wire.CNXN, Arg0: wire.Version, Arg1: wire.MaxPayload}))
	readWithin(t, t1)
	if waitClosed(t1, 4*f.e.firstHelloWait) {
		t.Fatal("first transport gave up on a host that spoke")
	}
}

func TestFFSFirstTransportWaitsWhileSuspended(t *testing.T) {
	f := newFakeFFS(t)
	f.e.firstHelloWait = 100 * time.Millisecond
	f.send(evEnable)
	t1 := f.next(context.Background())
	f.send(evSuspend)
	if waitClosed(t1, 4*f.e.firstHelloWait) {
		t.Fatal("first transport cycled a host that suspended the bus")
	}
	if reconnects, _ := f.counts(); reconnects != 0 {
		t.Fatalf("reconnects %d, want 0", reconnects)
	}
}

func TestFFSFirstTransportAfterHostResetStillGetsRescue(t *testing.T) {
	f := newFakeFFS(t)
	f.e.firstHelloWait = 100 * time.Millisecond
	f.send(evEnable)
	t1 := f.next(context.Background())
	f.send(evDisable)
	f.send(evEnable)
	t2 := f.next(context.Background())
	if t1 == t2 || t2.gen != 2 {
		t.Fatalf("gen %d", t2.gen)
	}
	if !waitClosed(t2, 2*time.Second) {
		t.Fatal("transport after an enumeration reset kept waiting for a silent host")
	}
}

func TestFFSHostThatSpokeEarlierDisablesFirstRescue(t *testing.T) {
	f := newFakeFFS(t)
	f.e.firstHelloWait = 100 * time.Millisecond
	f.e.helloWait = time.Hour
	f.send(evEnable)
	t1 := f.next(context.Background())
	sendRecord(t, f.host(0), encode(t, wire.Message{Command: wire.CNXN, Arg0: wire.Version, Arg1: wire.MaxPayload}))
	readWithin(t, t1)
	f.send(evDisable)
	f.send(evEnable)
	f.next(context.Background())
	f.send(evDisable)
	f.send(evEnable)
	t3 := f.next(context.Background())
	if waitClosed(t3, 4*f.e.firstHelloWait) {
		t.Fatal("first-transport rescue applied after a host had spoken in this run")
	}
}

func TestFFSSuspendPausesStallWatchdog(t *testing.T) {
	f := newFakeFFS(t)
	f.send(evEnable)
	if f.e.paused() {
		t.Fatal("paused before SUSPEND")
	}
	f.send(evSuspend)
	if !f.e.paused() {
		t.Fatal("not paused after SUSPEND")
	}
	f.send(evResume)
	if f.e.paused() {
		t.Fatal("paused after RESUME")
	}
	f.send(evSuspend)
	f.send(evDisable)
	if f.e.paused() {
		t.Fatal("paused after DISABLE")
	}
}

func TestFFSKeepBusOpensAgainWithoutReconnect(t *testing.T) {
	f := newFakeFFS(t)
	f.e.keepBus = true
	f.e.helloWait = 200 * time.Millisecond
	f.send(evEnable)
	t1 := f.next(context.Background())
	sendRecord(t, f.host(0), encode(t, wire.Message{Command: wire.CNXN, Arg0: wire.Version, Arg1: wire.MaxPayload}))
	readWithin(t, t1)
	t1.Close()
	t2 := f.next(context.Background())
	if !waitClosed(t2, 2*time.Second) {
		t.Fatal("transport kept waiting for a host that never spoke")
	}
	if _, err := t2.Read(); err != errNoHello {
		t.Fatalf("Read = %v, want %v", err, errNoHello)
	}
	t3 := f.next(context.Background())
	if waitClosed(t3, 4*f.e.helloWait) {
		t.Fatal("silent host was given up on a second time")
	}
	if reconnects, opens := f.counts(); reconnects != 0 || len(opens) != 3 || opens[2] != 1 {
		t.Fatalf("reconnects %d, opens %v", reconnects, opens)
	}
}

func TestFFSKeepBusFirstSilentHostOpensAgainWithoutReconnect(t *testing.T) {
	f := newFakeFFS(t)
	f.e.keepBus = true
	f.e.firstHelloWait = 50 * time.Millisecond
	f.send(evBind)
	f.send(evEnable)
	t1 := f.next(context.Background())
	if !waitClosed(t1, 2*time.Second) {
		t.Fatal("first transport kept waiting for a configured host that never spoke")
	}
	t2 := f.next(context.Background())
	if waitClosed(t2, 4*f.e.firstHelloWait) {
		t.Fatal("transport after reopening gave up on the host too")
	}
	if reconnects, opens := f.counts(); reconnects != 0 || len(opens) != 2 || t2.gen != 1 {
		t.Fatalf("reconnects %d, gen %d, opens %v", reconnects, t2.gen, opens)
	}
}

func TestFFSReadInterruptedBySleepLeavesNextConnectionAlone(t *testing.T) {
	for _, tc := range []struct {
		name     string
		enableAt int32
	}{
		{"ENABLE seen after the header", 3},
		{"ENABLE seen after the message", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeFFS(t)
			dev, host := seqpacket(t)
			t.Cleanup(func() { unix.Close(dev); unix.Close(host) })
			asleep, thawed := make(chan struct{}), make(chan struct{})
			enable := sync.OnceFunc(func() { f.send(evEnable) })
			var reads atomic.Int32
			f.e.open = func(gen uint64) (*transport, error) {
				fd, err := unix.FcntlInt(uintptr(dev), unix.F_DUPFD_CLOEXEC, 0)
				if err != nil {
					return nil, err
				}
				tr := newFFSTransport(fd, fd, f.e.devnull)
				tr.gen = gen
				tr.read = func(fd int, p []byte) (int, error) {
					i := reads.Add(1)
					if i == 2 {
						close(asleep)
						<-thawed
						return -1, unix.EINTR
					}
					n, err := unix.Read(fd, p)
					if i == tc.enableAt {
						enable()
					}
					return n, err
				}
				return tr, nil
			}
			f.send(evEnable)
			t1 := f.next(context.Background())
			sendRecord(t, host, encode(t, wire.Message{Command: wire.OKAY, Arg0: 1, Arg1: 2}))
			readWithin(t, t1)
			errc := make(chan error, 1)
			go func() {
				_, err := t1.Read()
				errc <- err
			}()
			<-asleep
			raw := encode(t, wire.Message{Command: wire.CNXN, Arg0: wire.Version, Arg1: wire.MaxPayload, Data: []byte("host::features=shell_v2,cmd")})
			sendRecord(t, host, raw[:headerLen])
			sendRecord(t, host, raw[headerLen:])
			close(thawed)
			time.Sleep(20 * time.Millisecond)
			enable()
			if err := <-errc; err != errClosed {
				t.Errorf("Read across the sleep = %v, want %v", err, errClosed)
			}
			m := readWithin(t, f.next(context.Background()))
			if m.Command != wire.CNXN || string(m.Data) != string(raw[headerLen:]) {
				t.Fatalf("first message after the sleep %x %q", m.Command, m.Data)
			}
		})
	}
}

func TestTransferStartedAfterSleepWaitsForTheMonitor(t *testing.T) {
	for _, op := range []string{"read", "write"} {
		t.Run(op, func(t *testing.T) {
			f := newFakeFFS(t)
			var asleep atomic.Int64
			f.send(evEnable)
			t1 := f.next(context.Background())
			t1.timeAsleep = func() time.Duration { return time.Duration(asleep.Load()) }
			t1.asleep.Store(0)
			host := f.host(0)
			sendRecord(t, host, encode(t, wire.Message{Command: wire.OKAY, Arg0: 1, Arg1: 2}))
			readWithin(t, t1)
			asleep.Store(int64(time.Second))
			sendRecord(t, host, encode(t, wire.Message{Command: wire.CNXN, Arg0: wire.Version, Arg1: wire.MaxPayload}))
			errc := make(chan error, 1)
			go func() {
				if op == "write" {
					errc <- t1.Write(wire.Message{Command: wire.OKAY, Arg0: 1, Arg1: 2})
					return
				}
				_, err := t1.Read()
				errc <- err
			}()
			time.Sleep(20 * time.Millisecond)
			f.send(evEnable)
			if err := <-errc; err != errClosed {
				t.Errorf("%s after the sleep = %v, want %v", op, err, errClosed)
			}
			if n, _, err := unix.Recvfrom(host, make([]byte, chunk), unix.MSG_DONTWAIT); n > 0 {
				t.Errorf("the host got %d bytes of the old connection (%v)", n, err)
			}
		})
	}
}

func TestReadGoesOnAfterSleepThatKeptTheConnection(t *testing.T) {
	dev, host := seqpacket(t)
	defer unix.Close(host)
	reads := 0
	tr := newFFSTransport(dev, dev, devNull(t))
	defer tr.Close()
	tr.read = func(fd int, p []byte) (int, error) {
		if reads++; reads == 1 {
			return -1, unix.EINTR
		}
		return unix.Read(fd, p)
	}
	sendRecord(t, host, encode(t, wire.Message{Command: wire.OKAY, Arg0: 1, Arg1: 2}))
	if m := readWithin(t, tr); m.Command != wire.OKAY {
		t.Fatalf("message %x", m.Command)
	}
}

func TestWriteDescriptorsFallsBack(t *testing.T) {
	attempts := []descriptorAttempt{{"a", "", []byte{1}}, {"b", "", []byte{2}}, {"c", "", []byte{3}}}
	for _, tc := range []struct {
		errs    []error
		tried   int
		wantErr string
	}{
		{[]error{nil}, 1, ""},
		{[]error{unix.EINVAL, nil}, 2, ""},
		{[]error{unix.ENOSYS, unix.EINVAL, nil}, 3, ""},
		{[]error{unix.EINVAL, unix.EIO}, 2, "write b: input/output error"},
		{[]error{unix.EINVAL, unix.ENOSYS, unix.EINVAL}, 3, "write c: invalid argument"},
	} {
		var tried []byte
		err := writeFirstAccepted(-1, attempts, func(fd int, p []byte) (int, error) {
			tried = append(tried, p[0])
			return len(p), tc.errs[len(tried)-1]
		})
		if len(tried) != tc.tried {
			t.Errorf("%v: tried %v", tc.errs, tried)
		}
		if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || err.Error() != tc.wantErr) {
			t.Errorf("%v: err %v, want %q", tc.errs, err, tc.wantErr)
		}
	}
}
