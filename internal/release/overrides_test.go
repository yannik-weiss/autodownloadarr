package release

import (
	"slices"
	"strings"
	"testing"
)

func TestWordOverrides(t *testing.T) {
	p := DefaultProfile()
	p.RequiredWords = []string{"German"}
	p.ForbiddenWords = []string{"LD"}
	p.PreferredWords = []WordScore{{Term: "DL", Score: 100}}

	if got := (WordOverrides{}).Apply(p); !slices.Equal(got.RequiredWords, p.RequiredWords) ||
		!slices.Equal(got.ForbiddenWords, p.ForbiddenWords) || !slices.Equal(got.PreferredWords, p.PreferredWords) {
		t.Errorf("empty overrides changed the profile: %+v", got)
	}

	const title = "Anime.2024.Japanese.LD.1080p.WEB.h264-G"
	code := func(p Profile) string {
		c, _, _ := strings.Cut(p.Evaluate(Candidate{Title: title}, 0).Rejected, ":")
		return c
	}
	if c := code(p); c != RejectForbidden {
		t.Fatalf("profile verdict = %q", c)
	}
	none := []string{}
	o := WordOverrides{Required: &RequiredOverride{Words: []string{"Japanese"}, Mode: "any"}, Forbidden: &none}
	got := o.Apply(p)
	if c := code(got); c != "" {
		t.Errorf("overridden verdict = %q", c)
	}
	if !slices.Equal(got.PreferredWords, p.PreferredWords) {
		t.Errorf("preferred words not inherited: %+v", got.PreferredWords)
	}
	// An empty required list removes the rule.
	o = WordOverrides{Required: &RequiredOverride{Words: []string{}}, Forbidden: &none}
	if c := code(o.Apply(p)); c != "" {
		t.Errorf("empty required list still rejects: %q", c)
	}
	// Apply must not share the override's slices with the result.
	words := []string{"Japanese"}
	o = WordOverrides{Required: &RequiredOverride{Words: words}}
	o.Apply(p).RequiredWords[0] = "changed"
	if words[0] != "Japanese" {
		t.Error("Apply shares the override's slice")
	}
}

func TestWordOverridesNormalizedAndValidate(t *testing.T) {
	forbidden := []string{" LD ", "", "  "}
	preferred := []WordScore{{Term: " x265 ", Score: 20}, {Term: " "}}
	o := WordOverrides{Required: &RequiredOverride{Words: []string{" Japanese", ""}}, Forbidden: &forbidden, Preferred: &preferred}.Normalized()
	if !slices.Equal(o.Required.Words, []string{"Japanese"}) || o.Required.Mode != "any" ||
		!slices.Equal(*o.Forbidden, []string{"LD"}) || !slices.Equal(*o.Preferred, []WordScore{{Term: "x265", Score: 20}}) {
		t.Errorf("normalized = %+v %v %v", o.Required, *o.Forbidden, *o.Preferred)
	}
	if forbidden[0] != " LD " {
		t.Error("Normalized changed the caller's slice")
	}
	if err := o.Validate(); err != nil {
		t.Errorf("valid overrides: %v", err)
	}
	bad := []string{"/(/"}
	if err := (WordOverrides{Forbidden: &bad}).Validate(); err == nil {
		t.Error("invalid regex accepted")
	}
	if err := (WordOverrides{Required: &RequiredOverride{Words: []string{"x"}, Mode: "some"}}).Validate(); err == nil {
		t.Error("invalid mode accepted")
	}
	if !(WordOverrides{}).IsZero() || o.IsZero() {
		t.Error("IsZero")
	}
}

func TestProfileRejection(t *testing.T) {
	for v, want := range map[string]bool{
		RejectRequired + ": German": true,
		RejectTooSmall:              true,
		RejectWrongMovie:            false,
		"wrong_episode":             false,
		RejectBlocklisted:           false,
		"":                          false,
	} {
		if got := ProfileRejection(v); got != want {
			t.Errorf("ProfileRejection(%q) = %v", v, got)
		}
	}
}
