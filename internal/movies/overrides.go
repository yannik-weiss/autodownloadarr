package movies

import (
	"context"

	"github.com/shyper/autodownloadarr/internal/release"
	"github.com/shyper/autodownloadarr/internal/store"
	"github.com/shyper/autodownloadarr/internal/usenet/nzb"
)

// SetWordOverrides replaces word rules of the movie's profile, re-evaluates
// the stored releases and searches again if the movie is still wanted.
func (m *Manager) SetWordOverrides(ctx context.Context, id int64, o release.WordOverrides) (store.Movie, error) {
	mv, err := m.setWordOverrides(ctx, id, o)
	if err != nil {
		return mv, err
	}
	switch mv.State {
	case store.MovieSearching, store.MovieWaiting, store.MovieFailed:
		return m.Search(ctx, id)
	}
	m.publish(mv)
	return mv, nil
}

func (m *Manager) setWordOverrides(ctx context.Context, id int64, o release.WordOverrides) (store.Movie, error) {
	m.requestMu.Lock()
	defer m.requestMu.Unlock()
	if err := m.store.SetMovieWordOverrides(ctx, id, o); err != nil {
		return store.Movie{}, err
	}
	mv, err := m.store.Movie(ctx, id)
	if err != nil {
		return mv, err
	}
	p, err := m.profile(ctx, mv)
	if err != nil {
		return mv, err
	}
	err = Rescore(ctx, m.store, store.ForMovie(id), p, mv.Runtime, func(info release.Info) string {
		if !release.MatchesMovie(info, titles(mv), mv.Year) {
			return release.RejectWrongMovie
		}
		return ""
	})
	return mv, err
}

// Rescore re-evaluates the stored releases of a movie or episode with p.
// Verdicts of the search context (wrong movie or episode) are kept. A
// release the profile rejected before was never checked against the title,
// so match checks it before it becomes acceptable.
func Rescore(ctx context.Context, st *store.Store, o store.Owner, p release.Profile, runtime int, match func(release.Info) string) error {
	return st.RescoreReleasesOf(ctx, o, func(r store.Release) (int, string) {
		d := p.Evaluate(release.Candidate{
			Title: r.Title, Size: r.Size, Grabs: r.Grabs, Passworded: r.Passworded,
			PasswordKnown: nzb.PasswordFromFilename(r.Title) != "",
		}, runtime)
		if r.Rejected != "" && !release.ProfileRejection(r.Rejected) {
			return d.Score, r.Rejected
		}
		if d.Rejected == "" && r.Rejected != "" && match != nil {
			d.Rejected = match(d.Info)
		}
		return d.Score, d.Rejected
	})
}
