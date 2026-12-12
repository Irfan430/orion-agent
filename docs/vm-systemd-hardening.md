# VM systemd hardening (M-G7)

The bot on the VM runs as a systemd **system** unit `orion`
(`/etc/systemd/system/orion.service`, ExecStart = the supervisor loop
`/home/hatch/.orion/run-oriond.sh`, `Environment=HOME=/home/hatch`,
`Restart=always`). Before M-G7 that unit had **no sandboxing
directives at all** and ran as root.

The hardened template is `deploy/systemd/orion-vm.service`. It is
**not** the laptop user unit (`deploy/systemd/orion.service`, the
single shipped unit for `install.sh --systemd`) — see "Why the laptop
unit differs" below. A drift-guard test
(`TestVMUnitHardeningDirectives`, repo root) pins the template to
the proven directive set by **exact active-directive-set equality**
— names, values, occurrence count and order, with whitespace and
boolean spellings normalised — so appended overrides, merged
accumulating directives, and variant spellings of rejected
directives all fail the test (fix round 1; mutation-probed). The
parser joins backslash continuations only for non-comment lines,
as systemd does: a `#`/`;` comment ending in a backslash does not
continue, so an override on the next line is honoured by systemd
and surfaced by the guard (fix round 2; both markers are
regression mutations in the test). Whitespace normalisation is
ASCII-only (space/tab), as systemd's is: a directive padded
with NBSP (`ProtectSystem` + NBSP + `=` + NBSP + `full`, or a
leading NBSP) is ignored by systemd (score 4.0) and must not
parse as the proven directive (fix round 3; both forms are
regression mutations in the test). CR is not general whitespace
either — systemd honours it only at a line boundary, so
`ProtectSystem` + CR + `=full`, `ProtectSystem=` + CR + `full`
and a CR inside the `CapabilityBoundingSet` list (score 3.4)
must not normalise to the proven set; the parser strips a
single trailing CR per physical line (a whole-file CRLF copy
still passes) and trims/splits on space/tab only. Section
names are exact too: `[ Service ]`, `[Service` + tab + `]` and
`[Service` + CR + `]` are refused by systemd and rejected by
the guard (fix round 4; all are regression mutations in the
test).

## Score: before / after

`systemd-analyze security` (systemd 255, this VM, 2026-12-12):

| Unit | Overall exposure |
|---|---|
| Live `orion.service` before M-G7 | **9.6 UNSAFE** |
| `deploy/systemd/orion-vm.service` template | **3.8 OK** |

(3.7 as first shipped; fix round 1 dropped `ProtectProc=invisible`
because it silently breaks the `process_list` tool — see below —
which costs its 0.2 weight, 3.7 → 3.8 after rounding.)

Top baseline exposures were the whole catalogue: root user, no
`NoNewPrivileges`, full filesystem/home/device access, all
capabilities, all namespace types, no syscall filter, world-readable
file creation.

### Remaining exposures — exhaustive

Every ✗ line `systemd-analyze security` reports for the final
template, with its weight and why it stays. Nothing is left off
this list; if a future systemd adds a check, this table is stale
until re-derived.

| Exposure | Wt | Why it stays |
|---|---|---|
| `PrivateNetwork` unset | 0.5 | Telegram polling + provider egress need the host network. |
| `User=`/`DynamicUser=` unset (root) | 0.4 | Sandbox uid_map write only works as root in this nested cell; `~/.orion` root-owned. Largest single exposure, accepted for this host only. |
| `RestrictNamespaces=~user` unset | 0.3 | User namespaces ARE the sandbox; restricting kills all backends (proven). |
| `CapabilityBoundingSet=~CAP_SYS_ADMIN` unset | 0.3 | Proven gate for the sandbox uid_map write. |
| `RestrictAddressFamilies=~AF_(INET\|INET6)` unset | 0.3 | Telegram + provider egress. |
| `ProtectHome` unset | 0.2 | Data dir, supervisor log, agent workspace under `/home/hatch`. |
| `ProtectProc` unset | 0.2 | `=invisible` breaks `process_list` (fix round 1, proven below). |
| `PrivateUsers` unset | 0.2 | Proven to kill all sandbox backends. |
| `IPAddressDeny` unset | 0.2 | Egress via rotating proxy; no fixed allowlist exists. |
| `SystemCallFilter=~@mount` gap | 0.2 | Sandbox wrapper mounts/pivots. |
| `SystemCallFilter=~@privileged` gap | 0.2 | Wrapper + tools need e.g. chown/setuid-family calls inside the sandbox setup. |
| `SystemCallFilter=~@resources` gap | 0.2 | Sandbox resource limiting (setrlimit etc.). |
| `CapabilityBoundingSet=~CAP_(CHOWN\|FSETID\|SETFCAP)` unset | 0.2 | SETFCAP is the other half of the uid_map gate; CHOWN kept as insurance (see capability notes — near-useless on this VM). |
| `CapabilityBoundingSet=~CAP_(DAC_*\|FOWNER\|IPC_OWNER)` unset | 0.2 | DAC_OVERRIDE/FOWNER kept as insurance for unsandboxed tools. |
| `RestrictNamespaces=~pid` unset | 0.1 | Sandbox PID namespace. |
| `RestrictNamespaces=~net` unset | 0.1 | Sandbox network namespace (no-network guarantee). |
| `RestrictNamespaces=~uts` unset | 0.1 | Sandbox UTS namespace. |
| `RestrictNamespaces=~mnt` unset | 0.1 | Sandbox mount namespace. |
| `RestrictNamespaces=~ipc` unset | 0.1 | Sandbox IPC namespace. |
| `CapabilityBoundingSet=~CAP_KILL` unset | 0.1 | Kept so tools can signal processes they spawned outside the sandbox. |
| `MemoryDenyWriteExecute` unset | 0.1 | Proven to break Node/V8 (rc=133). |
| `RestrictAddressFamilies=~AF_UNIX` unset | 0.1 | Local sockets: ydotool/DBus-style IPC, Go unix listeners, tool subprocess IPC. Removing it would break local IPC for negligible gain. |
| `RestrictAddressFamilies=~AF_NETLINK` unset | 0.1 | Go interface/route enumeration needs netlink. |
| `ProtectSystem=` partial | 0.1 | `=full` leaves `/var`, `/home`, `/root`, `/tmp` (private) writable — the agent's working surface. `=strict` rejected below. |
| `ProcSubset` unset | 0.1 | `=pid` proven to break bwrap. |
| `DeviceAllow` char-rtc:r | 0.1 | Implicit: `PrivateDevices` still grants read-only `/dev/rtc`. Not set explicitly in the template; harmless (clock read), cannot be removed without dropping `PrivateDevices`. |
| `RootDirectory=`/`RootImage=` unset | 0.1 | The agent's job is operating on this host's filesystem. |

## RestrictNamespaces vs bubblewrap — decision and evidence

**Decision: `RestrictNamespaces=~cgroup` only.** The sandbox needs
user+mnt+pid+net+uts+ipc namespaces on every backend (clone flags +
nested `unshare --user --map-root-user`, or bwrap creating the same
set); cgroup namespaces are the only unused type.

Proven 2026-12-12 in throwaway oneshot units in
`/run/systemd/system/` (live bot untouched: MainPID and NRestarts
unchanged throughout), running the real sandbox test binary
(`TestAvailabilityProbe`, `TestSandboxContainsDestructiveCommand`,
`TestSandboxLegitimateCommands`, `TestSandboxNoNetwork`):

| Setting | Result |
|---|---|
| plain unit | sandbox available, 4/4 PASS |
| `RestrictNamespaces=user` | **all 3 backends dead** — userns orderings `fork/exec /bin/sh: operation not permitted`, bwrap probe exit 1; standalone bwrap: `Creating new namespace failed: Operation not permitted` |
| `RestrictNamespaces=true` | same failure |
| `RestrictNamespaces=~cgroup` | sandbox available, 4/4 PASS; bwrap OK |

So there is no setting that both restricts user namespaces and keeps
any sandbox backend. Restricting them would not harden the bot; it
would fail-close `shell_exec` entirely (or worse, pressure someone
into the unsandboxed fallback).

## Directives chosen (all proven together)

The full set below was applied to a throwaway unit and proven in one
run: sandbox available + 4/4 tests PASS, standalone bwrap OK, `orion
--help` rc=0, node and python3 run, `~/.orion` read/write OK,
`/etc` write denied, netlink (`ip addr`) OK. Fix round 1 re-proved
the final set (minus `ProtectProc`, plus `SystemCallErrorNumber`)
the same way: sandbox 4/4 PASS, full `/proc` visible (21 numeric
entries incl. PID 1 `systemd` and the live `oriond` — the
`process_list` view), denied `ptrace` returns EPERM with the
process alive, `/etc` write denied, umask 0077. Live bot untouched
throughout (MainPID/NRestarts unchanged).

`NoNewPrivileges`, `ProtectSystem=full`, `PrivateTmp`,
`PrivateDevices`, `ProtectKernelTunables`, `ProtectKernelModules`,
`ProtectKernelLogs`, `ProtectControlGroups`, `ProtectHostname`,
`ProtectClock`, `PrivateMounts`,
`RestrictNamespaces=~cgroup`, `RestrictSUIDSGID`, `LockPersonality`,
`RestrictRealtime`, `SystemCallArchitectures=native`,
`SystemCallFilter=~@clock @cpu-emulation @debug @module @obsolete
@raw-io @reboot @swap` (deny-list; only the first token carries the
`~` — `~@a ~@b` is silently ignored for every token after the first,
proven in the journal), `SystemCallErrorNumber=EPERM` (below),
`RestrictAddressFamilies=AF_UNIX AF_INET
AF_INET6 AF_NETLINK` (AF_NETLINK kept: Go interface/route enumeration
needs it), `CapabilityBoundingSet=CAP_SYS_ADMIN CAP_SETFCAP
CAP_DAC_OVERRIDE CAP_FOWNER CAP_CHOWN CAP_KILL`,
`AmbientCapabilities=` (empty), `UMask=0077`.

### Denied syscalls: EPERM, not SIGSYS

Without `SystemCallErrorNumber`, systemd's default action for a
denied syscall is to kill the process (SIGSYS, "Bad system call" —
proven in a throwaway unit: a python `ptrace(PTRACE_TRACEME)` probe
died silently). Any tool or library that merely *probes* a denied
call (ptrace, clock, module, raw-io classes) would take the daemon
down into the `Restart=always` loop. `SystemCallErrorNumber=EPERM`
makes the same probe return -1/EPERM with the process alive
(proven). This does not weaken the filter: the denied syscall is
still never executed; only the failure mode changes from kill to
error return. The one theoretical cost is an attacker being able
to probe which syscalls are denied — information already public in
this template.

Capability notes: `CAP_SYS_ADMIN`+`CAP_SETFCAP` are the proven gate
for the sandbox uid_map write (`docs/capability-matrix/`); an empty
bounding set was proven to kill all backends, and the minimal
`{SYS_ADMIN, SETFCAP}` set passed the sandbox tests. DAC_OVERRIDE /
FOWNER / CHOWN / KILL are additionally kept as insurance against
unknown unsandboxed-tool breakage, at a small score cost. Corrected
rationale (fix round 1): there is **no hatch user on this VM**
(`getent passwd hatch` is empty; `/home/hatch` is root:nogroup), so
the original "root operations over hatch-owned paths" justification
was wrong — in particular `CAP_CHOWN` has almost nothing to chown
*to* here and is near-ineffective on this host; it stays only
because removing it is an unproven set change for zero score gain
(the CHOWN/FSETID/SETFCAP check is already failed by SETFCAP).
`CAP_SETUID/SETGID` are dropped (`NoNewPrivileges`
already blocks setuid gain), as are `CAP_NET_BIND_SERVICE` (listeners
are loopback, high port) and `CAP_SYS_CHROOT` (the wrapper pivots;
chroot is denylisted).

## Accepted tradeoffs (behaviour changes, not breakage)

These are deliberate, but they change what the agent can do from
inside the unit. Know them before debugging a "mystery" failure:

- **`PrivateTmp`**: the agent's `/tmp` is a private namespace,
  invisible to other services and to an operator shell, and its
  contents **vanish on unit restart**. Anything the agent writes to
  `/tmp` expecting another process (or a later restart) to find it
  will not be there. Durable files belong under `/home/hatch`.
- **`PrivateDevices`**: no direct access to hardware device nodes
  — no `/dev/uinput`, `/dev/dri/*`, `/dev/fuse`, `/dev/tun` from
  inside the unit (only the pseudo-devices: null/zero/full/random/
  urandom/tty/ptmx + read-only rtc). Computer-use paths that talk
  to a **socket** (e.g. ydotoold) are unaffected; anything opening
  a device node directly will fail with ENOENT/EPERM.
- **`ProtectSystem=full`**: `/usr`, `/boot`, `/efi`, `/etc` are
  read-only inside the unit. `apt install`, writing to
  `/usr/local/bin`, or editing `/etc` from a tool will fail.
  Package installs and system config are operator actions from
  outside the unit, by design.
- **Dropped `CAP_SETUID`/`CAP_SETGID` + `NoNewPrivileges`**:
  `sudo`, `runuser`, `su` and setuid binaries inside the unit are
  broken. The daemon already runs as root, so nothing legitimate
  needs them; a tool shelling out to `sudo` will fail and should
  just run the command directly.
- **`UMask=0077`**: everything the daemon creates is root-only
  (files 0600, dirs 0700) unless a tool chmods afterwards. Files
  meant to be read by another user/service, or served with
  group/world permissions, will silently be inaccessible.

## Directives rejected, with reasons

| Directive | Reason |
|---|---|
| `User=` / `DynamicUser=` | VM is a nested user-namespace cell; the sandbox uid_map write only works as root here, and `~/.orion` is root-owned. Non-root = sandbox unavailable = `shell_exec` fail-closed. Largest remaining exposure; accepted for this host only. |
| `ProtectProc=invisible` | **Breaks `process_list`** (fix round 1): hidepid=2 leaves only the unit's own tree in `/proc`, and the bounding set has no `CAP_SYS_PTRACE` to see past it, so the tool silently lists almost nothing. Proven: throwaway unit with it saw 1 numeric `/proc` entry, PID 1 unreadable; without it, 21 entries incl. PID 1 and the live `oriond`. Dropped; score 3.7 → 3.8. Re-adding requires fixing `process_list` first. |
| `RestrictNamespaces=user` / `true` | Proven to kill all sandbox backends incl. bwrap (above). |
| `CapabilityBoundingSet=` (empty) | Proven to kill all backends (uid_map gate). |
| `PrivateUsers=true` | Proven: all backends fail (exit 126 / bwrap exit 1). |
| `MemoryDenyWriteExecute=true` | Proven to break Node/V8 (rc=133, SIGTRAP); the daemon's tools run node. Go alone is unaffected. |
| `ProcSubset=pid` | Proven to break bwrap: `Can't read /proc/sys/kernel/overflowuid`. |
| `ProtectHome=` | Data dir, supervisor log and the agent workspace live under `/home/hatch` and must stay writable. |
| `ProtectSystem=strict` | Proven: read-only `/tmp` breaks the sandbox probe (`mkdir /tmp/orion-sandbox-probe-*: read-only file system`) unless paired with `PrivateTmp`; even then strict blocks agent tools writing outside home. `=full` chosen. |
| `PrivateNetwork` / `IPAddressDeny` | Telegram + provider egress through a rotating proxy; no fixed allowlist exists. |
| `SystemCallFilter=@system-service` | Allowlist excludes `mount`/`pivot_root`/`unshare` the sandbox wrapper needs (checked against `systemd-analyze syscall-filter`). Deny-list form used instead. |
| `RootDirectory=` | The agent's job is operating on this host's filesystem. |

## Why the laptop unit differs

On the laptop the daemon runs as a non-root **user** unit under
`kernel.apparmor_restrict_unprivileged_userns=1`: there, any
mount-namespace directive (`PrivateTmp`, `ProtectSystem`, …) blocks
the nested unprivileged user namespace and the bwrap probe fails
(M-B2, verified live 2026-12-11). On the VM the bot runs as root and
is not subject to that restriction — each mount-namespace directive
above was individually and jointly proven against the sandbox here.
**Do not copy this template's directives into the laptop unit.**

## Apply (coordinator, at deploy)

All paths absolute; adjust `SRC` to the checkout being deployed.
Verify `"$SRC"` **before** copying it into `/etc`, so a broken
template never lands on the live unit path. The backup is created
**only if it does not already exist** — re-running apply must never
overwrite the pristine pre-G7 unit with an already-hardened one.

```sh
SRC=/home/hatch/workspace/orion-go/deploy/systemd/orion-vm.service
systemd-analyze verify "$SRC"
systemctl show orion -p MainPID -p NRestarts   # record BEFORE values
[ -e /etc/systemd/system/orion.service.pre-g7 ] || \
  cp /etc/systemd/system/orion.service /etc/systemd/system/orion.service.pre-g7
cp "$SRC" /etc/systemd/system/orion.service
systemd-analyze verify /etc/systemd/system/orion.service
systemctl daemon-reload
systemctl reset-failed orion
systemctl restart orion
systemctl show orion -p MainPID -p NRestarts   # compare AFTER
```

Then prove, in order: `systemctl is-active orion`; **MainPID
changed** vs the BEFORE value (a genuinely new process, not the old
one still running) and **NRestarts did not climb** over the proof
window (manual restart resets it; a climbing count = crash loop);
journal/log shows
successful Telegram `getUpdates` polling with no malformed-response
errors for ~2 min (the live-deploy rule); one sandboxed `shell_exec`
command via Telegram succeeds (sandbox probe under the real unit);
one `process_list` call via Telegram lists processes **outside**
the unit (e.g. `systemd`, `sshd`) — the fix-round-1 regression
check; `systemd-analyze security orion` shows 3.8 OK.

Unproven until that deploy: live Telegram polling and provider
egress under the directive set (throwaway-unit proofs covered the
sandbox, bwrap, CLI, node/python, home write, `/etc` denial and
netlink, but not a second poller — that would conflict with the
running bot).

## Rollback

```sh
systemctl show orion -p MainPID -p NRestarts   # record BEFORE values
cp /etc/systemd/system/orion.service.pre-g7 /etc/systemd/system/orion.service
systemctl daemon-reload
systemctl reset-failed orion
systemctl restart orion
systemctl show orion -p MainPID -p NRestarts   # MainPID must differ
```

Then re-check polling as above. Keep the `.pre-g7` backup after
rollback; delete it only once the hardened unit is proven and the
backup is known-stale. The supervisor loop means a bad unit
that still starts bash will keep retrying oriond every 2s — check
`~/.orion/oriond.log` if the bot goes quiet after apply.
