package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const program = `C:\Programs\Cosmic\cosmic.exe`

// computer is one with nothing on it but empty folders.
func computer(t *testing.T) (*Apps, Places) {
	root := t.TempDir()
	places := Places{Home: filepath.Join(root, "home"), Roaming: filepath.Join(root, "roaming"), Local: filepath.Join(root, "local")}
	t.Setenv("PATH", "")
	return NewApps(filepath.Join(root, "agent"), program, places), places
}

func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, file string) string {
	t.Helper()
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestFindsOnlyWhatIsThere(t *testing.T) {
	a, places := computer(t)
	if found := a.List(); len(found) != 0 {
		t.Errorf("got %+v", found)
	}
	if a.SetUp("cursor") == nil || a.SetUp("netscape") == nil {
		t.Error("an app that is not there was set up")
	}
	put(t, filepath.Join(places.Home, ".cursor", "other.json"), "{}")
	if found := a.List(); len(found) != 1 || found[0].ID != "cursor" || found[0].SetUp {
		t.Errorf("got %+v", found)
	}
}

func TestKeepsTheOtherSettings(t *testing.T) {
	a, places := computer(t)
	file := filepath.Join(places.Home, ".gemini", "settings.json")
	const before = "{\n  // mine\n  \"theme\": \"dark\",\n  \"mcpServers\": {\n    \"other\": { \"command\": \"x\" }\n  },\n}\n"
	put(t, file, before)
	for range 2 {
		if err := a.SetUp("gemini"); err != nil {
			t.Fatal(err)
		}
	}
	after := get(t, file)
	for _, part := range []string{"// mine", `"theme": "dark"`, `"other": { "command": "x" }`, `"--mcp=gemini"`} {
		if !strings.Contains(after, part) {
			t.Errorf("%s is missing in %s", part, after)
		}
	}
	if strings.Count(after, "cosmic.exe") != 1 || strings.Contains(after, `"type"`) {
		t.Error(after)
	}
	if !a.List()[0].SetUp {
		t.Error("it is not set up")
	}
	if err := a.Disconnect("gemini"); err != nil || a.List()[0].SetUp {
		t.Error("it is still set up:", err)
	}
	if after := get(t, file); strings.Contains(after, "cosmic") || !strings.Contains(after, "// mine") || !strings.Contains(after, "other") {
		t.Error(after)
	}
	if err := a.Disconnect("gemini"); err != nil {
		t.Error("a second time:", err)
	}
}

func TestLeavesBrokenSettingsAlone(t *testing.T) {
	a, places := computer(t)
	file := filepath.Join(places.Home, ".cursor", "mcp.json")
	for _, broken := range []string{`{"mcpServers": `, `[]`, `{"mcpServers": []}`} {
		put(t, file, broken)
		if err := a.SetUp("cursor"); err == nil || !strings.Contains(err.Error(), "by hand") {
			t.Errorf("%s gave %v", broken, err)
		}
		if after := get(t, file); after != broken {
			t.Errorf("%s became %s", broken, after)
		}
	}
}

func TestMakesNewSettings(t *testing.T) {
	a, places := computer(t)
	file := filepath.Join(places.Home, ".copilot", "mcp-config.json")
	put(t, file, "\xef\xbb\xbf\n")
	if err := a.SetUp("copilot"); err != nil {
		t.Fatal(err)
	}
	var settings struct{ McpServers map[string]server }
	if err := json.Unmarshal([]byte(get(t, file)), &settings); err != nil {
		t.Fatal(err)
	}
	got := settings.McpServers["cosmic"]
	if got.Type != "stdio" || got.Command != program || !slices.Equal(got.Args, []string{"--mcp=copilot"}) {
		t.Errorf("got %+v", got)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(file), ".cosmic-*")); len(left) != 0 {
		t.Error("left behind:", left)
	}
}

func TestClaudeCanBeAPackage(t *testing.T) {
	a, places := computer(t)
	outside := filepath.Join(places.Roaming, "Claude", "claude_desktop_config.json")
	inside := filepath.Join(places.Local, "Packages", "Claude_abc", "LocalCache", "Roaming", "Claude", "claude_desktop_config.json")
	put(t, outside, "{}")
	put(t, inside, "{}")
	if err := a.SetUp("claude"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(get(t, outside), "--mcp=claude") || !strings.Contains(get(t, inside), "--mcp=claude") {
		t.Error("one of them was forgotten")
	}
	put(t, inside, "{}")
	if a.List()[0].SetUp {
		t.Error("half of it is not enough")
	}
}

func TestCommandsAddThemselves(t *testing.T) {
	a, places := computer(t)
	calls := []string{}
	real := run
	t.Cleanup(func() { run = real })
	run = func(program string, arguments ...string) error {
		calls = append(calls, program+" "+strings.Join(arguments, " "))
		return nil
	}
	put(t, filepath.Join(places.Home, ".local", "bin", "claude.exe"), "")
	put(t, filepath.Join(places.Roaming, "npm", "codex.cmd"), "")
	for _, id := range []string{"claude-code", "codex"} {
		if err := a.SetUp(id); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"claude mcp remove -s user cosmic",
		"claude mcp add -s user cosmic -- " + program + " --mcp=claude-code",
		"codex mcp remove cosmic",
		"codex mcp add cosmic -- " + program + " --mcp=codex",
	}
	if !slices.Equal(calls, want) {
		t.Errorf("got %q", calls)
	}
	put(t, filepath.Join(places.Home, ".claude.json"), `{"mcpServers":{"cosmic":{"command":"c:/programs/cosmic/COSMIC.exe"}}}`)
	put(t, filepath.Join(places.Home, ".codex", "config.toml"), "[mcp_servers.cosmic]\ncommand = 'C:\\Old\\cosmic.exe'\n")
	list := a.List()
	if len(list) != 2 || !list[0].SetUp || list[1].SetUp {
		t.Errorf("got %+v", list)
	}
	saw(a.folder, "claude-code")
	saw(a.folder, "../escape")
	if seen := a.List()[0].Seen; time.Since(time.UnixMilli(seen)) > time.Minute {
		t.Error("it was not seen:", seen)
	}
	if err := a.Disconnect("claude-code"); err != nil || a.List()[0].Seen != 0 {
		t.Error("it is remembered:", err)
	}
}

func TestNames(t *testing.T) {
	for _, one := range []struct{ name, title, app, want string }{
		{"claude-code", "", "", "Claude Code"},
		{"Claude-AI", "x", "claude", "Claude"},
		{"something", "", "cursor", "Cursor"},
		{"my-agent", "My Agent", "", "My Agent"},
		{"a\nb\x00 c", "", "", "a b c"},
		{strings.Repeat("é", 60), "", "", strings.Repeat("é", 39) + "…"},
		{"", " ", "", "An AI agent"},
	} {
		if got := nameOf(one.name, one.title, one.app); got != one.want {
			t.Errorf("%+v is %q", one, got)
		}
	}
	if app, yes := Started([]string{"--mcp=codex"}); !yes || app != "codex" {
		t.Error("it is not known:", app)
	}
	for _, args := range [][]string{nil, {"--hidden"}, {"--mcpx"}, {"a", "--mcp"}} {
		if _, yes := Started(args); yes {
			t.Error("taken for an agent:", args)
		}
	}
}
