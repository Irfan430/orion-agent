package selfheal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDetectSupervisor(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"bare shell", map[string]string{}, false},
		{"systemd invocation uncorroborated", map[string]string{"INVOCATION_ID": "abc123"}, false},
		{"explicit marker", map[string]string{"ORION_SUPERVISED": "1"}, true},
		{"explicit marker true", map[string]string{"ORION_SUPERVISED": "true"}, true},
		{"explicit unsupervised overrides systemd", map[string]string{"ORION_SUPERVISED": "0", "INVOCATION_ID": "abc"}, false},
		{"explicit unsupervised false", map[string]string{"ORION_SUPERVISED": "false", "INVOCATION_ID": "abc"}, false},
		{"garbage marker, uncorroborated invocation", map[string]string{"ORION_SUPERVISED": "maybe", "INVOCATION_ID": "abc"}, false},
		{"garbage marker alone", map[string]string{"ORION_SUPERVISED": "maybe"}, false},
	}
	for _, c := range cases {
		got, reason := DetectSupervisor(envMap(c.env))
		if got != c.want {
			t.Errorf("%s: DetectSupervisor=%v (%s), want %v", c.name, got, reason, c.want)
		}
		if reason == "" {
			t.Errorf("%s: empty reason", c.name)
		}
	}
}

func TestRestartDecision(t *testing.T) {
	cases := []struct {
		name       string
		supervised bool
		env        map[string]string
		exe        string
		want       RestartAction
	}{
		{"supervised exits 42", true, nil, "/home/x/.orion/bin/oriond", ActionExit42},
		{"unsupervised re-execs", false, nil, "/home/x/.orion/bin/oriond", ActionReexec},
		{"opt-out exits 42", false, map[string]string{"ORION_NO_SELF_REEXEC": "1"}, "/bin/oriond", ActionExit42},
		{"test binary never re-execs", false, nil, "/tmp/oriond.test", ActionExit42},
		{"unknown exe exits 42", false, nil, "", ActionExit42},
	}
	for _, c := range cases {
		got, reason := DecideRestart(c.supervised, envMap(c.env), c.exe)
		if got != c.want {
			t.Errorf("%s: got %v (%s), want %v", c.name, got, reason, c.want)
		}
	}
}

func TestDiscoverProxyEnvFillsMissingOnlyAndNeverReturnsValues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "proxy.env")
	// Values are fake placeholders, never real credentials.
	content := "# comment\nexport HTTPS_PROXY='http://user:fake-pass@proxy.invalid:8080'\nHTTP_PROXY=http://proxy.invalid:8080\nNO_PROXY=127.0.0.1,localhost\nEVIL_KEY=should-not-apply\nhttps_proxy=http://lower.invalid:3128\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"HTTP_PROXY": "http://already.invalid:1"}
	applied, err := DiscoverProxyEnv(path, envMap(env), func(k, v string) { env[k] = v })
	if err != nil {
		t.Fatal(err)
	}
	if env["HTTPS_PROXY"] != "http://user:fake-pass@proxy.invalid:8080" {
		t.Errorf("HTTPS_PROXY not applied (quotes stripped): %q", env["HTTPS_PROXY"])
	}
	if env["HTTP_PROXY"] != "http://already.invalid:1" {
		t.Errorf("existing HTTP_PROXY overwritten: %q", env["HTTP_PROXY"])
	}
	if _, ok := env["EVIL_KEY"]; ok {
		t.Error("non-proxy key applied")
	}
	joined := strings.Join(applied, ",")
	if strings.Contains(joined, "fake-pass") || strings.Contains(joined, "proxy.invalid") {
		t.Errorf("applied list leaks values: %q", joined)
	}
	// https_proxy is NOT applied: the file's HTTPS_PROXY already
	// filled the pair (first spelling in the file wins; Go prefers
	// the uppercase name anyway).
	for _, k := range []string{"HTTPS_PROXY", "NO_PROXY"} {
		if !strings.Contains(joined, k) {
			t.Errorf("applied %q missing %s", joined, k)
		}
	}
}

func TestDiscoverProxyEnvMissingFileIsNoop(t *testing.T) {
	applied, err := DiscoverProxyEnv(filepath.Join(t.TempDir(), "nope.env"), envMap(nil), func(k, v string) {
		t.Errorf("setenv called for missing file: %s", k)
	})
	if err != nil || len(applied) != 0 {
		t.Errorf("applied=%v err=%v, want noop", applied, err)
	}
}

func TestCrashLoopBackoffAndNotifyRateLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selfheal-state.json")
	base := time.Unix(1_800_000_000, 0)
	var last StartDecision
	for i := 0; i < 6; i++ {
		d, err := RecordStart(path, base.Add(time.Duration(i)*30*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		last = d
		if d.Notify {
			if err := MarkNotified(path, base.Add(time.Duration(i)*30*time.Second)); err != nil {
				t.Fatal(err)
			}
		}
		if i < 2 && d.Delay != 0 {
			t.Errorf("start %d: delay %s, want 0 for first starts", i+1, d.Delay)
		}
	}
	if last.Streak != 6 {
		t.Errorf("streak=%d want 6", last.Streak)
	}
	if last.Delay != 60*time.Second {
		t.Errorf("delay=%s want capped 60s", last.Delay)
	}
	// Notify fires at most once per hour: exactly one of the rapid
	// starts above may have notified (streak>=4 threshold), and a
	// further rapid start inside the hour must not re-notify.
	d, err := RecordStart(path, base.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if d.Notify {
		t.Error("notify re-fired inside rate-limit hour")
	}
	// A start long after the previous one resets the streak.
	d, err = RecordStart(path, base.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if d.Streak != 1 || d.Delay != 0 {
		t.Errorf("after quiet period streak=%d delay=%s, want 1/0", d.Streak, d.Delay)
	}
}

func TestCrashLoopNotifyFiresOnceAtThreshold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selfheal-state.json")
	base := time.Unix(1_800_000_000, 0)
	notifies := 0
	for i := 0; i < 8; i++ {
		d, err := RecordStart(path, base.Add(time.Duration(i)*20*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		if d.Notify {
			notifies++
			if err := MarkNotified(path, base.Add(time.Duration(i)*20*time.Second)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if notifies != 1 {
		t.Errorf("notifies=%d want exactly 1", notifies)
	}
}

func TestMarkHealthyResetsStreak(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selfheal-state.json")
	base := time.Unix(1_800_000_000, 0)
	for i := 0; i < 5; i++ {
		if _, err := RecordStart(path, base.Add(time.Duration(i)*10*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if err := MarkHealthy(path, base.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	d, err := RecordStart(path, base.Add(11*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if d.Streak != 1 || d.Delay != 0 {
		t.Errorf("after healthy mark streak=%d delay=%s, want 1/0", d.Streak, d.Delay)
	}
}

func TestStallDecisionEscalation(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	start := now.Add(-time.Hour)
	th := DefaultStallThresholds()
	// Healthy: nothing.
	if a := DecideStall(PollSnapshot{Healthy: true, LastCompletedAt: now}, start, now, th); a != (StallAction{}) {
		t.Errorf("healthy action=%+v want none", a)
	}
	// 3m stall, rebuild long ago: rebuild only.
	a := DecideStall(PollSnapshot{LastCompletedAt: now.Add(-3 * time.Minute), LastRebuildAt: now.Add(-10 * time.Minute)}, start, now, th)
	if !a.Rebuild || a.Notify || a.Restart {
		t.Errorf("3m stall action=%+v want rebuild only", a)
	}
	// 3m stall but rebuilt 30s ago: give rebuild time to work.
	a = DecideStall(PollSnapshot{LastCompletedAt: now.Add(-3 * time.Minute), LastRebuildAt: now.Add(-30 * time.Second)}, start, now, th)
	if a.Rebuild {
		t.Errorf("recent rebuild action=%+v want no rebuild", a)
	}
	// 7m stall: notify (+rebuild if due).
	a = DecideStall(PollSnapshot{LastCompletedAt: now.Add(-7 * time.Minute), LastRebuildAt: now.Add(-10 * time.Minute)}, start, now, th)
	if !a.Notify || a.Restart {
		t.Errorf("7m stall action=%+v want notify, no restart", a)
	}
	// 16m stall: restart (last resort).
	a = DecideStall(PollSnapshot{LastCompletedAt: now.Add(-16 * time.Minute), LastRebuildAt: now.Add(-10 * time.Minute)}, start, now, th)
	if !a.Restart {
		t.Errorf("16m stall action=%+v want restart", a)
	}
	// Never completed a poll: stall age measured from daemon start.
	a = DecideStall(PollSnapshot{}, now.Add(-16*time.Minute), now, th)
	if !a.Restart {
		t.Errorf("never-polled 16m action=%+v want restart", a)
	}
}

func TestCheckOffsetState(t *testing.T) {
	dir := t.TempDir()
	if err := CheckOffsetState(filepath.Join(dir, "telegram-offset")); err != nil {
		t.Errorf("missing offset file should be ok (first start): %v", err)
	}
	good := filepath.Join(dir, "good")
	_ = os.WriteFile(good, []byte("12345\n12346\n"), 0o600)
	if err := CheckOffsetState(good); err != nil {
		t.Errorf("valid offset rejected: %v", err)
	}
	for name, content := range map[string]string{"empty": "", "garbage": "abc\n", "negative": "-5\n", "ahead-behind": "100\n50\n"} {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, []byte(content), 0o600)
		if err := CheckOffsetState(p); err == nil {
			t.Errorf("%s offset %q accepted, want error", name, content)
		}
	}
}

// Fix round 1 (P2-1): INVOCATION_ID alone is not proof of a
// supervisor — it leaks into descendant shells and systemd-run
// transient units, neither of which restarts the daemon. It must
// be corroborated by cgroup/parent evidence; uncorroborated means
// unsupervised (re-exec is safe even under a real supervisor,
// exit-42 with nobody listening strands the daemon).
func TestDetectSupervisorCorroboration(t *testing.T) {
	inv := map[string]string{"INVOCATION_ID": "abc123"}
	cases := []struct {
		name string
		env  map[string]string
		ev   SupervisorEvidence
		want bool
	}{
		{"service cgroup corroborates", inv, SupervisorEvidence{Cgroup: "0::/user.slice/user-1000.slice/user@1000.service/app.slice/orion.service"}, true},
		{"parent systemd corroborates", inv, SupervisorEvidence{ParentComm: "systemd"}, true},
		{"parent init corroborates", inv, SupervisorEvidence{ParentComm: "init"}, true},
		{"uncorroborated invocation id", inv, SupervisorEvidence{ParentComm: "bash", Cgroup: "0::/user.slice/user-1000.slice/session-3.scope"}, false},
		{"descendant of daemon", inv, SupervisorEvidence{ParentComm: "bash", AncestorIsSelf: true, Cgroup: "0::/user.slice/orion.service"}, false},
		{"systemd-run transient service", inv, SupervisorEvidence{ParentComm: "systemd", Cgroup: "0::/user.slice/user@1000.service/app.slice/run-u123.service"}, false},
		{"systemd-run transient scope", inv, SupervisorEvidence{ParentComm: "systemd", Cgroup: "0::/user.slice/run-p456.scope"}, false},
		{"explicit marker wins over bad evidence", map[string]string{"ORION_SUPERVISED": "1", "INVOCATION_ID": "x"}, SupervisorEvidence{AncestorIsSelf: true}, true},
		{"explicit zero wins over good evidence", map[string]string{"ORION_SUPERVISED": "0", "INVOCATION_ID": "x"}, SupervisorEvidence{ParentComm: "systemd", Cgroup: "0::/orion.service"}, false},
		{"no invocation id, service cgroup alone", map[string]string{}, SupervisorEvidence{Cgroup: "0::/orion.service"}, false},
	}
	for _, c := range cases {
		got, reason := DetectSupervisorEvidence(envMap(c.env), c.ev)
		if got != c.want {
			t.Errorf("%s: got %v (%s), want %v", c.name, got, reason, c.want)
		}
		if reason == "" {
			t.Errorf("%s: empty reason", c.name)
		}
	}
}

// Fix round 1 (P1-2): a boot getMe failure must never strand an
// unsupervised daemon. Supervised exits for the supervisor;
// unsupervised re-execs (fresh proxy discovery) or, when re-exec
// is opted out / impossible, retries in place. Test binaries exit
// so in-process tests cannot loop forever.
func TestBootFailureDecision(t *testing.T) {
	cases := []struct {
		name       string
		supervised bool
		env        map[string]string
		exe        string
		want       BootFailureAction
	}{
		{"supervised exits", true, nil, "/bin/oriond", BootExit},
		{"unsupervised re-execs", false, nil, "/bin/oriond", BootReexec},
		{"opt-out retries in place", false, map[string]string{"ORION_NO_SELF_REEXEC": "1"}, "/bin/oriond", BootRetryInPlace},
		{"unknown exe retries in place", false, nil, "", BootRetryInPlace},
		{"test binary exits", false, nil, "/tmp/oriond.test", BootExit},
	}
	for _, c := range cases {
		got, reason := DecideBootFailure(c.supervised, envMap(c.env), c.exe)
		if got != c.want {
			t.Errorf("%s: got %v (%s), want %v", c.name, got, reason, c.want)
		}
	}
}

// Fix round 1 (P3): an explicit environment proxy in either case
// beats the file's other-case spelling — Go's ProxyFromEnvironment
// prefers the uppercase name, so applying file HTTPS_PROXY over
// env https_proxy would silently override the operator.
func TestDiscoverProxyEnvCrossCaseEnvWins(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "proxy.env")
	content := "HTTPS_PROXY=http://file.invalid:8080\nhttp_proxy=http://file.invalid:3128\nNO_PROXY=localhost\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"https_proxy": "http://env.invalid:1", "HTTP_PROXY": "http://env.invalid:2"}
	applied, err := DiscoverProxyEnv(path, envMap(env), func(k, v string) { env[k] = v })
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := env["HTTPS_PROXY"]; ok {
		t.Errorf("file HTTPS_PROXY applied over env https_proxy: %q", env["HTTPS_PROXY"])
	}
	if _, ok := env["http_proxy"]; ok {
		t.Errorf("file http_proxy applied over env HTTP_PROXY: %q", env["http_proxy"])
	}
	if env["NO_PROXY"] != "localhost" {
		t.Errorf("unrelated NO_PROXY not applied: %q (applied %v)", env["NO_PROXY"], applied)
	}
}

// Fix round 1 (P2-3): the getMe boot loop period is ~2m budget +
// backoff, so starts ~150s apart are a real crash loop and must
// engage delay + notify. The old 120s window never saw them.
func TestCrashLoopGetMePeriodEngages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selfheal-state.json")
	base := time.Unix(1_800_000_000, 0)
	var last StartDecision
	notified := false
	for i := 0; i < 5; i++ {
		d, err := RecordStart(path, base.Add(time.Duration(i)*150*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		last = d
		if d.Notify {
			notified = true
			_ = MarkNotified(path, base.Add(time.Duration(i)*150*time.Second))
		}
	}
	if last.Streak != 5 {
		t.Errorf("streak=%d want 5 for 150s-apart boot loop", last.Streak)
	}
	if last.Delay == 0 {
		t.Error("delay=0, want backoff engaged for getMe-period loop")
	}
	if !notified {
		t.Error("notify never fired for getMe-period loop")
	}
}

// Fix round 1 (P2-3): a clean operator /restart must not count
// toward the crash streak, however rapid — the next boot starts
// fresh, and the marker is consumed (a following rapid boot
// counts again).
func TestCleanRestartResetsStreak(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selfheal-state.json")
	base := time.Unix(1_800_000_000, 0)
	for i := 0; i < 4; i++ {
		if _, err := RecordStart(path, base.Add(time.Duration(i)*30*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if err := MarkCleanRestart(path, base.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	d, err := RecordStart(path, base.Add(2*time.Minute+10*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if d.Streak != 1 || d.Delay != 0 {
		t.Errorf("after clean restart streak=%d delay=%s, want 1/0", d.Streak, d.Delay)
	}
	d, err = RecordStart(path, base.Add(2*time.Minute+40*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if d.Streak != 2 {
		t.Errorf("marker not consumed: streak=%d want 2", d.Streak)
	}
}

// Fix round 1 (P3): the stall-notify hourly cap must survive a
// restart (persisted), not reset with the process.
func TestStallNotifyPersistedHourlyCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selfheal-state.json")
	base := time.Unix(1_800_000_000, 0)
	ok, err := ClaimStallNotify(path, base)
	if err != nil || !ok {
		t.Fatalf("first claim ok=%v err=%v, want true/nil", ok, err)
	}
	// Simulated restart: fresh call, same state file, inside hour.
	ok, err = ClaimStallNotify(path, base.Add(30*time.Minute))
	if err != nil || ok {
		t.Errorf("claim inside hour ok=%v err=%v, want false/nil", ok, err)
	}
	ok, err = ClaimStallNotify(path, base.Add(61*time.Minute))
	if err != nil || !ok {
		t.Errorf("claim after hour ok=%v err=%v, want true/nil", ok, err)
	}
}
