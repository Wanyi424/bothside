package system

import (
	"slices"
	"testing"
)

func TestParseFirewallRule(t *testing.T) {
	r := ParseFirewallRule(`v2.33|Action=Allow|Active=TRUE|Dir=In|Protocol=6|Profile=Private|LPort=22|LA4=100.64.0.1|RA4=100.64.0.2|App=%SystemRoot%\system32\OpenSSH\sshd.exe|Name=OpenSSH SSH Server (sshd)|`)
	if !r.Exists || !r.Enabled || !slices.Equal(r.Remote, []string{"100.64.0.2"}) || !slices.Equal(r.Ports, []string{"22"}) {
		t.Fatalf("%+v", r)
	}
	if r.Program != `%SystemRoot%\system32\OpenSSH\sshd.exe` {
		t.Fatalf("program %q", r.Program)
	}

	any := ParseFirewallRule(`v2.33|Action=Allow|Active=FALSE|Dir=In|Protocol=6|LPort=27820|Name=x|`)
	if any.Enabled || !slices.Equal(any.Remote, []string{"Any"}) {
		t.Fatalf("%+v", any)
	}
}
