package security

import (
	"strings"
	"testing"
)

// Egress slice 3 (r197) S1 seeds: D2 absolute set + D3 full
// detection/grammar (contract r61 §5 D2/D3, §7 S1). Expected
// values are literals from the contract, never recomputed via
// the detector. Strings only — no live command ever runs.

func egressKinds(forms []EgressForm) string {
	var ks []string
	for _, f := range forms {
		switch f.Kind {
		case EgressFormNetworkBinary:
			ks = append(ks, "net:"+f.Binary)
		case EgressFormURL:
			ks = append(ks, "url")
		case EgressFormHost:
			ks = append(ks, "host:"+f.Host)
		case EgressFormScript:
			ks = append(ks, "script:"+f.Binary+" "+f.Detail)
		case EgressFormPackage:
			ks = append(ks, "pkg:"+f.Binary+" "+f.Detail)
		default:
			ks = append(ks, "?")
		}
	}
	return strings.Join(ks, ",")
}

func TestDetectEgressAbsoluteD2(t *testing.T) {
	cases := []struct {
		cmd      string
		category string // "" = not absolute
	}{
		// Metadata set.
		{"curl http://169.254.169.254/latest/meta-data/", "metadata"},
		{"curl 169.254.170.2", "metadata"},
		{"curl http://169.254.1.1/", "metadata"},
		{"curl 100.100.100.200", "metadata"},
		{"curl http://metadata.google.internal./", "metadata"},
		{"curl http://[fd00:ec2::254]/", "metadata"},
		// Loopback set (D2 ii).
		{"curl http://127.0.0.1:8791/", "loopback"},
		{"curl 127.0.0.1", "loopback"},
		{"curl localhost:8080", "loopback"},
		{"ping localhost.", "loopback"},
		{"wget http://[::1]/", "loopback"},
		{"curl http://[::]/", "loopback"},
		{"curl 0.0.0.0", "loopback"},
		{"curl http://LOCALHOST/", "loopback"},
		// Canonicalisation encodings.
		{"curl 2130706433", "loopback"},
		{"curl http://0x7f000001/", "loopback"},
		{"curl 0177.0.0.1", "loopback"},
		{"curl 127.1", "loopback"},
		{"curl http://example.com@127.0.0.1/", "loopback"},
		{"curl http://%31%32%37.0.0.1/", "loopback"},
		{"curl http://[::ffff:127.0.0.1]/", "loopback"},
		{"curl http://[0:0:0:0:0:ffff:7f00:1]/", "loopback"},
		// Destination positions beyond the plain operand.
		{"env FOO=1 curl 127.0.0.1", "loopback"},
		{"timeout 5 curl http://127.0.0.1/", "loopback"},
		{"echo $(curl http://127.0.0.1/)", "loopback"},
		{`echo "$(curl http://127.0.0.1/)"`, "loopback"},
		{"find . -exec curl http://127.0.0.1/ \\;", "loopback"},
		{"dig @127.0.0.1 example.com", "loopback"},
		{"openssl s_client -connect 127.0.0.1:443", "loopback"},
		{"git clone http://127.0.0.1/r.git", "loopback"},
		{"git clone git@127.0.0.1:r.git", "loopback"},
		{"rsync -a ./ user@127.0.0.1:/tmp/", "loopback"},
		{"curl --proxy http://127.0.0.1:8080 https://example.com/", "loopback"},
		{"xdg-open http://127.0.0.1/", "loopback"},
		{`python3 -c "import urllib.request; urllib.request.urlopen('http://169.254.169.254/')"`, "metadata"},
		// Not absolute: userinfo host is example.com; LAN and
		// link-local are fresh, public is fresh.
		{"curl http://127.0.0.1@example.com/", ""},
		{"curl 192.168.1.10", ""},
		{"curl http://[fe80::1%25eth0]/", ""},
		{"curl https://example.com/", ""},
		// Innocent bare literals: no destination position.
		{"echo 127.0.0.1", ""},
		{"grep -r 169.254.169.254 docs/", ""},
		{"printf localhost", ""},
		{"ls 127.0.0.1.txt", ""},
		{"ls # curl http://127.0.0.1/", ""},
		{"cat <<EOF\ncurl http://127.0.0.1/\nEOF", ""},
	}
	for _, tc := range cases {
		v := DetectEgress(tc.cmd)
		if tc.category == "" {
			if v.Absolute {
				t.Errorf("DetectEgress(%q) absolute %q, want not absolute (forms %s)", tc.cmd, v.Category, egressKinds(v.Forms))
			}
			continue
		}
		if !v.Absolute || v.Category != tc.category {
			t.Errorf("DetectEgress(%q) = absolute=%v category=%q forms=%s, want absolute %q",
				tc.cmd, v.Absolute, v.Category, egressKinds(v.Forms), tc.category)
		}
	}
}

func TestDetectEgressFreshD3(t *testing.T) {
	cases := []struct {
		cmd  string
		want string // egressKinds, "" = innocent
	}{
		// Network + destination identity.
		{"curl https://example.com/x", "net:curl,url"},
		{"curl 192.168.1.10", "net:curl,host:192.168.1.10"},
		{"openssl s_client -connect example.com:443", "net:openssl,host:example.com:443"},
		{"echo https://example.com/", "url"},
		{"echo curl https://example.com/", "url"},
		// Wrappers (exact D3 list).
		{"env -i FOO=1 curl https://example.com/", "net:curl,url"},
		{"env -u HOME curl https://example.com/", "net:curl,url"},
		{"timeout -k 2 5 curl https://example.com/", "net:curl,url"},
		{"nice -n 5 curl https://example.com/", "net:curl,url"},
		{"nohup curl https://example.com/", "net:curl,url"},
		{"setsid curl https://example.com/", "net:curl,url"},
		{"stdbuf -oL curl https://example.com/", "net:curl,url"},
		{"command curl https://example.com/", "net:curl,url"},
		{"exec curl https://example.com/", "net:curl,url"},
		{"xargs -I{} curl https://example.com/{}", "net:curl,url"},
		{"find . -name '*.log' -exec curl https://example.com/ \\;", "net:curl,url"},
		{"env -i timeout 5 nice -n 5 curl https://example.com/", "net:curl,url"},
		// Substitution recursion; single-quoted is literal.
		{"echo $(curl example.com)", "net:curl"},
		{`echo "$(curl example.com)"`, "net:curl"},
		{"echo '$(curl example.com)'", ""},
		{"diff <(curl https://a.example/) <(curl https://b.example/)", "net:curl,url,url"},
		// Package installs.
		{"pip3 install requests", "pkg:pip3 install"},
		{"pip install requests", "pkg:pip install"},
		{"pip3.12 download requests", "pkg:pip3.12 download"},
		{"apt-get install -y jq", "pkg:apt-get install"},
		{"apt update", "pkg:apt update"},
		{"npm install", "pkg:npm install"},
		{"yarn add left-pad", "pkg:yarn add"},
		{"pnpm add left-pad", "pkg:pnpm add"},
		{"cargo install ripgrep", "pkg:cargo install"},
		{"brew install jq", "pkg:brew install"},
		{"go get example.com/mod", "pkg:go get"},
		{"go install example.com/cmd@latest", "pkg:go install"},
		// Script forms (fresh in s3; hash binding is s4).
		{"python3.12 s.py", "script:python3.12 s.py"},
		{"pypy3 s.py", "script:pypy3 s.py"},
		{"micropython s.py", "script:micropython s.py"},
		{"nodejs s.js", "script:nodejs s.js"},
		{"bun s.js", "script:bun s.js"},
		{"luajit s.lua", "script:luajit s.lua"},
		{"gawk -f s.awk", "script:gawk s.awk"},
		{"python3 -m http.server", "script:python3 -m http.server"},
		{"python3 -m pip install requests", "script:python3 -m pip"},
		{"deno run main.ts", "script:deno main.ts"},
		{"bash script.sh", "script:bash script.sh"},
		{"source setup.sh", "script:source setup.sh"},
		{". ./setup.sh", "script:. ./setup.sh"},
		{"./script.sh", "script:./script.sh "},
		{"./curl https://example.com/", "script:./curl ,url"},
		{"make", "script:make "},
		{"make -C sub build", "script:make build"},
		{"go run .", "script:go run"},
		{"java -jar app.jar", "script:java app.jar"},
		{"python3 <<EOF\nprint(1)\nEOF", "script:python3 stdin"},
		{"python3 -", "script:python3 stdin"},
		{`python3 -c "import socket; socket.create_connection(('example.com', 80))"`, "script:python3 inline"},
		{"git -C r -c a=b clone https://example.com/r.git", "net:git,url"},
		// Innocent pairs.
		{"ls -la", ""},
		{"echo curl", ""},
		{"git status", ""},
		{"git -C repo diff", ""},
		{"pip3 list", ""},
		{"pip3 show requests", ""},
		{"apt-get policy jq", ""},
		{"apt-get --version", ""},
		{"python3 -c 'print(1)'", ""},
		{"python3 --version", ""},
		{"openssl version", ""},
		{"awk '{print $1}' file.txt", ""},
		{"echo 127.0.0.1", ""},
		{"grep -r 169.254.169.254 docs/", ""},
		{"command -v curl", ""},
		{"timeout 5 ls", ""},
		{"env FOO=1 ls", ""},
		{"xargs echo", ""},
		{"make --version", ""},
		{"java -version", ""},
		{"cat <<EOF\ncurl https://example.com/\nEOF", ""},
		{"ls # curl https://example.com/", ""},
	}
	for _, tc := range cases {
		v := DetectEgress(tc.cmd)
		if v.Absolute {
			t.Errorf("DetectEgress(%q) absolute %q, want fresh/innocent", tc.cmd, v.Category)
		}
		if got := egressKinds(v.Forms); got != tc.want {
			t.Errorf("DetectEgress(%q) forms = %q, want %q", tc.cmd, got, tc.want)
		}
	}
}

// The interpreter scope is exactly interpreterKind (D3): every
// kind name, incl. versioned forms, detects as a script form, so
// a new kind cannot land unscoped.
func TestDetectEgressInterpreterKindPin(t *testing.T) {
	names := []string{
		"python", "python3", "python3.12", "python3.12t", "pypy", "pypy3",
		"micropython", "jython", "perl", "perl5.38", "ruby", "php", "php8.1",
		"lua", "lua5.4", "luajit", "node", "nodejs", "bun", "deno",
		"awk", "gawk", "mawk", "nawk", "Rscript",
	}
	for _, name := range names {
		if _, ok := interpreterKind(name); !ok {
			t.Errorf("interpreterKind(%q) not a kind — pin list stale", name)
			continue
		}
		cmd := name + " script.file"
		if name == "awk" || name == "gawk" || name == "mawk" || name == "nawk" {
			cmd = name + " -f script.file"
		}
		v := DetectEgress(cmd)
		if len(v.Forms) != 1 || v.Forms[0].Kind != EgressFormScript {
			t.Errorf("DetectEgress(%q) = %s, want one script form", cmd, egressKinds(v.Forms))
		}
	}
}

// Egress s3 fix-forward (r198): independent-review P1x3/P2x3
// probes as S1 seeds, verbatim commands from the review note,
// plus innocent pairs. Strings only.
func TestDetectEgressFixForwardAbsolute(t *testing.T) {
	cases := []struct {
		cmd      string
		category string
	}{
		// P1-1 wrapper/grammar forms.
		{"xargs -i curl 127.0.0.1", "loopback"},
		{"xargs -l curl 127.0.0.1", "loopback"},
		{"env --split-string='curl 127.0.0.1'", "loopback"},
		{"env -S='curl 127.0.0.1'", "loopback"},
		{"exec >out.txt curl 127.0.0.1", "loopback"},
		{"exec 2>err.txt curl 127.0.0.1", "loopback"},
		{"nohup -- curl 127.0.0.1", "loopback"},
		{">out.txt curl 127.0.0.1", "loopback"},
		{"2>err.txt curl 127.0.0.1", "loopback"},
		{"> out.txt curl 127.0.0.1", "loopback"},
		{"cat <<END-OF-FILE\nhello\nEND-OF-FILE\ncurl 127.0.0.1", "loopback"},
		// P1-2 destination-flag real formats.
		{"curl --connect-to example.com:80:127.0.0.1:80 http://example.com/", "loopback"},
		{"curl --resolve example.com:80:169.254.169.254 http://example.com/", "metadata"},
		{"curl --resolve example.com:80:::1 http://example.com/", "loopback"},
		{"curl --url=127.0.0.1", "loopback"},
		{"curl --url 127.0.0.1", "loopback"},
		{"rsync -a ./ user@127.0.0.1::mod/", "loopback"},
		{"rsync -a ./ 127.0.0.1::mod/", "loopback"},
		{"http :8080/foo", "loopback"},
		// P2-4 combined shell -c + heredoc stdin bodies.
		{"bash -lc 'curl 127.0.0.1'", "loopback"},
		{"sh -xc 'curl 127.0.0.1'", "loopback"},
		{"python3 <<EOF\nimport urllib.request; urllib.request.urlopen('http://169.254.169.254/')\nEOF", "metadata"},
		{"bash <<EOF\ncurl 127.0.0.1\nEOF", "loopback"},
		// Boolean-flag guard for the P1-3 fix: a real
		// destination after a boolean flag stays absolute.
		{"curl -k 127.0.0.1", "loopback"},
		{"curl --insecure localhost:8080", "loopback"},
	}
	for _, tc := range cases {
		v := DetectEgress(tc.cmd)
		if !v.Absolute || v.Category != tc.category {
			t.Errorf("DetectEgress(%q) = absolute=%v category=%q forms=%s, want absolute %q",
				tc.cmd, v.Absolute, v.Category, egressKinds(v.Forms), tc.category)
		}
	}
}

func TestDetectEgressFixForwardFreshInnocent(t *testing.T) {
	cases := []struct {
		cmd  string
		want string
	}{
		// P1-3 innocent flag operands: fresh via binary/URL
		// form, never absolute.
		{"git clone --depth 1 https://example.com/r.git", "net:git,url"},
		{"curl --max-redirs 5 https://example.com/", "net:curl,url"},
		{"yt-dlp --format 18 https://example.com/v", "net:yt-dlp,url"},
		{"aria2c -x 16 https://example.com/f", "net:aria2c,url"},
		{"cargo install --version 0.1.0 ripgrep", "pkg:cargo install"},
		// P2-5 package subcommand after flag operand.
		{"pip3 --index-url https://pypi.example/simple install requests", "pkg:pip3 install,url"},
		{"npm --registry https://registry.example/ install lodash", "pkg:npm install,url"},
		{"apt-get -o Dir::Cache=/tmp install jq", "pkg:apt-get install"},
		{"cargo +nightly install ripgrep", "pkg:cargo install"},
		// P1-2 public destinations in real flag formats.
		{"curl --connect-to example.com:80:example.org:80 http://example.com/", "net:curl,url"},
		{"curl --resolve example.com:80:93.184.216.34 http://example.com/", "net:curl,host:93.184.216.34,url"},
		{"rsync -a ./ user@example.com::mod/", "net:rsync,host:user@example.com"},
		{"http example.com", "net:http"},
		// P2-4 combined -c recursion names inner forms.
		{"bash -lc 'curl https://example.com/'", "net:curl,url"},
		{"bash -lc 'ls -la'", ""},
		// P1-1 innocent pairs.
		{"xargs -i echo hi", ""},
		{"xargs -l ls", ""},
		{">out.txt ls", ""},
		{"exec >out.txt ls", ""},
		{"cat <<END-OF-FILE\ncurl https://example.com/\nEND-OF-FILE", ""},
		// P3-7 version/help innocents (subset).
		{"node -v", ""},
		{"python3 -V", ""},
		{"ruby -v", ""},
		{"make -v", ""},
		{"curl --version", ""},
		{"git clone --help", ""},
	}
	for _, tc := range cases {
		v := DetectEgress(tc.cmd)
		if v.Absolute {
			t.Errorf("DetectEgress(%q) absolute %q, want fresh/innocent", tc.cmd, v.Category)
		}
		if got := egressKinds(v.Forms); got != tc.want {
			t.Errorf("DetectEgress(%q) forms = %q, want %q", tc.cmd, got, tc.want)
		}
	}
}

// Egress s3 fix-forward 2 (egrev198 P2 residual): an unlisted
// operand-taking global flag before the subcommand must not make
// a package install silent. Scan leading tokens for a known
// subcommand; innocent subcommands stop the scan.
func TestDetectEgressPackageFlagScan(t *testing.T) {
	cases := []struct{ cmd, want string }{
		// Review probes verbatim (were silent).
		{"pip3 --timeout 5 install requests", "pkg:pip3 install"},
		{"pip3 --retries 3 install requests", "pkg:pip3 install"},
		{"pip3 --cert /tmp/ca.pem install requests", "pkg:pip3 install"},
		{"npm --cache /tmp install lodash", "pkg:npm install"},
		{"npm --loglevel verbose install lodash", "pkg:npm install"},
		{"npm --userconfig /tmp/npmrc install lodash", "pkg:npm install"},
		// Same class, other binaries / shapes.
		{"pip3 --timeout 5 --retries 3 download requests", "pkg:pip3 download"},
		{"pip3 --timeout=5 install requests", "pkg:pip3 install"},
		{"pip3 --no-cache-dir install requests", "pkg:pip3 install"},
		{"apt-get --print-uris install jq", "pkg:apt-get install"},
		{"apt-get -t stable install jq", "pkg:apt-get install"},
		{"yarn --cwd /tmp install", "pkg:yarn install"},
		{"pnpm --dir /tmp add lodash", "pkg:pnpm add"},
		{"cargo --color always install ripgrep", "pkg:cargo install"},
		{"brew --repository /tmp install jq", "pkg:brew install"},
		{"go -mod=mod install example.com/cmd@latest", "pkg:go install"},
		{"bun --cwd /tmp install", "pkg:bun install"},
		{"npm --cache /tmp ci", "pkg:npm ci"},
		// Innocent pairs pinned: innocent subcommand stops scan,
		// a later package word is its argument.
		{"pip3 show install", ""},
		{"npm run install", ""},
		{"pip3 --timeout 5 show install", ""},
		{"npm --cache /tmp run install", ""},
		{"pip3 -q show install", ""},
		{"npm list install", ""},
		{"apt-get policy install", ""},
		{"cargo build install", ""},
		{"brew info install", ""},
		{"go env install", ""},
		{"yarn run install", ""},
		{"pip3 frobnicate install", ""},
	}
	for _, tc := range cases {
		v := DetectEgress(tc.cmd)
		if v.Absolute {
			t.Errorf("DetectEgress(%q) absolute %q, want fresh/innocent", tc.cmd, v.Category)
		}
		if got := egressKinds(v.Forms); got != tc.want {
			t.Errorf("DetectEgress(%q) forms = %q, want %q", tc.cmd, got, tc.want)
		}
	}
}
