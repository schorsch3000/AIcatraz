// SPDX-License-Identifier: GPL-3.0-only

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func userSetup(t *testing.T, user, project string) (home, cfgPath string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", "")
	home = t.TempDir()
	if user != "" {
		p := UserConfigPath(home)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(user), 0o644)
	}
	proj := t.TempDir()
	cfgPath = filepath.Join(proj, "aicatraz.yaml")
	os.WriteFile(cfgPath, []byte(project), 0o644)
	return home, cfgPath
}

func TestUserConfigPath(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	if got := UserConfigPath("/home/u"); got != "/home/u/.config/aicatraz/config.yaml" {
		t.Error(got)
	}
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if got := UserConfigPath("/home/u"); got != "/xdg/aicatraz/config.yaml" {
		t.Error(got)
	}
	t.Setenv("XDG_CONFIG_HOME", "relative")
	if got := UserConfigPath("/home/u"); got != "/home/u/.config/aicatraz/config.yaml" {
		t.Error(got)
	}
}

func TestUserConfigFillsWhatTheProjectLeavesOut(t *testing.T) {
	home, path := userSetup(t, `
approval: {timeout: 30s, idle: 8s}
bar: {theme: nord, symbol: "!", symbol_width: 1}
limits: {memory: 4g}
env: {static: {EDITOR: vim}}
network:
  default: ask
canary: {action: warn}
`, `
volumes: [".:rw"]
approval: {timeout: 3m}
bar: {fg: white}
`)
	cfg, ps, err := Load(path, Options{Home: home})
	if err != nil || HasErrors(ps) {
		t.Fatalf("%v %+v", err, ps)
	}
	a := cfg.Approval
	if a.TimeoutOrDefault() != 3*time.Minute || a.IdleOrDefault() != 8*time.Second || a.GuardOrDefault() != DefaultApprovalGuard {
		t.Errorf("approval: timeout %v idle %v guard %v", a.TimeoutOrDefault(), a.IdleOrDefault(), a.GuardOrDefault())
	}
	if cfg.Bar.Theme != "nord" || cfg.Bar.FG != "white" || cfg.Bar.SymbolOrDefault() != "!" || cfg.Bar.SymbolWidthOrDefault() != 1 {
		t.Errorf("bar: %+v", cfg.Bar)
	}
	if cfg.Limits.Memory != "4g" || cfg.Env.Static["EDITOR"] != "vim" || cfg.Canary.ActionOrDefault() != "warn" {
		t.Errorf("limits/env/canary: %+v %+v %+v", cfg.Limits, cfg.Env, cfg.Canary)
	}
	if cfg.NetworkMode() != NetFiltered {
		t.Errorf("network mode %v", cfg.NetworkMode())
	}
}

func TestProjectNetworkSectionReplacesTheUsers(t *testing.T) {
	home, path := userSetup(t, "network: {default: ask}\n", "volumes: [\".:rw\"]\nnetwork: off\n")
	cfg, ps, err := Load(path, Options{Home: home})
	if err != nil || HasErrors(ps) {
		t.Fatalf("%v %+v", err, ps)
	}
	if cfg.NetworkMode() != NetOff {
		t.Errorf("an explicit `network: off` must win, got %v", cfg.NetworkMode())
	}
}

func TestUserConfigRefusesWhatBelongsToTheProject(t *testing.T) {
	for _, key := range []string{"volumes: [\"/:rw\"]", "sudo: true", "image: debian:13", "ports: [80]", "project: {id: x}", "rules: []"} {
		home, path := userSetup(t, key+"\n", "volumes: [\".:rw\"]\n")
		_, _, err := Load(path, Options{Home: home})
		if err == nil || !strings.Contains(err.Error(), "belongs in the project") {
			t.Errorf("%s: %v", key, err)
		}
	}
}

func TestUserConfigProblemsNameTheUserFile(t *testing.T) {
	home, path := userSetup(t, "approval: {idle: soon}\n", "volumes: [\".:rw\"]\n")
	_, _, err := Load(path, Options{Home: home})
	if err == nil || !strings.Contains(err.Error(), "config.yaml") || !strings.Contains(err.Error(), "idle") {
		t.Errorf("%v", err)
	}
	home, path = userSetup(t, "approvall: {}\n", "volumes: [\".:rw\"]\n")
	if _, _, err = Load(path, Options{Home: home}); err == nil {
		t.Error("an unknown key in the user config must be an error")
	}
}

func TestNoUserConfigIsFine(t *testing.T) {
	home, path := userSetup(t, "", "volumes: [\".:rw\"]\n")
	cfg, ps, err := Load(path, Options{Home: home})
	if err != nil || HasErrors(ps) || cfg.Approval.IdleOrDefault() != DefaultApprovalIdle || cfg.NetworkMode() != NetOff {
		t.Errorf("%v %+v", err, ps)
	}
}

func TestApprovalIdleAndGuardAreChecked(t *testing.T) {
	for text, bad := range map[string]bool{
		"approval: {idle: 0}":      false,
		"approval: {idle: 5s}":     false,
		"approval: {idle: 11m}":    true,
		"approval: {idle: -1s}":    true,
		"approval: {guard: 500ms}": false,
		"approval: {guard: 10ms}":  true,
		"approval: {guard: 1m}":    true,
		"approval: {guard: x}":     true,
	} {
		_, ps := Parse([]byte("volumes: [\".:rw\"]\n"+text+"\n"), Options{Home: "/h", Dir: "/d"})
		if HasErrors(ps) != bad {
			t.Errorf("%s: problems %+v", text, ps)
		}
	}
}

func TestBarSymbol(t *testing.T) {
	var b BarStyle
	if b.SymbolOrDefault() != "⚠️" || b.SymbolWidthOrDefault() != 2 {
		t.Errorf("defaults: %q %d", b.SymbolOrDefault(), b.SymbolWidthOrDefault())
	}
	for text, bad := range map[string]bool{
		"bar: {symbol: \"🔔\"}":                  false,
		"bar: {symbol: \"\"}":                   false,
		"bar: {symbol: \"⚠\", symbol_width: 1}": false,
		"bar: {symbol_width: 5}":                true,
		"bar: {symbol_width: -1}":               true,
		"bar: {symbol: \"123456789\"}":          true,
		"bar: {symbol: \"a\\tb\"}":              true,
	} {
		_, ps := Parse([]byte("volumes: [\".:rw\"]\n"+text+"\n"), Options{Home: "/h", Dir: "/d"})
		if HasErrors(ps) != bad {
			t.Errorf("%s: problems %+v", text, ps)
		}
	}
	cfg, _ := Parse([]byte("bar: {symbol: \"\"}\n"), Options{Home: "/h", Dir: "/d"})
	if cfg.Bar.SymbolOrDefault() != "" || cfg.Bar.SymbolWidthOrDefault() != 0 {
		t.Error("an empty symbol means no symbol")
	}
}

func TestUserCopyValidation(t *testing.T) {
	cfg, problems := Parse([]byte("copy:\n  - {from: ~/a, to: x/y}\n  - {from: ~/a, to: ../z}\n  - {from: ~/a, to: x/y}\n"), Options{Home: "/h", Dir: "/h/.config/aicatraz"})
	if cfg == nil {
		t.Fatal("nil config")
	}
	if len(cfg.CopyFiles) != 1 || cfg.CopyFiles[0].From != "/h/a" || cfg.CopyFiles[0].To != "x/y" {
		t.Fatalf("copy files: %+v", cfg.CopyFiles)
	}
	errs := 0
	for _, p := range problems {
		if p.Severity == Error {
			errs++
		}
	}
	if errs != 2 {
		t.Fatalf("want 2 errors (escape, duplicate), got %v", problems)
	}
}

func TestUserCopyIntoDirectory(t *testing.T) {
	cfg, problems := Parse([]byte("copy:\n  - {from: /foo/bar/baz, to: ./foo/}\n  - {from: ~/rc, to: ./}\n  - {from: /foo/q, to: ../}\n"), Options{Home: "/h", Dir: "/h/.config/aicatraz"})
	if len(problems) != 1 {
		t.Fatalf("problems: %v", problems)
	}
	if len(cfg.CopyFiles) != 2 || cfg.CopyFiles[0].To != "foo/baz" || cfg.CopyFiles[1].To != "rc" {
		t.Fatalf("copy files: %+v", cfg.CopyFiles)
	}
}

func TestUserSetupFillsInAndProjectReplaces(t *testing.T) {
	home, path := userSetup(t, "setup: [a, b]\n", "volumes: [\".:rw\"]\n")
	cfg, ps, err := Load(path, Options{Home: home})
	if err != nil || HasErrors(ps) {
		t.Fatalf("%v %+v", err, ps)
	}
	if strings.Join(cfg.Setup, ",") != "a,b" {
		t.Errorf("user setup not applied: %v", cfg.Setup)
	}
	home, path = userSetup(t, "setup: [a, b]\n", "volumes: [\".:rw\"]\nsetup: [c]\n")
	if cfg, _, _ = Load(path, Options{Home: home}); strings.Join(cfg.Setup, ",") != "c" {
		t.Errorf("project setup must replace the user's: %v", cfg.Setup)
	}
}

func TestSetupRefusesEmptyEntry(t *testing.T) {
	_, ps := Parse([]byte("volumes: [\"/tmp:rw\"]\nsetup: [\" \"]\n"), Options{Home: "/home/u"})
	if !HasErrors(ps) {
		t.Error("an empty setup entry must be an error")
	}
}

func TestClaudeTokenComesFromTheUserConfig(t *testing.T) {
	const user = "agent: {claude_token: sk-ant-oat01-abc}\n"
	home, path := userSetup(t, user, "volumes: [\".:rw\"]\nagent: {tool: claude}\n")
	os.Chmod(UserConfigPath(home), 0o600)
	cfg, ps, err := Load(path, Options{Home: home})
	if err != nil || HasErrors(ps) {
		t.Fatalf("%v %+v", err, ps)
	}
	if got := cfg.Agent.TokenFor("claude"); got != "sk-ant-oat01-abc" {
		t.Errorf("on by default: %q", got)
	}
	if got := cfg.Agent.TokenFor("opencode"); got != "" {
		t.Errorf("only claude gets it: %q", got)
	}

	home, path = userSetup(t, user, "volumes: [\".:rw\"]\nagent: {use_token: false}\n")
	os.Chmod(UserConfigPath(home), 0o600)
	if cfg, _, _ = Load(path, Options{Home: home}); cfg.Agent.TokenFor("claude") != "" {
		t.Error("use_token: false in the project must turn it off")
	}
}

func TestClaudeTokenNeedsAPrivateUserConfig(t *testing.T) {
	home, path := userSetup(t, "agent: {claude_token: sk-ant-oat01-abc}\n", "volumes: [\".:rw\"]\n")
	os.Chmod(UserConfigPath(home), 0o640)
	if _, _, err := Load(path, Options{Home: home}); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Errorf("%v", err)
	}
}

func TestClaudeTokenIsRefusedInTheProject(t *testing.T) {
	home, path := userSetup(t, "", "volumes: [\".:rw\"]\nagent:\n  claude_token: sk-ant-oat01-abc\n")
	cfg, ps, err := Load(path, Options{Home: home})
	if err != nil || !HasErrors(ps) || cfg.Agent.ClaudeToken != "" {
		t.Errorf("%v %+v %q", err, ps, cfg.Agent.ClaudeToken)
	}
	if ps[len(ps)-1].Line != 3 || ps[len(ps)-1].Path != "agent.claude_token" {
		t.Errorf("%+v", ps)
	}
}
