package guard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/pii/guard/coreml"
	"github.com/yetone/magpie/internal/pii/guard/levelzero"
)

// Concurrent Finds on an NPU model serialize safely over its command queue
// and return identical spans to sequential Finds.
func TestNPUFindsAtOnce(t *testing.T) {
	src := dir(t)
	if _, ok, _ := levelzero.Probe(); !ok {
		t.Skip("no Intel NPU here")
	}
	m, err := Load(src)
	if err != nil {
		t.Fatal(err)
	}
	if m.npu == nil {
		t.Fatalf("NPU didn't open: %v", m.NPUErr)
	}
	texts := make([]string, 6)
	for i := range texts {
		var b strings.Builder
		for k := range 4 + 3*i {
			fmt.Fprintf(&b, "第%d位联系人：张三，电话 138%08d，邮箱 user%d@example.com。\n", k, (i+1)*k*7919, k)
		}
		texts[i] = b.String()
	}
	alone := make([][]Span, len(texts))
	for i, s := range texts {
		alone[i] = m.Find(s)
	}
	at := make([][]Span, len(texts))
	var wg sync.WaitGroup
	for i, s := range texts {
		wg.Go(func() { at[i] = m.Find(s) })
	}
	wg.Wait()
	for i := range texts {
		if len(alone[i]) == 0 || !reflect.DeepEqual(at[i], alone[i]) {
			t.Fatalf("text %d: at once %d spans, alone %d", i, len(at[i]), len(alone[i]))
		}
	}
}

// A failed NPU read falls back to bert.go and is reported by Backend until
// a subsequent read succeeds.
func TestFailedNPUReadIsSaid(t *testing.T) {
	src := dir(t)
	if _, ok, _ := levelzero.Probe(); !ok {
		t.Skip("no Intel NPU here")
	}
	m, err := Load(src)
	if err != nil {
		t.Fatal(err)
	}
	if m.npu == nil {
		t.Fatalf("NPU didn't open: %v", m.NPUErr)
	}
	ids := make([]int, 40)
	for i := range ids {
		ids[i] = 5
	}
	ids[0], ids[len(ids)-1] = 0, 2
	m.logits(ids, 1)
	if via, _, err := m.Backend(); via != "Level Zero" || err != nil {
		t.Fatalf("after a good read: %q %v", via, err)
	}
	t.Cleanup(func() { npuRead = npuLogits })
	npuRead = func(*levelzero.Model, *net, []int) ([]float32, error) { return nil, errors.New("device lost") }
	if lg := m.logits(ids, 1); len(lg) != len(ids)*len(labels) {
		t.Fatalf("bert.go read %d logits", len(lg))
	}
	if via, d, err := m.Backend(); via != "" || d != "CPU" || err == nil || err.Error() != "device lost" {
		t.Fatalf("after a failed read: %q %q %v", via, d, err)
	}
	npuRead = npuLogits
	m.logits(ids, 1)
	if via, _, err := m.Backend(); via != "Level Zero" || err != nil {
		t.Fatalf("after NPU read again: %q %v", via, err)
	}
}

func TestBackendNPU(t *testing.T) {
	if !coreml.Available {
		if via, d, err := (&Model{}).Backend(); via != "" || d != "CPU" || err != nil {
			t.Fatalf("no NPU on machine: %q %q %v", via, d, err)
		}
		made := errors.New("NPU compile failed")
		if via, d, err := (&Model{hasNPU: true, NPUErr: made}).Backend(); via != "" || d != "CPU" || err != made {
			t.Fatalf("failed NPU init: %q %q %v", via, d, err)
		}
	}
	m := &Model{npu: &levelzero.Model{Device: "Intel(R) AI Boost"}, hasNPU: true}
	if via, d, err := m.Backend(); via != "Level Zero" || d != "Intel(R) AI Boost" || err != nil {
		t.Fatalf("with NPU: %q %q %v", via, d, err)
	}
	e := "NPU execute failed (0x70000001)"
	m.npuFail.Store(&e)
	if via, d, err := m.Backend(); via != "" || d != "CPU" || err == nil || err.Error() != e {
		t.Fatalf("after failed NPU read: %q %q %v", via, d, err)
	}
	m.npuFail.Store(nil)
	if via, d, err := m.Backend(); via != "Level Zero" || d != "Intel(R) AI Boost" || err != nil {
		t.Fatalf("after good NPU read: %q %q %v", via, d, err)
	}
}

// Opening a cached native NPU blob while the garbage collector scavenges free
// spans — and scavenging again after Open returns — leaves the graph intact:
// Open keeps the blob buffer live across pfnGraphInitialize, after which the
// NPU driver owns its own device copies of the weights.
func TestNPUOpenUnderGC(t *testing.T) {
	src := dir(t)
	if _, ok, _ := levelzero.Probe(); !ok {
		t.Skip("no Intel NPU here")
	}
	base, err := Load(src)
	if err != nil {
		t.Fatal(err)
	}
	if base.npu == nil {
		t.Fatalf("NPU didn't open: %v", base.NPUErr)
	}
	defer base.Close()
	text := "联系人：张三，电话 13800138000，邮箱 zhangsan@example.com。"
	want := base.Find(text)
	// After Close the CPU reads the text. Its int8 scores can differ from the NPU float16 scores.
	wantCPU := (&Model{tok: base.tok, net: base.net}).Find(text)
	if len(want) == 0 {
		t.Fatal("expected PII spans")
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				runtime.GC()
				debug.FreeOSMemory()
			}
		}
	})
	defer func() {
		close(stop)
		wg.Wait()
	}()

	for i := range 6 {
		m, err := Load(src)
		if err != nil {
			t.Fatalf("iter %d Load: %v", i, err)
		}
		if m.npu == nil {
			t.Fatalf("iter %d NPU didn't open: %v", i, m.NPUErr)
		}
		runtime.GC()
		debug.FreeOSMemory()
		churn := make([]byte, 64<<20)
		for j := 0; j < len(churn); j += 4096 {
			churn[j] = byte(i + j)
		}
		runtime.KeepAlive(churn)
		if got := m.Find(text); !reflect.DeepEqual(got, want) {
			t.Fatalf("iter %d Find = %v, want %v", i, got, want)
		}
		m.Close()
		if got := m.Find(text); !reflect.DeepEqual(got, wantCPU) {
			t.Fatalf("iter %d Find after Close = %v, want %v", i, got, wantCPU)
		}
	}
}

func TestNPUHashCoversWeights(t *testing.T) {
	mk := func() *net {
		q := qmat{w: []int8{1, -2, 3, 4}, scale: []float32{0.5, 0.25}, zp: []int32{0, 1}, sum: []int32{-1, 7}, n: 2, k: 2}
		return &net{
			labels:  3,
			layers:  [12]layer{{qkv: q, attnOut: q, up: q, down: q, ln1w: []float32{1, 1}}},
			cls:     qmat{w: []int8{5, 6}, scale: []float32{0.1}, zp: []int32{0}, n: 1, k: 2},
			clsBias: []float32{0.2},
		}
	}
	info := levelzero.Info{DeviceID: 0x7d1d, DriverVersion: 4297, CompilerMajor: 7, CompilerMinor: 6}
	base := npuHash(info, mk())

	nt1 := mk()
	nt1.layers[0].qkv.w[0] = 2 // same sum if paired, or single weight byte changed
	if got := npuHash(info, nt1); got == base {
		t.Fatalf("changing a layer weight byte kept hash %q", got)
	}

	nt2 := mk()
	nt2.layers[0].up.w[0]++
	nt2.layers[0].up.w[1]-- // sum stays identical, weight bytes differ
	if got := npuHash(info, nt2); got == base {
		t.Fatalf("changing weights with equal column sum kept hash %q", got)
	}

	info2 := info
	info2.DriverVersion++
	if got := npuHash(info2, mk()); got == base {
		t.Fatalf("changing driver version kept hash %q", got)
	}
}

// An NPU whose labels for npuProbe differ from bert.go's is not used: the
// graph is compiled by whatever driver the computer has, and was checked
// against the CPU on one machine alone (#7059). A token the CPU barely
// tells apart may go either way.
func TestNPUThatDisagreesIsNotUsed(t *testing.T) {
	k := len(labels)
	row := func(top, second int, a, b float32) []float32 {
		r := make([]float32, k)
		for i := range r {
			r[i] = -8
		}
		r[top], r[second] = a, b
		return r
	}
	cpu := slices.Concat(row(0, 1, 6, -2), row(3, 4, 5, 0), row(5, 6, 1, 0.9))
	if err := labelsAgree(slices.Clone(cpu), cpu, k); err != nil {
		t.Fatalf("the CPU's own scores: %v", err)
	}
	near := slices.Concat(row(0, 1, 6, -2), row(3, 4, 5, 0), row(6, 5, 1, 0.9))
	if err := labelsAgree(near, cpu, k); err != nil {
		t.Fatalf("a token the CPU can't tell apart went the other way: %v", err)
	}
	off := slices.Concat(row(0, 1, 6, -2), row(4, 3, 5, 0), row(5, 6, 1, 0.9))
	if err := labelsAgree(off, cpu, k); err == nil || !strings.Contains(err.Error(), "token 1") {
		t.Fatalf("a token the CPU is sure of, labelled otherwise: %v", err)
	}
	if err := labelsAgree(cpu[:k], cpu, k); err == nil {
		t.Fatal("fewer scores passed")
	}
}

// Load drops an NPU that fails the check, and says why (with the model's
// files, MAGPIE_GUARD_DIR).
func TestNPUCheckReadsTheProbe(t *testing.T) {
	d := dir(t)
	t.Cleanup(func() { npuRead, openNPU = npuLogits, openLevelZero })
	openNPU = func(string, *net) (*levelzero.Model, bool, error) { return &levelzero.Model{}, true, nil }
	var read []int
	npuRead = func(_ *levelzero.Model, nt *net, ids []int) ([]float32, error) {
		read = ids
		return nt.logits(ids, 1), nil
	}
	m, err := Load(d)
	if err != nil {
		t.Fatal(err)
	}
	if m.ml != nil {
		t.Skip("CoreML serves this computer, so the NPU is never opened")
	}
	if m.npu == nil || m.NPUErr != nil {
		t.Fatalf("an NPU that gives the CPU's own scores was dropped: %v", m.NPUErr)
	}
	if len(read) < npuMin {
		t.Fatalf("the probe is %d tokens, under npuMin %d: the NPU would never read it", len(read), npuMin)
	}
	// every token's top label moved one along: the check fails, Load
	// reads on the CPU and says why
	npuRead = func(_ *levelzero.Model, nt *net, ids []int) ([]float32, error) {
		got := nt.logits(ids, 1)
		k := nt.labels
		for i := 0; i+k <= len(got); i += k {
			r := got[i : i+k]
			r[(argmax(r)+1)%k] += 100
		}
		return got, nil
	}
	if m, err = Load(d); err != nil {
		t.Fatal(err)
	}
	if m.npu != nil || m.NPUErr == nil || !strings.Contains(m.NPUErr.Error(), "labels a check other") {
		t.Fatalf("an NPU that labels otherwise was kept: npu %v, %v", m.npu != nil, m.NPUErr)
	}
	npuRead = func(*levelzero.Model, *net, []int) ([]float32, error) { return nil, errors.New("device lost") }
	if m, err = Load(d); err != nil {
		t.Fatal(err)
	}
	if m.npu != nil || m.NPUErr == nil || m.NPUErr.Error() != "device lost" {
		t.Fatalf("a failed read: npu %v, %v", m.npu != nil, m.NPUErr)
	}
}

// A driver that crashed magpie (#9335) isn't used again: the same device
// and version read on the CPU, another version is tried (and compileNPU,
// which sweeps every other file out of npu/, takes the note away with the
// old blob).
func TestNPUCrashedDriverNotUsedAgain(t *testing.T) {
	d := t.TempDir()
	crashedOn := levelzero.Info{DeviceID: 0x7d1d, DriverVersion: 1101}
	if npuCrashedBefore(d, crashedOn) {
		t.Fatal("no note, yet crashed before")
	}
	npuDir := filepath.Join(d, "npu")
	if err := os.MkdirAll(npuDir, 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(npuDir, npuCrashed)
	if err := os.WriteFile(note, []byte(npuDriverKey(crashedOn)), 0o644); err != nil {
		t.Fatal(err)
	}
	if !npuCrashedBefore(d, crashedOn) {
		t.Error("the driver that crashed is used again")
	}
	updated := crashedOn
	updated.DriverVersion++
	if npuCrashedBefore(d, updated) {
		t.Error("an updated driver is refused")
	}
	other := crashedOn
	other.DeviceID++
	if npuCrashedBefore(d, other) {
		t.Error("another device is refused")
	}

	// a note that can't be read is taken as this driver's: it costs speed,
	// a crash costs the app
	if err := os.Remove(note); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(note, 0o755); err != nil {
		t.Fatal(err)
	}
	if !npuCrashedBefore(d, updated) {
		t.Error("an unreadable note is taken as no crash")
	}
}
