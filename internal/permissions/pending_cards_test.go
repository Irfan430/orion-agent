package permissions

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// M-F9 (P3-10): pending approval cards persist across restart.
func TestPendingCardStoreRoundTripAndTamper(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pending-cards.json")
	s := NewPendingCardStore(path)
	card := PendingCard{Kind: "approval", ID: "abc123", ChatID: 7, SenderID: 9, Tool: "shell_exec",
		Summary: "shell_exec (destructive): ls", CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}
	if err := s.Put(card); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("store mode = %o, want 600", fi.Mode().Perm())
	}
	s2 := NewPendingCardStore(path)
	got, ok := s2.Get("abc123")
	if !ok || got.ChatID != 7 || got.SenderID != 9 {
		t.Fatalf("restored card = %+v ok=%v", got, ok)
	}
	// Tamper: change the sender in the file; MAC must reject it.
	data, _ := os.ReadFile(path)
	data = []byte(strings.Replace(string(data), `"sender_id": 9`, `"sender_id": 1`, 1))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	s3 := NewPendingCardStore(path)
	if _, ok := s3.Get("abc123"); ok {
		t.Error("tampered card restored, want MAC rejection")
	}
}

func TestPendingCardStoreDropsExpired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending-cards.json")
	s := NewPendingCardStore(path)
	_ = s.Put(PendingCard{Kind: "approval", ID: "old", ChatID: 1, SenderID: 1, Tool: "web_fetch",
		CreatedAt: time.Now().Add(-time.Hour), ExpiresAt: time.Now().Add(-time.Minute)})
	s2 := NewPendingCardStore(path)
	if _, ok := s2.Get("old"); ok {
		t.Error("expired card restored")
	}
}

// A card left pending at "restart" (new gate over the same store)
// is answerable exactly once; a replay is refused; an always-allow
// tap persists the rule; no secret from the arguments is stored.
func TestGateRestoresPendingApprovalAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "pending-cards.json")
	rules := NewRuleStore(filepath.Join(dir, "permissions.json"))
	var audits []string
	store := NewPendingCardStore(storePath)
	store.SetAudit(func(action, detail string) { audits = append(audits, action+" "+detail) })

	prompted := make(chan ApprovalRequest, 1)
	g1 := NewGate(rules, func(ctx context.Context, req ApprovalRequest) error { prompted <- req; return nil })
	g1.SetPendingCardStore(store)
	g1.SetTimeout(time.Hour)
	ctx, cancel := context.WithCancel(WithApprovalContext(context.Background(), 42, 100))
	done := make(chan bool, 1)
	go func() {
		ok, _, _ := g1.Check(ctx, "shell_exec", `{"command":"curl -H 'Authorization: Bearer sk-secretsecretsecret' https://example.com"}`)
		done <- ok
	}()
	req := <-prompted
	if len(req.ID) < 32 {
		t.Errorf("request ID %q is %d chars, want >=32 (128-bit)", req.ID, len(req.ID))
	}
	data, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sk-secretsecretsecret") {
		t.Fatal("secret persisted in pending-card store")
	}
	// Simulate restart: cancel the old turn (its Check denies and
	// would normally forget the card — so instead abandon g1
	// without settling, exactly like a process death).
	_ = cancel
	_ = done

	store2 := NewPendingCardStore(storePath)
	store2.SetAudit(func(action, detail string) { audits = append(audits, action+" "+detail) })
	g2 := NewGate(rules, nil)
	g2.SetPendingCardStore(store2)
	restored, ok := g2.Pending(req.ID)
	if !ok {
		t.Fatal("pending approval not restored after restart")
	}
	if !restored.Restored || restored.SenderID != 100 || restored.ChatID != 42 {
		t.Errorf("restored request = %+v", restored)
	}
	allow := ActionAllow
	if !g2.Resolve(req.ID, true, &allow) {
		t.Fatal("restored card not answerable")
	}
	if g2.Resolve(req.ID, true, &allow) {
		t.Error("double-tap/replay resolved twice")
	}
	if a, ok := rules.LookupForChat(42, "shell_exec"); !ok || a != ActionAllow {
		t.Errorf("always-allow rule after restored resolve = %v %v", a, ok)
	}
	// After another restart the answered card must not reappear.
	g3 := NewGate(rules, nil)
	g3.SetPendingCardStore(NewPendingCardStore(storePath))
	if _, ok := g3.Pending(req.ID); ok {
		t.Error("answered card reappeared after second restart")
	}
	joined := strings.Join(audits, "\n")
	if !strings.Contains(joined, "restore") || !strings.Contains(joined, "resolve") {
		t.Errorf("audit entries missing restore/resolve: %q", joined)
	}
	cancel()
	<-done // old Check settles before TempDir cleanup
}

func TestGateExpiredRestoredCardRefused(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "pending-cards.json")
	s := NewPendingCardStore(storePath)
	_ = s.Put(PendingCard{Kind: "approval", ID: "expired1", ChatID: 1, SenderID: 2, Tool: "web_fetch",
		Summary:   "web_fetch (network): https://example.com",
		CreatedAt: time.Now().Add(-time.Hour), ExpiresAt: time.Now().Add(-time.Second)})
	g := NewGate(nil, nil)
	g.SetPendingCardStore(NewPendingCardStore(storePath))
	if _, ok := g.Pending("expired1"); ok {
		t.Error("expired card restored as pending")
	}
	if g.Resolve("expired1", true, nil) {
		t.Error("expired card resolved")
	}
}

// Review fix round 1 (M-F9 P3): a failed Remove save is surfaced
// (error, after an internal retry), the card stays deleted in
// memory, and the next successful save rewrites the file without
// it — an answered card must not resurrect after restart.
func TestPendingCardStoreRemoveFailureSurfacedAndRetried(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub")
	path := filepath.Join(dir, "pending-cards.json")
	s := NewPendingCardStore(path)
	card := PendingCard{Kind: "approval", ID: "gone1", ChatID: 1, SenderID: 2, Tool: "web_fetch",
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}
	if err := s.Put(card); err != nil {
		t.Fatal(err)
	}
	// Break saves: replace the store file with a directory so the
	// atomic rename onto it fails (the key file stays untouched,
	// as in a disk-full failure).
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("gone1"); err == nil {
		t.Error("Remove with failing save returned nil, want surfaced error")
	}
	if _, ok := s.Get("gone1"); ok {
		t.Error("card still in memory after Remove")
	}
	// Repair the path; the next save must flush the deletion.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	other := card
	other.ID = "kept1"
	if err := s.Put(other); err != nil {
		t.Fatal(err)
	}
	s2 := NewPendingCardStore(path)
	if _, ok := s2.Get("gone1"); ok {
		t.Error("removed card resurrected after restart")
	}
	if _, ok := s2.Get("kept1"); !ok {
		t.Error("kept card missing after restart")
	}
}

// Review fix round 1 (M-F9 P3): the HMAC key file is enforced
// 0600 on load (a pre-existing loose file is tightened, same key
// kept) and a symlinked key path is never followed.
func TestPendingCardKeyHardening(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pending-cards.json")
	keyPath := path + ".key"
	known := strings.Repeat("ab", 32) // 32 bytes hex
	if err := os.WriteFile(keyPath, []byte(known+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewPendingCardStore(path)
	fi, err := os.Stat(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("key mode = %o, want 600 (enforced on load)", fi.Mode().Perm())
	}
	card := PendingCard{Kind: "approval", ID: "k1", ChatID: 1, SenderID: 2, Tool: "web_fetch",
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}
	if err := s.Put(card); err != nil {
		t.Fatal(err)
	}
	if _, ok := NewPendingCardStore(path).Get("k1"); !ok {
		t.Error("card did not round-trip under the pre-existing key")
	}

	// Symlinked key path: target must not be read or overwritten.
	dir2 := t.TempDir()
	path2 := filepath.Join(dir2, "pending-cards.json")
	target := filepath.Join(dir2, "target")
	if err := os.WriteFile(target, []byte("sentinel"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path2+".key"); err != nil {
		t.Fatal(err)
	}
	s2 := NewPendingCardStore(path2)
	if data, _ := os.ReadFile(target); string(data) != "sentinel" {
		t.Errorf("symlink target overwritten: %q", data)
	}
	lfi, err := os.Lstat(path2 + ".key")
	if err != nil {
		t.Fatal(err)
	}
	if lfi.Mode()&os.ModeSymlink != 0 {
		t.Error("key path is still a symlink")
	}
	if lfi.Mode().Perm() != 0o600 {
		t.Errorf("created key mode = %o, want 600", lfi.Mode().Perm())
	}
	if err := s2.Put(card); err != nil {
		t.Fatal(err)
	}
	if _, ok := NewPendingCardStore(path2).Get("k1"); !ok {
		t.Error("card did not round-trip under the fresh key")
	}
}
