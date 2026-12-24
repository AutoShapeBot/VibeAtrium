package manual

import (
	"strings"
	"testing"
)

func TestLibraryLoadsEmbeddedManuals(t *testing.T) {
	lib, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	all := lib.All()
	if len(all) != len(catalog) {
		t.Fatalf("got %d articles, want %d", len(all), len(catalog))
	}
	for _, a := range all {
		if !strings.HasPrefix(a.Body, "# ") || a.Title == "" {
			t.Errorf("%s: missing markdown title or body", a.Slug)
		}
		if a.Updated == "" {
			t.Errorf("%s: missing updated date", a.Slug)
		}
	}
	if _, ok := lib.Get("does-not-exist"); ok {
		t.Fatal("unexpected article for unknown slug")
	}
}

func TestVisibilityByRole(t *testing.T) {
	lib, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	slugs := func(list []Article) []string {
		out := make([]string, 0, len(list))
		for _, a := range list {
			out = append(out, a.Slug)
		}
		return out
	}
	user := slugs(lib.Visible([]string{RoleUser}))
	for _, want := range []string{"user-guide", "app-owner-guide", "integration-guide"} {
		if !strings.Contains(strings.Join(user, ","), want) {
			t.Errorf("user cannot see %s", want)
		}
	}
	if strings.Contains(strings.Join(user, ","), "admin-guide") {
		t.Error("plain user must not see admin-guide")
	}
	auditor := slugs(lib.Visible([]string{RoleUser, RoleAuditor}))
	if !strings.Contains(strings.Join(auditor, ","), "auditor-guide") {
		t.Error("auditor should see auditor-guide")
	}
	if strings.Contains(strings.Join(auditor, ","), "admin-guide") {
		t.Error("auditor must not see admin-guide")
	}
	admin := slugs(lib.Visible([]string{RoleAdmin}))
	if len(admin) != len(lib.All()) {
		t.Errorf("admin should see all manuals, got %v", admin)
	}
}
