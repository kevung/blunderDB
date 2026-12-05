package cli

import (
	"strings"
	"testing"
)

func TestCLI_Completion(t *testing.T) {
	cases := []struct {
		args []string
		want []string // markers of the generated script; nil means an error
	}{
		{[]string{"bash"}, []string{"complete -F _blunderdb_completions blunderdb", " import "}},
		{[]string{"zsh"}, []string{"#compdef blunderdb blunderDB"}},
		{[]string{"fish"}, []string{"complete -c blunderdb"}},
		{[]string{"powershell"}, nil},
		{nil, nil},
		{[]string{"bash", "zsh"}, nil},
	}
	for _, tc := range cases {
		cli := &CLI{db: NewDatabase()}
		var err error
		out := captureOut(t, cli, func() { err = cli.Run(append([]string{"completion"}, tc.args...)) })
		if tc.want == nil {
			if err == nil {
				t.Errorf("completion %v: expected an error", tc.args)
			}
			continue
		}
		if err != nil {
			t.Fatalf("completion %v: %v", tc.args, err)
		}
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("completion %v lacks %q:\n%s", tc.args, w, out)
			}
		}
	}
}

// commandNames must stay in sync with handlers() by construction (it reads
// it directly), so every registered command, including completion itself,
// must show up in every generated script.
func TestCommandNames_IncludesEveryHandler(t *testing.T) {
	t.Parallel()
	cli := &CLI{}
	names := cli.commandNames()
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	for name := range cli.handlers() {
		if !set[name] {
			t.Errorf("commandNames() is missing handler %q", name)
		}
	}
	for _, headless := range []string{"serve", "call", "migrate"} {
		if !set[headless] {
			t.Errorf("commandNames() is missing headless command %q", headless)
		}
	}
}
