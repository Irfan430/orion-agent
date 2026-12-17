package security

import (
	"testing"

	"github.com/irfan/orion/internal/accessmode"
)

// P0-5 (r215, strings only, never executed): in full mode most
// denylist hits lift out of the hard block (the gate then asks
// fresh — see permissions tests); only named catastrophic
// exceptions stay hard-blocked. Default/zero/bogus unchanged.
func TestDenylistFullLifted(t *testing.T) {
	lifted := []string{
		"ssh example.com",
		"scp /tmp/a example.com:/tmp/a",
		"systemctl restart orion",
		"service nginx restart",
		"dd if=/tmp/a of=/tmp/b",
		"shred /tmp/secret.txt",
		"rm -rf ~/workspace/build",
		"rm -rf /tmp/build",
		"echo key >> ~/.ssh/authorized_keys",
		"echo x > /etc/cron.d/job",
		"cat /proc/1/environ",
		"sh -c 'ls'",
		"bash /tmp/script.sh",
		"nc example.com 80",
		"reboot",
		"chmod 777 /tmp/f",
		"cp /tmp/x /etc/cron.d/x",
		"find /tmp/build -delete",
		"find /tmp -exec rm -rf {} +",
		"find /tmp -exec chmod 777 {} +",
		"kill -9 1",
		"killall worker",
		"sudo -i",
		"useradd bob",
		"iptables -L",
		"mount /dev/sdb1 /mnt/usb",
		"python3 -c \"import shutil; shutil.rmtree('/tmp/build')\"",
		"python3 -c \"import os; os.system('dd if=/tmp/a of=/tmp/b')\"",
		"tee /etc/cron.d/job < /tmp/job",
		"cryptsetup luksOpen /dev/sdb1 vault",
	}
	for _, cmd := range lifted {
		if IsBlockedCommandMode(cmd, accessmode.Full) {
			t.Errorf("full: %q must lift to approval-gated, not hard-block", cmd)
		}
		for _, mode := range []accessmode.Mode{accessmode.Default, "", "bogus"} {
			if !IsBlockedCommandMode(cmd, mode) {
				t.Errorf("mode %q: %q must stay hard-blocked (default unchanged)", mode, cmd)
			}
		}
		if !IsBlockedCommand(cmd) {
			t.Errorf("legacy IsBlockedCommand %q must stay default-blocked", cmd)
		}
	}
}

func TestDenylistFullCatastrophicStaysBlocked(t *testing.T) {
	catastrophic := []string{
		"rm -rf /",
		"rm -rf /*",
		"rm -rf ~",
		"rm -rf $HOME",
		"rm -rf /etc",
		"rm -rf /etc/*",
		"rm -rf /home",
		"rm --no-preserve-root -rf /tmp/x",
		"sudo rm -rf /",
		"x=rm; $x -rf /",
		"eval 'rm -rf /'",
		"mkfs.ext4 /dev/sda1",
		"wipefs -a /dev/sda",
		"blkdiscard /dev/sda",
		"fdisk /dev/sda",
		"dd if=/dev/zero of=/dev/sda",
		"shred /dev/sda",
		"echo x > /dev/sda",
		"find / -delete",
		"find / -exec rm -rf {} +",
		"busybox rm -rf /",
		"sh -c 'rm -rf /'",
		"d=/dev/sda; dd if=/tmp/a of=$d",
		"d=/; rm -rf $d",
		":(){ :|:& };:",
		"python3 -c \"import shutil; shutil.rmtree('/')\"",
		"python3 -c \"import os; os.system('rm -rf /')\"",
	}
	for _, cmd := range catastrophic {
		for _, mode := range []accessmode.Mode{accessmode.Full, accessmode.Default, "", "bogus"} {
			if !IsBlockedCommandMode(cmd, mode) {
				t.Errorf("mode %q: catastrophic %q must stay hard-blocked", mode, cmd)
			}
		}
	}
}

func TestDenylistFullArgvAndScriptScan(t *testing.T) {
	if IsBlockedArgvMode([]string{"ssh", "example.com"}, accessmode.Full) {
		t.Error("full argv ssh must lift")
	}
	if !IsBlockedArgvMode([]string{"ssh", "example.com"}, accessmode.Default) {
		t.Error("default argv ssh must stay blocked")
	}
	if !IsBlockedArgvMode([]string{"rm", "-rf", "/"}, accessmode.Full) {
		t.Error("full argv rm -rf / must stay blocked")
	}
	if s := ScanScriptBytes("dd if=/tmp/a of=/tmp/b\n", "shell", accessmode.Full); s.Blocked {
		t.Error("full shell script dd-to-file must not scan-blocked")
	}
	if s := ScanScriptBytes("dd if=/tmp/a of=/tmp/b\n", "shell", accessmode.Default); !s.Blocked {
		t.Error("default shell script dd must stay scan-blocked")
	}
	if s := ScanScriptBytes("dd if=/dev/zero of=/dev/sda\n", "shell", accessmode.Full); !s.Blocked {
		t.Error("full shell script dd-to-device must stay scan-blocked")
	}
	if s := ScanScriptBytes("rm -rf /tmp/build\n", "make", accessmode.Full); s.Blocked {
		t.Error("full make script rm -rf subdir must not scan-blocked")
	}
	if s := ScanScriptBytes("rm -rf /\n", "make", accessmode.Full); !s.Blocked {
		t.Error("full make script rm -rf / must stay scan-blocked")
	}
}
