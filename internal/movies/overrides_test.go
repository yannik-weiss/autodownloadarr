package movies

import (
	"strings"
	"testing"

	"github.com/shyper/autodownloadarr/internal/release"
	"github.com/shyper/autodownloadarr/internal/store"
)

func TestSetWordOverridesRescoresReleases(t *testing.T) {
	ctx, m, st, _ := deleteTestManager(t)
	p, err := st.DefaultProfile(ctx)
	must(t, err)
	p.Config.RequiredWords = []string{"German"}
	must(t, st.SaveProfile(ctx, p))

	mv, err := st.CreateMovie(ctx, store.Movie{TMDBID: 1, Title: "Movie", Year: 2024, State: store.MovieAvailable}, 0)
	must(t, err)
	must(t, st.ReplaceReleases(ctx, mv.ID, []store.Release{
		{GUID: "de", Title: "Movie.2024.German.1080p.WEB.h264-G", Fingerprint: "de"},
		{GUID: "ja", Title: "Movie.2024.Japanese.1080p.WEB.h264-G", Fingerprint: "ja", Rejected: release.RejectRequired + ": German"},
		{GUID: "other", Title: "Other.Film.2024.Japanese.1080p.WEB.h264-G", Fingerprint: "other", Rejected: release.RejectRequired + ": German"},
		{GUID: "wrong", Title: "Movie.2024.Japanese.720p.WEB.h264-G", Fingerprint: "wrong", Rejected: release.RejectWrongMovie},
	}))

	o := release.WordOverrides{Required: &release.RequiredOverride{Words: []string{"Japanese"}, Mode: "any"}}
	got, err := m.SetWordOverrides(ctx, mv.ID, o)
	must(t, err)
	if got.State != store.MovieAvailable {
		t.Errorf("state = %s; an available movie must not be searched again", got.State)
	}
	rels, err := st.Releases(ctx, mv.ID)
	must(t, err)
	verdicts := map[string]string{}
	for _, r := range rels {
		code, _, _ := strings.Cut(r.Rejected, ":")
		verdicts[r.GUID] = code
	}
	want := map[string]string{
		"de":    release.RejectRequired,
		"ja":    "",
		"other": release.RejectWrongMovie, // never checked against the title before
		"wrong": release.RejectWrongMovie, // kept
	}
	for guid, code := range want {
		if verdicts[guid] != code {
			t.Errorf("%s: verdict %q, want %q", guid, verdicts[guid], code)
		}
	}

	// The search uses the overridden rules.
	eff, err := m.profile(ctx, got)
	must(t, err)
	if len(eff.RequiredWords) != 1 || eff.RequiredWords[0] != "Japanese" {
		t.Errorf("effective required words = %v", eff.RequiredWords)
	}
}

func TestSetWordOverridesSearchesWantedMovie(t *testing.T) {
	ctx, m, st, _ := deleteTestManager(t)
	mv, err := st.CreateMovie(ctx, store.Movie{TMDBID: 1, Title: "Movie", Year: 2024, State: store.MovieWaiting}, 0)
	must(t, err)
	none := []string{}
	got, err := m.SetWordOverrides(ctx, mv.ID, release.WordOverrides{Forbidden: &none})
	must(t, err)
	if got.State != store.MovieSearching {
		t.Errorf("state = %s, want searching", got.State)
	}
	if got.WordOverrides.Forbidden == nil {
		t.Errorf("overrides not stored: %+v", got.WordOverrides)
	}
}
