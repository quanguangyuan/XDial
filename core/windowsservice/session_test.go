package windowsservice

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
)

type fakeLease struct {
	id        int
	withdrawn bool
	fail      bool
	mu        sync.Mutex
}

func (l *fakeLease) Withdraw(context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.withdrawn = true
	if l.fail {
		return errors.New("withdraw failed")
	}
	return nil
}

func (l *fakeLease) done() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.withdrawn
}

type fakeIngress struct {
	probeErr     error
	installErr   error
	noLease      bool
	abortErr     error
	prepareErr   error
	commitErr    error
	installs     int
	prepares     int
	commits      int
	aborts       int
	nextID       int
	preparedWith IngressLease
	oldWithdrawn bool
	block        chan struct{}
	started      chan struct{}
}

func (f *fakeIngress) Scope() string               { return "test" }
func (f *fakeIngress) Probe(context.Context) error { return f.probeErr }
func (f *fakeIngress) Install(ctx context.Context, _ IngressRequest) (IngressLease, error) {
	f.installs++
	if f.started != nil {
		select {
		case <-f.started:
		default:
			close(f.started)
		}
	}
	if f.block != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-f.block:
		}
	}
	if f.installErr != nil || f.noLease {
		return nil, f.installErr
	}
	f.nextID++
	return &fakeLease{id: f.nextID}, nil
}
func (f *fakeIngress) PrepareSwitch(_ context.Context, current IngressLease, _ IngressRequest) (IngressCandidate, error) {
	f.prepares++
	f.preparedWith = current
	if lease, ok := current.(*fakeLease); ok {
		f.oldWithdrawn = lease.done()
	}
	if f.prepareErr != nil {
		return nil, f.prepareErr
	}
	return &struct{}{}, nil
}
func (f *fakeIngress) CommitSwitch(context.Context, IngressCandidate) (IngressLease, error) {
	f.commits++
	if f.commitErr != nil {
		return nil, f.commitErr
	}
	f.nextID++
	return &fakeLease{id: f.nextID}, nil
}
func (f *fakeIngress) AbortSwitch(IngressCandidate) error { f.aborts++; return f.abortErr }

type scriptedUnderlay struct {
	mu     sync.Mutex
	values []string
	err    error
}

func (s *scriptedUnderlay) read() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return "", s.err
	}
	if len(s.values) == 0 {
		return "", nil
	}
	value := s.values[0]
	if len(s.values) > 1 {
		s.values = s.values[1:]
	}
	return value, nil
}

type manualClock struct {
	mu  sync.Mutex
	now int64
}

func (c *manualClock) Now() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

type manualTimer struct {
	stop func() bool
}

func (t manualTimer) Stop() bool { return t.stop() }

type manualSched struct {
	mu    sync.Mutex
	fn    func()
	delay time.Duration
	stops int
}

func (m *manualSched) After(delay time.Duration, fn func()) Timer {
	m.mu.Lock()
	m.fn = fn
	m.delay = delay
	m.mu.Unlock()
	return manualTimer{stop: func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.stops++
		m.fn = nil
		return true
	}}
}

func (m *manualSched) fire() {
	m.mu.Lock()
	fn := m.fn
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

type harness struct {
	session *Session
	ingress *fakeIngress
	net     *scriptedUnderlay
	clock   *manualClock
	sched   *manualSched
}

func newHarness(t *testing.T, probeErr error) *harness {
	t.Helper()
	h := &harness{
		ingress: &fakeIngress{probeErr: probeErr},
		net:     &scriptedUnderlay{},
		clock:   &manualClock{now: 1_000},
		sched:   &manualSched{},
	}
	session, err := New(Options{
		Ingress: h.ingress, ReadUnderlay: h.net.read, Now: h.clock.Now, After: h.sched.After, UnderlayScope: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	h.session = session
	return h
}

func validProfile(t *testing.T) json.RawMessage {
	t.Helper()
	profile := config.Profile{
		Lines:            []config.Line{{ID: "direct", Name: "Direct", Type: config.LineTypeDirect, Enabled: true}},
		Scenarios:        []config.Scenario{{ID: "one", Name: "One", DefaultLineID: "direct"}},
		ActiveScenarioID: "one",
	}
	raw, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (h *harness) mutation(t *testing.T, profile json.RawMessage) []byte {
	t.Helper()
	raw, err := json.Marshal(Mutation{ExpectedInstance: h.session.instance, ExpectedRevision: h.session.revision, Profile: profile})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (h *harness) call(t *testing.T, op string, payload []byte) Outcome {
	t.Helper()
	return h.session.Handle(context.Background(), op, payload)
}

type snap struct {
	Desired bool   `json:"desired"`
	Phase   string `json:"phase"`
}

func phase(t *testing.T, out Outcome) snap {
	t.Helper()
	var decoded snap
	if err := json.Unmarshal(out.Status.Connection, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestUnavailableIngressDoesNotConnectOrPark(t *testing.T) {
	h := newHarness(t, ErrIngressUnavailable)
	h.net.values = []string{"net-a"}
	out := h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeIngressUnavailable {
		t.Fatalf("code = %s", out.Code)
	}
	if out.Status.Ingress != "unavailable" || out.Status.IngressScope != "test" {
		t.Fatalf("status = %+v", out.Status)
	}
	if (UnavailableIngress{}).Scope() != "none" {
		t.Fatal("production ingress scope")
	}
	if phase(t, out).Desired {
		t.Fatal("missing ingress parked a connection intent")
	}
	if h.ingress.installs != 0 || h.ingress.prepares != 0 {
		t.Fatal("unavailable ingress was asked to install or switch")
	}
}

func TestInvalidProfileDoesNotTouchIngress(t *testing.T) {
	h := newHarness(t, nil)
	before := h.session.revision
	out := h.call(t, "connect", h.mutation(t, []byte("{}")))
	if out.Code != CodeInvalidProfile || h.session.revision != before || h.ingress.installs != 0 {
		t.Fatalf("code=%s rev=%d installs=%d", out.Code, h.session.revision, h.ingress.installs)
	}
	raw, err := json.Marshal(map[string]any{"pid": 1})
	if err != nil {
		t.Fatal(err)
	}
	out = h.call(t, "connect", raw)
	if out.Code != CodeInvalidRequest {
		t.Fatalf("identity claim code = %s", out.Code)
	}
}

func TestRevisionConflictDoesNotConnect(t *testing.T) {
	h := newHarness(t, nil)
	raw := h.mutation(t, validProfile(t))
	var mutation Mutation
	if err := json.Unmarshal(raw, &mutation); err != nil {
		t.Fatal(err)
	}
	mutation.ExpectedRevision = 9
	raw, _ = json.Marshal(mutation)
	out := h.call(t, "connect", raw)
	if out.Code != CodeRevisionConflict || h.ingress.installs != 0 {
		t.Fatalf("code=%s installs=%d", out.Code, h.ingress.installs)
	}
}

func TestWaitingNetworkParksAndDisconnectClearsIntent(t *testing.T) {
	h := newHarness(t, nil)
	out := h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeWaitingNetwork || !phase(t, out).Desired || phase(t, out).Phase != "waiting_network" {
		t.Fatalf("%s %+v", out.Code, phase(t, out))
	}
	if h.ingress.installs != 0 {
		t.Fatal("install ran without an underlay")
	}
	revision := out.Status.Revision
	out = h.call(t, "disconnect", h.mutation(t, nil))
	if out.Code != CodeOK || phase(t, out).Desired || out.Status.Revision != revision+1 {
		t.Fatalf("disconnect %+v", out)
	}
}

func TestConnectSwitchKeepsOldLeaseUntilCommit(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	profile := validProfile(t)
	out := h.call(t, "connect", h.mutation(t, profile))
	if out.Code != CodeOK || phase(t, out).Phase != "connected" || h.ingress.installs != 1 {
		t.Fatalf("connect %s %+v", out.Code, phase(t, out))
	}
	again := h.call(t, "connect", h.mutation(t, profile))
	if again.Code != CodeInvalidState {
		t.Fatalf("second connect = %s", again.Code)
	}
	switched := h.call(t, "switch", h.mutation(t, profile))
	if switched.Code != CodeOK || h.ingress.prepares != 1 || h.ingress.commits != 1 || h.ingress.oldWithdrawn {
		t.Fatalf("switch code=%s prepares=%d commits=%d withdrawn=%v", switched.Code, h.ingress.prepares, h.ingress.commits, h.ingress.oldWithdrawn)
	}
	if first, ok := h.ingress.preparedWith.(*fakeLease); !ok || first.done() {
		t.Fatal("committed lease was withdrawn during preparation")
	}
	disc := h.call(t, "disconnect", h.mutation(t, nil))
	if disc.Code != CodeOK || phase(t, disc).Phase != "disconnected" {
		t.Fatalf("disconnect %+v", disc)
	}
}

func TestSwitchFailureKeepsCommittedLease(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	profile := validProfile(t)
	if out := h.call(t, "connect", h.mutation(t, profile)); out.Code != CodeOK {
		t.Fatal(out.Code)
	}
	revision := h.session.revision
	h.ingress.prepareErr = errors.New("candidate refused")
	out := h.call(t, "switch", h.mutation(t, profile))
	if out.Code != CodeSwitchFailed || h.session.revision != revision || phase(t, out).Phase != "connected" {
		t.Fatalf("failed switch %s rev=%d phase=%s", out.Code, h.session.revision, phase(t, out).Phase)
	}
	h.ingress.prepareErr = nil
	h.ingress.commitErr = errors.New("commit refused")
	out = h.call(t, "switch", h.mutation(t, profile))
	if out.Code != CodeSwitchFailed || h.ingress.aborts == 0 || phase(t, out).Phase != "connected" {
		t.Fatalf("commit failure code=%s aborts=%d", out.Code, h.ingress.aborts)
	}
}

func TestTransientInstallUsesSharedRecoveryBudget(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	h.ingress.installErr = syscall.ECONNREFUSED
	out := h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeWaitingNetwork || phase(t, out).Phase != "backoff" || h.sched.delay == 0 {
		t.Fatalf("retry code=%s phase=%s delay=%s", out.Code, phase(t, out).Phase, h.sched.delay)
	}
	h.ingress.installErr = nil
	h.clock.now = 1_000 + h.sched.delay.Milliseconds() + 1
	h.sched.fire()
	if h.ingress.installs != 2 || phase(t, h.call(t, "status", nil)).Phase != "connected" {
		t.Fatalf("recovery installs=%d", h.ingress.installs)
	}
}

func TestFatalInstallDoesNotRetry(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	h.ingress.installErr = errors.New("configuration rejected")
	out := h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeIngressInstallFailed || phase(t, out).Desired || h.sched.delay != 0 {
		t.Fatalf("fatal %+v delay=%s", out, h.sched.delay)
	}
}

func TestUnderlayChangeDuringInstallIsRetryable(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a", "net-b"}
	out := h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeWaitingNetwork || h.ingress.installs != 1 || h.sched.delay == 0 {
		t.Fatalf("change code=%s installs=%d delay=%s", out.Code, h.ingress.installs, h.sched.delay)
	}
}

func TestCleanupRequiredBlocksNewConnection(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	if out := h.call(t, "connect", h.mutation(t, validProfile(t))); out.Code != CodeOK {
		t.Fatal(out.Code)
	}
	h.session.lease.(*fakeLease).fail = true
	out := h.call(t, "disconnect", h.mutation(t, nil))
	if out.Code != CodeCleanupRequired || !out.Status.CleanupRequired {
		t.Fatalf("cleanup %+v", out)
	}
	installs := h.ingress.installs
	again := h.call(t, "connect", h.mutation(t, validProfile(t)))
	if again.Code != CodeCleanupRequired || h.ingress.installs != installs {
		t.Fatalf("connect during cleanup %s", again.Code)
	}
	h.net.values = []string{"net-b"}
	h.session.NoteNetwork(nil)
	if h.ingress.prepares != 0 {
		t.Fatal("network change tried to replace a lease awaiting cleanup")
	}
	h.session.lease.(*fakeLease).fail = false
	out = h.call(t, "disconnect", h.mutation(t, nil))
	if out.Code != CodeOK || out.Status.CleanupRequired || h.session.lease != nil {
		t.Fatalf("cleanup retry code=%s pending=%v", out.Code, out.Status.CleanupRequired)
	}
	out = h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeOK || h.ingress.installs != installs+1 {
		t.Fatalf("reconnect code=%s installs=%d", out.Code, h.ingress.installs)
	}
}

func TestFailedInstallCleanupCanBeRetried(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	port := &recordingPort{protectErr: errors.New("prepare failed"), closeErr: errors.New("busy")}
	h.session.ingress = NewWFPIngress(port)
	out := h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeCleanupRequired || !out.Status.CleanupRequired || phase(t, out).Desired {
		t.Fatalf("failed rollback code=%s pending=%v state=%+v", out.Code, out.Status.CleanupRequired, phase(t, out))
	}
	port.closeErr = nil
	out = h.call(t, "disconnect", h.mutation(t, nil))
	if out.Code != CodeOK || out.Status.CleanupRequired || h.session.lease != nil {
		t.Fatalf("failed to release partial install: %s", out.Code)
	}
}

func TestMissingLeaseCannotReportConnected(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	h.ingress.noLease = true
	out := h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeIngressInstallFailed || phase(t, out).Desired || phase(t, out).Phase == "connected" {
		t.Fatalf("missing lease code=%s state=%+v", out.Code, phase(t, out))
	}
}

func TestFailedSwitchAbortBlocksAutomaticSwitchUntilCleanup(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	profile := validProfile(t)
	first := h.call(t, "connect", h.mutation(t, profile))
	h.ingress.commitErr = errors.New("commit failed")
	h.ingress.abortErr = errors.New("busy")
	out := h.call(t, "switch", h.mutation(t, profile))
	if out.Code != CodeCleanupRequired || !out.Status.CleanupRequired || out.Status.Revision == first.Status.Revision {
		t.Fatalf("failed abort code=%s pending=%v revision=%d", out.Code, out.Status.CleanupRequired, out.Status.Revision)
	}
	h.net.values = []string{"net-b"}
	h.session.NoteNetwork(nil)
	if h.ingress.prepares != 1 || h.ingress.aborts != 1 {
		t.Fatal("network change retried switch before cleanup")
	}
	out = h.call(t, "disconnect", h.mutation(t, nil))
	if out.Code != CodeCleanupRequired || !out.Status.CleanupRequired || h.session.lease != nil {
		t.Fatal("failed candidate release was lost after the old lease closed")
	}
	h.ingress.abortErr = nil
	out = h.call(t, "disconnect", h.mutation(t, nil))
	if out.Code != CodeOK || out.Status.CleanupRequired || h.ingress.aborts != 3 || h.session.pendingAbort != nil {
		t.Fatalf("cleanup code=%s aborts=%d", out.Code, h.ingress.aborts)
	}
}

func TestFailedWFPSwitchRetainsPendingGeneration(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	port := &recordingPort{}
	ingress := NewWFPIngress(port)
	h.session.ingress = ingress
	profile := validProfile(t)
	h.call(t, "connect", h.mutation(t, profile))
	port.protectErr, port.closeErr = errors.New("prepare failed"), errors.New("busy")
	out := h.call(t, "switch", h.mutation(t, profile))
	if out.Code != CodeCleanupRequired || len(ingress.pending) != 1 {
		t.Fatal("failed switch lost pending generation")
	}
	out = h.call(t, "disconnect", h.mutation(t, nil))
	if out.Code != CodeCleanupRequired || !out.Status.CleanupRequired || len(ingress.pending) != 1 {
		t.Fatal("failed retry cleared cleanup prematurely")
	}
	port.closeErr = nil
	out = h.call(t, "disconnect", h.mutation(t, nil))
	if out.Code != CodeOK || out.Status.CleanupRequired || len(ingress.pending) != 0 || h.session.lease != nil {
		t.Fatal("cleanup did not release both generations")
	}
}

func TestUnrecoverableSwitchDoesNotReportWithdrawnLeaseAsConnected(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	profile := validProfile(t)
	first := h.call(t, "connect", h.mutation(t, profile))
	h.ingress.commitErr = ErrIngressCleanup
	out := h.call(t, "switch", h.mutation(t, profile))
	if out.Code != CodeSwitchFailed || out.Status.Revision == first.Status.Revision || phase(t, out).Desired || phase(t, out).Phase == "connected" || h.session.lease != nil {
		t.Fatalf("withdrawn lease code=%s state=%+v", out.Code, phase(t, out))
	}
}

func TestMaintenanceAndObserverFailures(t *testing.T) {
	h := newHarness(t, nil)
	h.session.maintenance = func() (func(), error) { return nil, errors.New("upgrade in progress") }
	out := h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeMaintenanceRequired || h.ingress.installs != 0 {
		t.Fatalf("maintenance %s", out.Code)
	}
	h.session.maintenance = nil
	h.session.NoteNetwork(errors.New("subscription ended"))
	out = h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeNetworkObserverFailed || !out.Status.NetworkObserverFailed {
		t.Fatalf("observer %s", out.Code)
	}
}

func TestCancelledInstallDoesNotCommit(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	h.ingress.block = make(chan struct{})
	h.ingress.started = make(chan struct{})
	done := make(chan Outcome, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		done <- h.session.Handle(ctx, "connect", h.mutation(t, validProfile(t)))
	}()
	<-h.ingress.started
	cancel()
	out := <-done
	if out.Code != CodeCancelled || phase(t, h.call(t, "status", nil)).Phase == "connected" {
		t.Fatalf("cancel %s", out.Code)
	}
}

func TestRestartDoesNotRestoreIntent(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{""}
	if out := h.call(t, "connect", h.mutation(t, validProfile(t))); out.Code != CodeWaitingNetwork {
		t.Fatal(out.Code)
	}
	first := h.session.instance
	h.session.Close()
	next, err := New(Options{Ingress: h.ingress, ReadUnderlay: h.net.read, Now: h.clock.Now, After: h.sched.After})
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if next.instance == first || next.profile != nil || next.lease != nil {
		t.Fatal("restart restored connection intent")
	}
}

func TestStatusRejectsPayloadAndUnknownOperation(t *testing.T) {
	h := newHarness(t, ErrIngressUnavailable)
	if out := h.call(t, "status", []byte("{}")); out.Code != CodeInvalidRequest {
		t.Fatal(out.Code)
	}
	if out := h.call(t, "shell", h.mutation(t, nil)); out.Code != CodeUnknownOperation {
		t.Fatal(out.Code)
	}
	if out := h.call(t, "status", nil); out.Code != CodeOK || out.Status.Instance == "" {
		t.Fatal(out.Code)
	}
}

func TestNetworkChangeKeepsCommittedLeaseUntilSwitch(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	profile := validProfile(t)
	if out := h.call(t, "connect", h.mutation(t, profile)); out.Code != CodeOK {
		t.Fatal(out.Code)
	}
	old, ok := h.session.lease.(*fakeLease)
	if !ok {
		t.Fatal("missing lease")
	}
	h.net.values = []string{"net-b"}
	h.session.NoteNetwork(nil)
	if old.done() || h.ingress.prepares != 1 || h.ingress.commits != 1 || h.ingress.oldWithdrawn {
		t.Fatalf("withdrawn=%v prepares=%d commits=%d during=%v", old.done(), h.ingress.prepares, h.ingress.commits, h.ingress.oldWithdrawn)
	}
	if h.session.underlay != "net-b" || h.session.lease == old {
		t.Fatal("switch did not commit the replacement lease")
	}
}

func TestNetworkChangeFailureKeepsOldLease(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	if out := h.call(t, "connect", h.mutation(t, validProfile(t))); out.Code != CodeOK {
		t.Fatal(out.Code)
	}
	old := h.session.lease.(*fakeLease)
	revision := h.session.revision
	h.ingress.prepareErr = errors.New("candidate refused")
	h.net.values = []string{"net-b"}
	h.session.NoteNetwork(nil)
	if old.done() || h.session.lease != old || h.session.revision != revision || h.session.underlay != "net-a" {
		t.Fatalf("old lease not preserved withdrawn=%v rev=%d underlay=%s", old.done(), h.session.revision, h.session.underlay)
	}
}

func TestEmptyUnderlayWithdrawsCommittedLease(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	if out := h.call(t, "connect", h.mutation(t, validProfile(t))); out.Code != CodeOK {
		t.Fatal(out.Code)
	}
	h.net.values = []string{""}
	h.session.NoteNetwork(nil)
	if h.session.lease != nil || phase(t, h.call(t, "status", nil)).Phase == "connected" {
		t.Fatal("empty underlay kept a committed lease")
	}
}

type watchedLease struct {
	fakeLease
	ended chan struct{}
}

func (l *watchedLease) Done() <-chan struct{} { return l.ended }

type watchedIngress struct {
	*fakeIngress
	first, next *watchedLease
}

func (w *watchedIngress) Install(context.Context, IngressRequest) (IngressLease, error) {
	return w.first, nil
}
func (w *watchedIngress) CommitSwitch(context.Context, IngressCandidate) (IngressLease, error) {
	close(w.first.ended)
	return w.next, nil
}
func TestClosedLeaseCannotCommit(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	first := &watchedLease{ended: make(chan struct{})}
	close(first.ended)
	h.session.ingress = &watchedIngress{fakeIngress: h.ingress, first: first}
	out := h.call(t, "connect", h.mutation(t, validProfile(t)))
	if out.Code != CodeIngressInstallFailed || !first.done() || phase(t, out).Desired {
		t.Fatal("closed transport committed or leaked")
	}
}
func TestPeerCloseDuringSwitchCannotStopReplacement(t *testing.T) {
	h := newHarness(t, nil)
	h.net.values = []string{"net-a"}
	first := &watchedLease{ended: make(chan struct{})}
	next := &watchedLease{ended: make(chan struct{})}
	h.session.ingress = &watchedIngress{fakeIngress: h.ingress, first: first, next: next}
	profile := validProfile(t)
	if out := h.call(t, "connect", h.mutation(t, profile)); out.Code != CodeOK {
		t.Fatal(out.Code)
	}
	swapped := h.call(t, "switch", h.mutation(t, profile))
	if swapped.Code != CodeOK || next.done() || phase(t, swapped).Phase != "connected" {
		t.Fatal("replacement did not commit")
	}
	close(next.ended)
	deadline := time.After(2 * time.Second)
	for {
		out := h.call(t, "status", nil)
		if phase(t, out).Phase == "failed" {
			if out.Status.Revision != swapped.Status.Revision+1 || !next.done() || phase(t, out).Desired {
				t.Fatal("unexpected close state")
			}
			return
		}
		select {
		case <-deadline:
			t.Fatal("replacement was not observed")
		case <-time.After(time.Millisecond):
		}
	}
}
