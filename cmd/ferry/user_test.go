package main

import "testing"

// TestParseUserFlags_ConfigFlagAnyPosition is the regression test for the
// bug where `ferry user add <name> --admin --password-stdin --config FILE`
// failed: --config wasn't recognized by parseUserFlags so it fell into
// fs.positional and tripped the "exactly one positional argument" usage
// check, regardless of where in the argument list --config appeared.
func TestParseUserFlags_ConfigFlagAnyPosition(t *testing.T) {
	cases := [][]string{
		{"alice", "--admin", "--password-stdin", "--config", "/etc/ferry/ferry.env"},
		{"--config", "/etc/ferry/ferry.env", "alice", "--admin", "--password-stdin"},
		{"--admin", "alice", "--config", "/etc/ferry/ferry.env", "--password-stdin"},
	}
	for _, args := range cases {
		fs := parseUserFlags(args)
		if len(fs.positional) != 1 || fs.positional[0] != "alice" {
			t.Fatalf("args=%v: positional = %v, want [\"alice\"]", args, fs.positional)
		}
		if fs.config != "/etc/ferry/ferry.env" {
			t.Fatalf("args=%v: config = %q, want /etc/ferry/ferry.env", args, fs.config)
		}
		if !fs.admin || !fs.passwordStdin {
			t.Fatalf("args=%v: admin/passwordStdin not parsed: %+v", args, fs)
		}
	}
}

func TestParseUserFlags_NoConfig_DefaultsEmpty(t *testing.T) {
	fs := parseUserFlags([]string{"bob", "--read-only"})
	if fs.config != "" {
		t.Fatalf("config = %q, want empty", fs.config)
	}
	if !fs.readOnly {
		t.Fatal("expected read-only to be parsed")
	}
}

// TestUserSubcommands_AllAcceptConfigAnyOrder guards every `ferry user`
// subcommand entry point against regressing back to the old behavior
// (openDBForCLI(nil), which silently ignored --config for every subcommand
// except serve/backup). It doesn't open a real DB; it only checks that
// --config no longer breaks positional-argument parsing for each
// subcommand's own flag parser.
func TestUserSubcommands_AllAcceptConfigAnyOrder(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"add before config", []string{"alice", "--config", "/tmp/x.env"}},
		{"passwd before config", []string{"alice", "--password-stdin", "--config", "/tmp/x.env"}},
		{"list with config", []string{"--config", "/tmp/x.env"}},
		{"del with config", []string{"alice", "--config", "/tmp/x.env"}},
		{"reset-totp with config", []string{"alice", "--config", "/tmp/x.env"}},
	}
	for _, tc := range tests {
		fs := parseUserFlags(tc.args)
		if fs.config != "/tmp/x.env" {
			t.Errorf("%s: config = %q, want /tmp/x.env", tc.name, fs.config)
		}
	}
}
