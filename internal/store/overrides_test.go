package store

import (
	"context"
	"errors"
	"testing"

	"github.com/shyper/autodownloadarr/internal/release"
)

func TestWordOverridesRoundTrip(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	mv, err := s.CreateMovie(ctx, Movie{TMDBID: 1, Title: "Movie", State: MovieWaiting}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !mv.WordOverrides.IsZero() {
		t.Fatalf("new movie has overrides: %+v", mv.WordOverrides)
	}
	forbidden := []string{" LD "}
	o := release.WordOverrides{Required: &release.RequiredOverride{Words: []string{"Japanese"}, Mode: "all"}, Forbidden: &forbidden}
	if err := s.SetMovieWordOverrides(ctx, mv.ID, o); err != nil {
		t.Fatal(err)
	}
	got, err := s.Movie(ctx, mv.ID)
	if err != nil {
		t.Fatal(err)
	}
	w := got.WordOverrides
	if w.Required == nil || w.Required.Mode != "all" || len(w.Required.Words) != 1 || w.Forbidden == nil ||
		len(*w.Forbidden) != 1 || (*w.Forbidden)[0] != "LD" || w.Preferred != nil {
		t.Errorf("stored overrides = %+v", w)
	}
	bad := []string{"/(/"}
	if err := s.SetMovieWordOverrides(ctx, mv.ID, release.WordOverrides{Forbidden: &bad}); !errors.Is(err, ErrInvalid) {
		t.Errorf("invalid regex: %v", err)
	}
	if err := s.SetMovieWordOverrides(ctx, 999, o); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown movie: %v", err)
	}
	if err := s.SetMovieWordOverrides(ctx, mv.ID, release.WordOverrides{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Movie(ctx, mv.ID); !got.WordOverrides.IsZero() {
		t.Errorf("cleared overrides = %+v", got.WordOverrides)
	}

	se, err := s.CreateSeries(ctx, Series{TMDBID: 2, Title: "Show", WindowSize: 1, DeleteTrigger: TriggerProgress, TriggerValue: 10}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSeriesWordOverrides(ctx, se.ID, o); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Series(ctx, se.ID); got.WordOverrides.Required == nil || got.WordOverrides.Required.Words[0] != "Japanese" {
		t.Errorf("series overrides = %+v", got.WordOverrides)
	}
}

func TestRescoreReleases(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	mv, err := s.CreateMovie(ctx, Movie{TMDBID: 1, Title: "Movie", State: MovieWaiting}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceReleases(ctx, mv.ID, []Release{
		{GUID: "a", Title: "A", Score: 10},
		{GUID: "b", Title: "B", Score: 0, Rejected: release.RejectRequired},
	}); err != nil {
		t.Fatal(err)
	}
	err = s.RescoreReleasesOf(ctx, ForMovie(mv.ID), func(r Release) (int, string) {
		if r.Title == "A" {
			return 0, release.RejectForbidden
		}
		return 50, ""
	})
	if err != nil {
		t.Fatal(err)
	}
	rels, err := s.Releases(ctx, mv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rels) != 2 || rels[0].Title != "B" || rels[0].Score != 50 || rels[0].Rejected != "" ||
		rels[1].Title != "A" || rels[1].Rejected != release.RejectForbidden {
		t.Errorf("releases = %+v", rels)
	}
}
