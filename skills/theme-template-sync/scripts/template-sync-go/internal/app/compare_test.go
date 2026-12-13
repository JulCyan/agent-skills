package app

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"theme-template-sync/internal/adapter"
)

func TestCompareLocalScopes(t *testing.T) {
	t.Parallel()
	const source = `/* sample */{"sections":{"hero":{"custom_css":["new"],"title":"source text"}},"order":["hero"]}`
	const target = `{"sections":{"hero":{"custom_css":["old"],"title":"target text"},"extra":{}},"order":["hero","extra"]}`
	const css = "sections.hero.custom_css[0]"
	for _, tc := range []struct {
		name    string
		source  string
		flags   []string
		changed []string
		removed []string
		order   bool
	}{
		{"whole", source, nil, []string{css, "sections.hero.title"}, []string{"sections.extra"}, true},
		{"section", source, []string{"--mode", "section", "--section", "hero"}, []string{css, "sections.hero.title"}, nil, false},
		{"field", source, []string{"--mode", "field", "--section", "hero", "--field", "custom_css"}, []string{css}, nil, false},
		{"outside scope", strings.Replace(source, "new", "old", 1), []string{"--mode", "field", "--section", "hero", "--field", "custom_css"}, nil, nil, false},
		{"order only", strings.Replace(target, `"hero","extra"`, `"extra","hero"`, 1), nil, nil, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			caller := t.TempDir()
			writeLocalTemplate(t, caller, "first.jsonc", tc.source)
			file := writeLocalTemplate(t, caller, "second.json", target)
			args := []string{"compare", "--source-file", "first.jsonc", "--target-file", file}
			var out, diag bytes.Buffer
			fake := adapter.NewFakeAdapter()
			code := Run(t.Context(), append(args, tc.flags...), &out, &diag, Dependencies{CallerCWD: caller, Adapter: fake})
			if code != 0 || diag.Len() != 0 || len(fake.Calls()) != 0 {
				t.Fatalf("code=%d, diagnostics=%q, calls=%d", code, diag.String(), len(fake.Calls()))
			}
			var got struct {
				Command string
				Status  string
				Local   bool     `json:"local_only"`
				Changed []string `json:"changed_paths"`
				Removed []string `json:"removed_paths"`
				Order   bool     `json:"order_changed"`
				Removal bool     `json:"has_removal"`
			}
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := "DIFFERENCES"
			if !tc.order && len(tc.removed) == 0 && len(tc.changed) == 0 {
				want = "MATCH"
			}
			if !got.Local || got.Command != "compare" || got.Status != want || got.Order != tc.order ||
				got.Removal != (len(tc.removed) > 0) || !slices.Equal(got.Changed, tc.changed) || !slices.Equal(got.Removed, tc.removed) {
				t.Fatalf("unexpected comparison: %s", out.String())
			}
			for _, raw := range []string{"source text", "target text", "first.json", "second.json", "plan_path", "old", "new"} {
				if strings.Contains(out.String(), raw) {
					t.Fatal("unexpected raw output")
				}
			}
			if entries, err := os.ReadDir(caller); err != nil || len(entries) != 2 {
				t.Fatal("unexpected output files")
			}
			if b, err := os.ReadFile(file); err != nil || string(b) != target {
				t.Fatal("target changed")
			}
		})
	}
}

func TestCompareLocalSectionInsertion(t *testing.T) {
	t.Parallel()
	caller := t.TempDir()
	writeLocalTemplate(t, caller, "a.json", `{"sections":{"banner":{"text":"sample"}},"order":["banner"]}`)
	writeLocalTemplate(t, caller, "b.json", `{"sections":{"note":{}},"order":["note"]}`)
	var out bytes.Buffer
	code := Run(t.Context(), []string{
		"compare", "--source-file", "a.json", "--target-file", "b.json", "--mode", "section", "--section", "banner",
	}, &out, io.Discard, Dependencies{CallerCWD: caller})
	var result struct {
		Added   []string `json:"added_paths"`
		Order   bool     `json:"order_changed"`
		Removal bool     `json:"has_removal"`
	}
	if code != 0 || json.Unmarshal(out.Bytes(), &result) != nil || !result.Order || result.Removal ||
		!slices.Equal(result.Added, []string{"sections.banner"}) || strings.Contains(out.String(), "sample") {
		t.Fatalf("unexpected section insertion: %s", out.String())
	}
}

func TestCompareLocalRefusesInvalidRequests(t *testing.T) {
	t.Parallel()
	caller := t.TempDir()
	const sample = `{"sections":{"hero":{}},"order":["hero"]}`
	first := writeLocalTemplate(t, caller, "first.json", sample)
	writeLocalTemplate(t, caller, "second.json", sample)
	writeLocalTemplate(t, caller, "unexpected.json", `{"private text":1,"private text":2}`)
	writeLocalTemplate(t, caller, "not-json.txt", sample)
	writeLocalTemplate(t, caller, "encoding.json", strings.Replace(sample, "hero", "\xff", 1))
	writeLocalTemplate(t, caller, "too-big.json", sample+strings.Repeat(" ", 4<<20))
	if err := os.Mkdir(filepath.Join(caller, "secrets"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeLocalTemplate(t, caller, "secrets/hidden.json", sample)
	if err := os.Symlink("secrets", filepath.Join(caller, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("second.json", filepath.Join(caller, "link.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, filepath.Join(caller, "alias.json")); err != nil {
		t.Fatal(err)
	}
	args := []string{"compare", "--source-file", "first.json", "--target-file"}
	fake := adapter.NewFakeAdapter()
	for _, tail := range [][]string{
		nil, {"first.json"}, {"alias.json"}, {"unexpected.json"}, {"too-big.json"}, {"missing.json"},
		{"link.json"}, {"not-json.txt"}, {"secrets/hidden.json"}, {"alias/hidden.json"}, {"encoding.json"},
		{"second.json", "--execute"}, {"second.json", "--mode", "field", "--section", "hero", "--field", "settings"},
		{"second.json", "--target-store", "demo"}, {"second.json", "--allow-remove"},
		{"second.json", "--target-file", "second.json"}, {"second.json", "private text"},
		{"second.json", "--mode", "field", "--section", "hero", "--field", "custom_css"},
	} {
		var out, diag bytes.Buffer
		code := Run(t.Context(), append(args, tail...), &out, &diag, Dependencies{CallerCWD: caller, Adapter: fake})
		if code != 2 || !json.Valid(out.Bytes()) || diag.Len() == 0 || len(fake.Calls()) != 0 {
			t.Fatalf("invalid request %q returned code=%d, out=%s", tail, code, out.String())
		}
		for _, raw := range []string{caller, "private text", "unexpected.json", "missing.json", "hidden.json"} {
			if strings.Contains(out.String()+diag.String(), raw) {
				t.Fatal("request details leaked")
			}
		}
	}
}

func TestCompareLocalHelp(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"--help", "-h"} {
		var out bytes.Buffer
		if Run(t.Context(), []string{"compare", flag}, &out, io.Discard, Dependencies{}) != 0 ||
			!strings.Contains(out.String(), "--source-file") {
			t.Fatal("offline help unavailable")
		}
	}
}

func writeLocalTemplate(t *testing.T, dir, name, body string) string {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}
