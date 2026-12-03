package api

import (
	"context"
	"net/http"

	"github.com/shyper/autodownloadarr/internal/movies"
	"github.com/shyper/autodownloadarr/internal/release"
)

// profileWords are the word rules of a title's quality profile, shown next
// to the title's overrides.
type profileWords struct {
	Name           string              `json:"name"`
	RequiredWords  []string            `json:"requiredWords"`
	RequiredMode   string              `json:"requiredMode"`
	ForbiddenWords []string            `json:"forbiddenWords"`
	PreferredWords []release.WordScore `json:"preferredWords"`
}

func (s *server) profileWords(ctx context.Context, profileID int64) (profileWords, error) {
	p, err := movies.BaseProfile(ctx, s.Store, profileID)
	if err != nil {
		return profileWords{}, err
	}
	w := profileWords{
		Name:           p.Name,
		RequiredWords:  p.Config.RequiredWords,
		RequiredMode:   p.Config.RequiredMode,
		ForbiddenWords: p.Config.ForbiddenWords,
		PreferredWords: p.Config.PreferredWords,
	}
	if w.RequiredWords == nil {
		w.RequiredWords = []string{}
	}
	if w.RequiredMode == "" {
		w.RequiredMode = "any"
	}
	if w.ForbiddenWords == nil {
		w.ForbiddenWords = []string{}
	}
	if w.PreferredWords == nil {
		w.PreferredWords = []release.WordScore{}
	}
	return w, nil
}

func (s *server) handleMovieWordOverrides(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	var o release.WordOverrides
	if !decodeJSON(w, r, &o) {
		return
	}
	if _, err := s.Movies.SetWordOverrides(r.Context(), id, o); err != nil {
		s.writeStoreError(w, "override movie words", err)
		return
	}
	s.handleGetMovie(w, r)
}

func (s *server) handleSeriesWordOverrides(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	var o release.WordOverrides
	if !decodeJSON(w, r, &o) {
		return
	}
	if _, err := s.Series.SetWordOverrides(r.Context(), id, o); err != nil {
		s.writeStoreError(w, "override series words", err)
		return
	}
	s.handleGetSeries(w, r)
}
