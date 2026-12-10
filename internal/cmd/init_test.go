package cmd

import (
	"strings"
	"testing"
)

func TestInjectSection_EmptyFile(t *testing.T) {
	result, inserted := injectSection("", false)
	if !inserted {
		t.Fatal("expected inserted=true for empty file")
	}
	if !strings.Contains(result, sectionHeader) {
		t.Error("result missing section header")
	}
	if !strings.Contains(result, sectionEnd) {
		t.Error("result missing end marker")
	}
}

func TestInjectSection_FileWithNoSection(t *testing.T) {
	existing := "# My Project\n\nSome notes.\n"
	result, inserted := injectSection(existing, false)
	if !inserted {
		t.Fatal("expected inserted=true")
	}
	if !strings.HasPrefix(result, existing) {
		t.Error("existing content should be preserved at top")
	}
	if !strings.Contains(result, sectionHeader) {
		t.Error("result missing section header")
	}
}

func TestInjectSection_FileWithExistingSection(t *testing.T) {
	existing := "# My Project\n\n" + injectedLocal + "\n\n## Other Section\n"
	result, inserted := injectSection(existing, false)
	if inserted {
		t.Fatal("expected inserted=false when section already present")
	}
	// Should still have one copy of the header
	count := strings.Count(result, sectionHeader)
	if count != 1 {
		t.Errorf("expected 1 copy of section header, got %d", count)
	}
	// Content after section should be preserved
	if !strings.Contains(result, "## Other Section") {
		t.Error("content after section should be preserved")
	}
}

func TestInjectSection_PreservesContentBefore(t *testing.T) {
	before := "# Agent Instructions\n\nDo stuff.\n"
	existing := before + "\n" + injectedLocal + "\n"
	result, inserted := injectSection(existing, false)
	if inserted {
		t.Fatal("expected inserted=false")
	}
	if !strings.HasPrefix(result, before) {
		t.Errorf("content before section not preserved\ngot: %q", result[:len(before)+20])
	}
}

func TestInjectSection_PreservesContentAfter(t *testing.T) {
	after := "\n## Other Section\n\nMore stuff.\n"
	existing := injectedLocal + "\n" + after
	result, _ := injectSection(existing, false)
	if !strings.HasSuffix(strings.TrimRight(result, "\n"), strings.TrimRight(after, "\n")) {
		t.Errorf("content after section not preserved\nresult: %q", result)
	}
}

func TestInjectSection_MissingEndMarker(t *testing.T) {
	// BEGIN present but END missing — should replace to EOF
	existing := "# Notes\n\n" + sectionHeader + "\n\nSome stale content.\n"
	result, inserted := injectSection(existing, false)
	if inserted {
		t.Fatal("expected inserted=false when header found")
	}
	if !strings.Contains(result, sectionEnd) {
		t.Error("result should contain end marker after replacement")
	}
	if strings.Contains(result, "Some stale content.") {
		t.Error("stale content should have been replaced")
	}
}

func TestInjectSection_IdempotentContent(t *testing.T) {
	first, _ := injectSection("", false)
	second, _ := injectSection(first, false)
	if first != second {
		t.Error("second injection should produce identical output")
	}
}

func TestInjectedContentUsesValidPriorityRange(t *testing.T) {
	for name, content := range map[string]string{"local": injectedLocal, "server": injectedServer} {
		if !strings.Contains(content, "0=critical, 1=high, 2=normal (default), 3=low") {
			t.Fatalf("%s injected guidance missing valid priority range", name)
		}
		if strings.Contains(content, "4=backlog") {
			t.Fatalf("%s injected guidance advertises unsupported priority 4", name)
		}
	}
}

// The server ignores a client-supplied author (internal/server/authz.go) and
// tt sync is local-only, so the local wording must never reach a server repo.
func TestInjectSection_ServerModeGuidance(t *testing.T) {
	result, inserted := injectSection("", true)
	if !inserted {
		t.Fatal("expected inserted=true for empty file")
	}
	if !strings.Contains(result, sectionHeader) || !strings.Contains(result, sectionEnd) {
		t.Fatal("server section missing header or end marker")
	}
	if strings.Contains(result, "local SQLite database") {
		t.Error("server section claims tasks live in a local SQLite database")
	}
	if strings.Contains(result, "Always pass") {
		t.Error("server section tells agents to pass --author, which the server ignores")
	}
	if strings.Contains(result, "tt sync pull") {
		t.Error("server section advertises tt sync, which is local-only")
	}
	for _, want := range []string{"tt whoami", "stamps authorship from your API key", "unavailable while this repo points at a server", "tt claim <id> --as <handle>"} {
		if !strings.Contains(result, want) {
			t.Errorf("server section missing %q", want)
		}
	}
}

func TestInjectSection_ServerModeReplacesLocalSection(t *testing.T) {
	existing := "# My Project\n\n" + injectedLocal + "\n\n## Other Section\n"
	result, inserted := injectSection(existing, true)
	if inserted {
		t.Fatal("expected inserted=false when section already present")
	}
	if n := strings.Count(result, sectionHeader); n != 1 {
		t.Errorf("expected 1 copy of section header, got %d", n)
	}
	if strings.Contains(result, "local SQLite database") {
		t.Error("stale local guidance survived a server-mode re-injection")
	}
	if !strings.Contains(result, "## Other Section") {
		t.Error("content after section not preserved")
	}
}

func TestInjectSection_ServerModeIdempotent(t *testing.T) {
	first, _ := injectSection("", true)
	second, _ := injectSection(first, true)
	if first != second {
		t.Error("second server-mode injection should produce identical output")
	}
}

func TestInitServerProject(t *testing.T) {
	cases := []struct {
		name              string
		envSrv, envProj   string
		flagSrv, flagProj string
		wantSrv, wantProj string
	}{
		{"flags win over env", "https://env", "envp", "https://flag", "flagp", "https://flag", "flagp"},
		{"env used when no flags", "https://env", "envp", "", "", "https://env", "envp"},
		{"env needs both", "https://env", "", "", "", "", ""},
		{"partial flag is left for the caller to reject", "https://env", "envp", "https://flag", "", "https://flag", ""},
		{"nothing set", "", "", "", "", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("TT_SERVER", c.envSrv)
			t.Setenv("TT_PROJECT", c.envProj)
			srv, proj := initServerProject(c.flagSrv, c.flagProj)
			if srv != c.wantSrv || proj != c.wantProj {
				t.Errorf("got (%q, %q), want (%q, %q)", srv, proj, c.wantSrv, c.wantProj)
			}
		})
	}
}
