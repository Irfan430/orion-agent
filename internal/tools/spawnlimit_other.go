//go:build !linux

package tools

// Non-Linux stub for the F-21 spawn task limit: prlimit and
// /proc do not exist (macOS included), so the resource leg is
// permanently degraded there — warn+continue per Atlas, stated
// plainly in SECURITY.md/README, never a blanket claim. This
// file must not widen the pre-existing darwin breakage in
// internal/sandbox (clone flags).

func resolvePrlimitPath() (string, error) {
	return "", errSpawnLimitUnsupported
}

func countSpawnBaseline() (int, error) {
	return 0, errSpawnLimitUnsupported
}

func readHardNprocLimit() (int, error) {
	return 0, errSpawnLimitUnsupported
}
