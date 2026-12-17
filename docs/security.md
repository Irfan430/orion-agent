# 🛡️ Security

> Sandbox, MCP confinement, and the safety model.
> Back to [README](../README.md).

## Sandbox (shell_exec)

`shell_exec` is confined by the sandbox (Linux namespaces
+ chroot, see [SECURITY.md](../SECURITY.md), with a seccomp
filter when the `orion-seccomp` launcher is installed) **by
default when bwrap is available** (owner option KA). When bwrap
is missing the default is warn-and-run: the sandbox stays off,
startup prints a LOUD warning naming bwrap, and `shell_exec`
runs unconfined, protected by the denylist and the permission
gate. An explicit `sandbox.enabled` in `~/.orion/config.json`
— on or off — always wins over the default, `ORION_SANDBOX=on|off`
wins over both, and `orion sandbox on|off|status` is the toggle
(`status` and `orion config show` print the state, its source,
and the one-line warning while off). An unconfined run is logged every time
(`shell_exec: sandbox disabled; running command without sandbox
isolation`), so the loss of confinement is visible per command,
not once per process. When the sandbox is on but cannot be
established on the host, `shell_exec` refuses the command
(fail-closed) instead of running it unsandboxed, unless
`sandbox.allow_unsandboxed_fallback=true` is set explicitly; a
missing seccomp filter is likewise refused unless
`sandbox.allow_without_seccomp=true` is set. Both `shell_exec`
and `code_exec` also run under a Linux spawn task limit
(`prlimit`/`RLIMIT_NPROC`, baseline+512, ceiling 2048,
warn-and-run degraded when `prlimit` is absent or on macOS);
see SECURITY.md, "Limits".

With the sandbox **off**, the shell denylist's documented bypass
classes are open (F-A23W2-16): the denylist is a static, string-level
check — it cannot see a path that reaches a sensitive file through
(1) an operand whose variable cannot be resolved statically
(`cat $X/.orion/config.json` with `$X` unassigned, including a
relative operand after `cd $X`/`popd`), (2) a path built by
string concatenation inside an interpreter, or (3) a file read
through an already-open file descriptor (`cat <&3`). Symlink
aliases ARE resolved before the check (M-F3, including glued
input redirection `cat <~/.orion/...`, glob/brace components
(`[!...]` negation and `[[:alpha:]]` POSIX classes included),
`cd`-relative, bare relative and `$PWD`/`$OLDPWD` targets
(including parameter-expansion operator forms such as
`${PWD:-/tmp}/...`, `${HOME:-/tmp}/...` and `${x%/*}/...`,
checked on both branches, and `~+`/`~-`),
statically-known assignment capture (for-loop list values,
`set --`/`shift`/function-call positional parameters,
conditional/subshell reassignment and if/else/case branch
alternatives unioned, `getopts` OPTARG, assignment prefixes
on function calls and before POSIX special builtins (they
persist), word-splitting at the use site and into positional
parameters (one positional per split field, empty fields
from non-whitespace IFS delimiters included; an explicit
tab/newline IFS, including `IFS=$'\t'` and an eval-assigned
one, splits the same way; several possible IFS values split
per alternative), `"$*"`/`"$@"` join capture (IFS-first-character
separator, empty fields preserved),
statically-known `eval` assignments (including eval code
held in a variable, positional parameter or array element,
quoted whitespace in the code preserved through every capture
channel — plain/append assignment, `printf -v`, `read`,
`set --`, function arguments, backtick/`$(...)` producer —
and `eval --`),
function bodies
(normally or eval-defined, including definitions inside
if/elif/for/while/until bodies and bash `time f()`
definitions unioned with any prior definition, a
conditional `unset -f`, and `unset` carrying both -f and
-v keeping the function) re-checked at call
time, trap actions, background compounds and coproc
commands checked with the final state (a non-EXIT trap's
assignments/eval effects also propagate into subsequent
segments — `trap 'x=$HOME' DEBUG; cat $x/...`,
`trap 'eval "$c"' ERR` — while an EXIT trap fires after
them and does not propagate), bash nameref
(`declare -n`) aliasing including deep chains, heredoc
`read` capture,
`printf -v` format suffixes, array assignment including
explicit indices, command substitution with a static
echo/printf/`pwd`/`eval` producer (producer whitespace,
leading space included, preserved in plain, append and
concatenated assignments and in backtick form; trailing
newlines stripped as the shell strips them, glued
backtick/quoted/literal producer concatenation,
multi-argument `printf -v` (including its `--` flag
terminator, as in `getopts --`, the glued `printf -vx` and
array-element `printf -v x[1]` targets, and multi-argument
eval-code building) and other arguments after a
producer, a single unquoted backtick producer element
splitting into successive array elements, whole-array copy
(`b=("${a[@]}")`) preserving elements and indices,
whole-array slice/substitution (`${a[@]:1}`,
`${a[@]/tmp/etc}`) preserving the element sequence, scalar
whole-array join (`b="${a[*]}"`) captured at assignment
time, eval code copied through another variable, array
element, positional parameter or for-loop variable,
whole-array join through `read`/`mapfile`/a producer
(`read b <<< "${a[*]}"`, `b=$(echo "${a[*]}")`), an
`IFS=/` join separator preserved through trim/substring
and `##*` trim uses, eval code through an operator-word/
indirect/substring-length copy (`e="${u:-$c}"`,
`n=c; e="${!n}"`, positional/special left-hand side,
indirect-through-element/positional, subscript-expression
element and indirect-assign forms included:
`e="${1:-$c}"`, `e="${@:-$c}"`, `d=(c); e="${!d[0]}"`,
`f(){ echo "${!1}"; }; e=$(f c)`, `d=(x c); i=1;
e="${!d[i]}"`, `n=u; e="${!n:=$c}"` assigns through the
indirect name, substring-length tail `${!d[0]:0:${#c}}`,
empty-array keys default `d=(); e="${!d[@]:-$c}"`,
nameref-to-array/element `declare -n r=d; e="${r[0]}"`,
prefix/postfix subscript inc/dec and compound-assign
(`+=`, `&=`, `|=`, …) side effects recorded for later
uses in a subscript, slice, `$((...))`, `((...))` or
`let` (`d=(x c); i=0; e="${!d[++i]}"`,
`e="${d[i++]}"; f="${!d[i]}"`, `((i+=1)); f="${!d[i]}"`,
including a trap-action copy `trap 'f="${!d[++i]}"'
DEBUG; eval "$f"`, a parenthesized compound assign
`if (( (i-=1)<9 ))`, a plain-element copy with a
side-effect subscript `e="${d[++i]}"; eval "${!e}"`, a
slice side effect in an array element `a=("${v:i++:1}")`,
a trap action held in a variable, array element,
`printf -v`/`read`/`mapfile` value or positional, or
copying in two steps, old-style `$[i&=1]`, and a newline
(or CRLF/line continuation) inside `((...))`/`$((...))`/
`$[...]` treated as whitespace, `if (( (i-=1)` split
across lines included, an empty-init for-header
`for ((; i<2; i+=1))` with empty clauses in any position,
space/tab before `]` in old-style `$[i+=1 ]`, and trap
code-string shapes beyond the quoted assignment — unquoted
`f=${!d[++i]}`, leading-space, `:; f=...`,
`declare`/`export f=...`, `eval "${!d[++i]}"`, printf
format-built `printf -v t 'f="%s"' '${!d[++i]}'` and
explicit-index element `a=([0]='f=...')` — through those
channels) and the nameref assign-operator side
effect, through a subscript too (`declare -n r=u;
e="${r:=$c}"; eval "$u"`, `e="${r[0]:=$c}"`) included), an `IFS=`-prefixed
read and a function producer (`f(){ echo "$c"; }; e=$(f)`), leading-whitespace
glued code, direct-`eval` quoted-first glued code and
backtick-append eval-code building with the quote split
across appends, herestring
`read` and array-append split
included), `$(pwd)`; a
command past 64 KiB, or with command/process substitution
nested past 16 levels, is
refused fail-closed, bounding checker cost; likewise a
command whose producer-continuation readings pass the
64-reading bound (more than six producer-continuation
boundaries in one command) is refused fail-closed), and statically-known in-command `ln -s`:
`ln -s ~/.orion /tmp/l; cat
/tmp/l/config.json` is refused), except a symlink swapped
between check and exec (TOCTOU). The
sandbox was the only layer containing those three classes; with it
off, nothing else stops a shell command from reading
`~/.orion/config.json` (Telegram token, API keys), `~/.ssh`, or
`~/.gnupg`. A daemon running with the sandbox off therefore
prints a LOUD startup warning naming all three classes and why
the sandbox is off, and every unsandboxed `shell_exec` is still
logged per command. The limits are deliberate and documented in
`internal/security/security.go`. With the sandbox containing
these classes, the denylist is layer two: denylist changes are
reviewed by asking *would the sandbox have caught it?* first
(F-04.1), and the blocked/allowed seed tables run as fuzz
corpus for `FuzzIsBlockedCommand` with a secret-path invariant.
Turn the sandbox on (`orion sandbox on`) to close the classes
on a warn-and-run host.

The sandbox needs a host that lets it create Linux user namespaces:
it works when the agent runs as root, or on a host that allows
unprivileged user namespaces. A plain unprivileged user on a host
without that capability cannot run the sandbox at all — an
enabled `shell_exec` then refuses every command (fail-closed),
and `orion config show`
reports `sandbox_probe: unavailable` with the reason. Orion probes
both namespace orderings at startup (user namespace created after
the `/proc` mount first, then at clone time) and uses whichever
works; if neither works the sandbox stays unavailable until the
host allows user namespaces (or the agent runs as root), and the
probe result is cached for the process lifetime, so a daemon restart
is needed to re-probe after fixing the host. See [SECURITY.md](../SECURITY.md)
for the full reasoning and the fail-closed rules.

## Egress and script execution

Detected network/script forms in `shell_exec` and `launch`
(curl/git/package installs, URL/host literals, shell-open
forms, interpreter/script forms) need fresh approval every
time with the destination/script identity first on the card —
an always-allow earned on a benign command never covers them.
Metadata/loopback destinations are refused outright
(pre-prompt, no always-allow/`--yes` rescue), script approvals
are hash-bound and re-checked at exec, unbindable forms are
labelled unbound, and `trusted_egress_cidrs` exceptions are
bounded so they cannot disable the SSRF guard. This layer is
**heuristic** friction + disclosure, **not containment**: only
the sandbox (empty network namespace) contains egress, public
curl/git via shell fails contained in that posture, and
a proxy is used for `web_fetch` only when declared in
`trusted_proxies` (undeclared proxies, loopback included, are
refused fail-closed), and a declared proxy's proxy-side
resolution is trusted by declaration.
Full posture matrix, absolute set, trusted bounds and
residuals: [SECURITY.md](../SECURITY.md), "Egress and script
execution (heuristic, not containment)".

## MCP servers (confinement)

MCP servers configured in `<data_dir>/mcp.json` (e.g. `~/.orion/mcp.json`,
never read from the repo) run **confined by default**, under the same
sandbox mechanism as `shell_exec` (MCP confinement does
not follow the `shell_exec` KA default): new mount/PID/IPC/UTS namespaces, a
pivot_root into a chroot holding only `/usr` (read-only) and the
sandbox work dir, and the `orion-seccomp` filter. A sandboxed server
cannot read `~/.orion/config.json` (the provider keys, the Telegram
token), `~/.ssh`, or the home directory — `HOME` is `/work` and
`TMPDIR` is `/tmp` inside the sandbox, and its environment is
scrubbed like `shell_exec`'s. Confinement is fail-closed: when the
sandbox is unavailable, the server binary is not visible inside the
chroot, or the seccomp launcher is missing, the server is refused at
start — it never silently runs unsandboxed.

Consequences the operator must know:

- The server binary must live under `/usr` (or a path that resolves
  there, e.g. `/bin`, `/sbin` — the merged-`/usr` symlinks). A binary
  in `~/.local/bin`, `/opt`, or anywhere else is refused at start.
- MCP servers keep the host network namespace: they are network-class
  by design (the permission gate treats every `mcp__<server>__<tool>`
  as network, so it needs approval on Telegram), and API-backed
  servers cannot function without egress. The network does not help
  exfiltrate what the server cannot read — the config, keys, and home
  directory are outside the chroot.
- Opt-out is per server and explicit: `"sandbox": false` in `mcp.json`
  runs that server fully trusted, like a hook — it can read the
  agent's config and home directory. The daemon logs the opt-out on
  start.
- Per-server work dirs (Audit 6, F-A6-P2-14, fixed in rc11): each
  sandboxed MCP server gets its own work dir
  (`<data_dir>/sandbox-mcp-<name>/work`, i.e. its own `/work`) instead
  of sharing `shell_exec`'s `<data_dir>/sandbox/work`, so a server can
  no longer read files a shell turn left in `/work` or plant files a
  later shell turn might run. Do not leave secrets in a server's
  `/work`; see [SECURITY.md](../SECURITY.md).


## Memory never-store gate (M-I1)

Owner-signed memory proposals pass a never-store gate
(`internal/memory/pipeline_neverstore.go`) before a proposal
exists, and again at apply time. The gate is two layers, and
syntax never rescues anything:

1. **Lexical trigger, default-deny.** If a candidate or proposal
   field set (each field alone, all fields joined, and every
   pairwise splice) contains a secret-label lexeme — password,
   pin, otp, token, secret, api key, private key, credentials,
   seed/recovery phrase, card/account number, passcode,
   passphrase, keycode, cvv, ssn/nid/passport number, bank
   account, mnemonic, verification/one-time/2fa code, auth/
   session token, bearer, and the Bengali equivalents
   (পাসওয়ার্ড, পিন, ওটিপি, টোকেন, গোপন, সিড ফ্রেজ, কার্ড নম্বর,
   অ্যাকাউন্ট নম্বর, পাসকোড, …) — it is refused outright,
   whatever the syntax. An innocent mention ("the password is
   hard to remember") refuses too; that is the accepted cost of
   a gate that cannot be talked around. Matching is
   word-boundary aware, so shipping/tokenize/secretary pass,
   and normalisation runs first: format characters (zero-width,
   invisible operators) and combining marks foreign to their
   base script are stripped (Bengali vowel signs/virama on a
   Bengali base keep, so Bengali words stay whole);
   fullwidth/math/enclosed (circled/squared/negative/regional)/
   small-cap/ligature/diacritic forms (Latin Extended A/B,
   Vietnamese, IPA lookalikes), every Unicode digit form
   (decimal-digit scripts and superscript/subscript/enclosed
   digits), confusables (Cyrillic/Greek/Armenian/Cherokee/
   Coptic, letterlike symbols, Greek symbol forms, Cyrillic
   Extended, Latin Extended-D/E, Roman numerals, ordinals,
   ©/®, math-Greek) and Bengali canonical equivalents
   (precomposed য়/ড়/ঢ়, decomposed ো/ৌ) fold to
   ASCII/Latin/one Bengali form; case folds before camelCase splitting;
   and every token matches under its canonical forms (plural,
   leading/trailing/interior digits, leet digit readings
   (6/9 edges included) and @/$/!/€/£/+ symbol runs
   including spaced chunks, masking symbols (p*n),
   ligature/visual collapse, Bengali spelling variants
   (অ্যাকাউন্ট/একাউন্ট) and Bengali suffix trimming as one
   iterative class — classifier/plural/case endings
   including dialect -ডা, emphatic/question particles
   -ই/-ও/-তো/-নাকি/-কি/-যে/-ইবা/-না/-যেন/-বলে, glued
   copula/existentials -হলো/-আছে/-নেই/-রয়েছে/-আছেন/
   -হইলো/-হইছে/-ছিলো, attached postpositions and bare
   stems, chandrabindu) — for phrase tokens too, and labels split
   into chunks rejoin over a sliding window sized by joined
   length, so "api keys", "apikey", "t w o f a c t o r c o d e",
   "PaSsWoRd", "pấssword" and "পাসওয়ার্ডটাইতো" refuse exactly
   like "api key". Bare
   "key"/"চাবি" and bare "combination"/"combo" are ordinary
   words and only refuse in secret phrases/contexts (the
   a digital modifier refuses with both key/code heads and
   the Bengali transliteration phrases …কী/…কোড are derived
   from the English lexicon, so parity holds by construction
   (native Bengali নিরাপত্তা/প্রবেশ/ব্যক্তিগত/সিন্দুক/তালা
   take both heads too);
   physical-
   key mentions refuse too — physical and digital keys are
   lexically indistinguishable, the safe direction); weak
   labels seed/wallet/card/account/passport/routing/swift and
   Bengali কার্ড/অ্যাকাউন্ট/পাসপোর্ট/ওয়ালেট/সিড only refuse
   with a digit value — a strong non-year digit-bearing
   token anywhere in the field, split/short digit chunks
   summed at any distance ("card is blue and green and red
   42 42"), or any digit-bearing token beside the label
   ("card 421"); a bare year is not
   a value, so "my passport expires in 2028" passes; bare "cookie" and "client
   id" (a public identifier) stay allowed, "session id"/
   "session cookie" refuse as bearer-equivalent.
2. **Format/entropy detectors** for unlabeled secrets: known
   key/token formats (sk-…, ghp_/github_pat_, AKIA…, xox[baprs]-,
   Bearer …, JWT, PEM blocks, Discord-token shape, base32
   TOTP secrets grouped in groups of any size with any
   separator, …), hex key material (grouped in groups of
   any size, single-char groups and \x-escaped bytes
   included, or not), UUIDs, long digit sequences (12+
   digits in any grouping, '+' included, separator runs
   unbounded; dates, times
   and phone numbers stay allowed,
   including E.164 "+880…" numbers and non-Luhn
   order/tracking/ISBN numbers in labelled context — a
   Luhn-valid card-length run refuses whatever its label),
   SSN shapes (any grouping of nine digits), NRIC/IBAN/PAN/
   IFSC shapes, grouped base64 and spaced token bodies,
   mnemonic word runs (English or Banglish grammar breaks
   the run, so Bengali and romanised-Bengali prose never
   read as a seed phrase), and a
   high-entropy token heuristic (20+ chars, mixed classes,
   Shannon entropy ≥ 4.3 bits/char). Threshold edges just
   below the detectors (31-char hex, bare 9-digit runs,
   sub-20-char tokens) stay allowed by design; a 12-short-noun
   list refuses like a mnemonic, the safe direction without
   embedding the BIP39 wordlist (repeated-word mnemonics refuse
   via the dominant-word shape; a checksum-valid phrase with
   moderate repetition is the bounded residual).

**Documented residual (freeze line, 2026-12-13):** the gate's
contract is (1) a secret label recognizable in plain form —
case/plural/common English+Bengali suffix, joined or split
across fields — default-denied, and (2) format/entropy
detectors for unlabeled secret-shaped values. Everything
beyond that is residual by design, not a defect: adversarial
obfuscation of the label itself (leet, confusable/lookalike
scripts, chunk-splitting, stacked particles/copula chains,
masking, novel dialect spellings), and a bare unlabeled
low-entropy value with no label lexeme and no secret format.
Obfuscation families are unbounded in principle; chasing them
regrows the enumeration this gate replaced. The mitigation is
the owner gate — the exact proposal preview the owner signs,
the audit log, and forget. Only the refusal category is ever
recorded, never the content.

## Display redaction (terminal card / partials) — documented residual

Model/tool-derived text shown to the user (Telegram terminal
card, max-steps partial findings, Discord replies) passes
`security.RedactDisplayText` on top of `RedactSecrets`:
credential-file paths and credential assignments are redacted
even when the value itself is not secret-shaped. The assignment
scanner is structural (card-UX fix rounds 5–6): an identifier
whose **final** segment — after digit/version-suffix stripping,
boundary-less fused suffixes included (`encryptionkey`,
`githubtoken`) — is a credential word (`token`, `key`,
`secret`, `cookie`, `password`, `authorization`), followed by
an assignment separator (wrappers, bracket indexes and
whitespace between name and separator included), has its value
redacted. A non-final credential segment is prose and passes
through (`auth_tokens: 5`, `access_token_expiry:`).

**Documented residual (freeze line, 2026-12-15):** spellings
outside that shape can still leak a value that is not itself
secret-shaped (`RedactSecrets` still catches API-key-shaped
values wherever they appear):

- a credential word that is not the final segment
  (`token_value:`, `secret_data:`, `password_hash:`);
- a synonym outside the credential-segment set (`pwd:`,
  `credential:`, `auth:`, `bearer:`, `otp:`, `dsn:`);
- prose with no assignment separator (`the token is …`,
  `token -> …`);
- split/obfuscated spellings of the name itself (`tok en:`,
  `t.o.k.e.n:`).

Six card-UX fix rounds each found new leak spellings under
adversarial re-review — the same unbounded free-form pattern as
the M-I1/J4/C freezes. The structural scanner is the accepted
shape; chasing further spellings is enumeration and is frozen.
No further spelling round without a genuinely new mechanism.
The mitigation is layered: secret-shaped values are caught by
`RedactSecrets` regardless of label, credential paths are
redacted, and the card/partials are a display surface — the
underlying tool gates (denylist, sandbox, owner approval) do
not depend on display redaction.

## Safety

See [SECURITY.md](../SECURITY.md). The short version: one canonical
token-based denylist (`internal/security.IsBlockedCommand`), secret
scanning/redaction, a SHA-256 hash-chained audit log, and a sandbox
for `shell_exec`, on by default (Linux namespaces + chroot), that confines
commands to a sandbox root even when the denylist cannot see what
interpreter code or a script file will do. Tests never execute
destructive commands — denylist tests call
`IsBlockedCommand` with strings only; sandbox escape tests target
files inside `t.TempDir()` only.
