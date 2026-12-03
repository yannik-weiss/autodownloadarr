package series

import (
	"context"
	"strings"
	"testing"

	"github.com/shyper/autodownloadarr/internal/release"
	"github.com/shyper/autodownloadarr/internal/store"
)

func TestSetWordOverridesRescoresEpisodes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m, st, _ := setup(ctx, t, newWorld(t), nil)
	p, err := st.DefaultProfile(ctx)
	must(t, err)
	p.Config.RequiredWords = []string{"German"}
	must(t, st.SaveProfile(ctx, p))

	se, err := st.CreateSeries(ctx, store.Series{TMDBID: 7, TVDBID: 99, Title: "Show", Year: 2020,
		WindowSize: 1, DeleteTrigger: store.TriggerProgress, TriggerValue: 10}, 0)
	must(t, err)
	must(t, st.UpsertEpisodes(ctx, se.ID, []store.Episode{{Season: 1, Episode: 1, Title: "Folge 1", State: store.MovieAvailable}}))
	eps, err := st.Episodes(ctx, se.ID)
	must(t, err)
	rejected := release.RejectRequired + ": German"
	must(t, st.ReplaceReleasesOf(ctx, store.ForEpisode(eps[0].ID), []store.Release{
		{GUID: "de", Title: "Show.S01E01.German.1080p.WEB.h264-G", Fingerprint: "de"},
		{GUID: "ja", Title: "Show.S01E01.Japanese.1080p.WEB.h264-G", Fingerprint: "ja", Rejected: rejected},
		{GUID: "e2", Title: "Show.S01E02.Japanese.1080p.WEB.h264-G", Fingerprint: "e2", Rejected: rejected},
	}))

	o := release.WordOverrides{Required: &release.RequiredOverride{Words: []string{"Japanese"}, Mode: "any"}}
	got, err := m.SetWordOverrides(ctx, se.ID, o)
	must(t, err)
	if got.WordOverrides.Required == nil {
		t.Fatalf("overrides not stored: %+v", got.WordOverrides)
	}
	rels, err := st.ReleasesOf(ctx, store.ForEpisode(eps[0].ID))
	must(t, err)
	verdicts := map[string]string{}
	for _, r := range rels {
		code, _, _ := strings.Cut(r.Rejected, ":")
		verdicts[r.GUID] = code
	}
	for guid, code := range map[string]string{"de": release.RejectRequired, "ja": "", "e2": RejectWrongEpisode} {
		if verdicts[guid] != code {
			t.Errorf("%s: verdict %q, want %q", guid, verdicts[guid], code)
		}
	}
	if e, _ := st.Episode(ctx, eps[0].ID); e.State != store.MovieAvailable {
		t.Errorf("state = %s; an available episode must not be searched again", e.State)
	}
}
