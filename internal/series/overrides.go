package series

import (
	"context"

	"github.com/shyper/autodownloadarr/internal/movies"
	"github.com/shyper/autodownloadarr/internal/release"
	"github.com/shyper/autodownloadarr/internal/store"
)

// SetWordOverrides replaces word rules of the series' profile, re-evaluates
// the stored releases of its episodes and searches again for episodes that
// are still wanted.
func (m *Manager) SetWordOverrides(ctx context.Context, id int64, o release.WordOverrides) (store.Series, error) {
	se, open, err := m.setWordOverrides(ctx, id, o)
	if err != nil {
		return se, err
	}
	for _, e := range open {
		if _, err := m.SearchEpisode(ctx, e.ID); err != nil {
			return se, err
		}
	}
	m.bus.Publish(EventSeriesUpdated, se)
	return se, nil
}

// setWordOverrides stores the overrides, re-evaluates the releases and
// returns the episodes to search again.
func (m *Manager) setWordOverrides(ctx context.Context, id int64, o release.WordOverrides) (store.Series, []store.Episode, error) {
	m.requestMu.Lock()
	defer m.requestMu.Unlock()
	if err := m.store.SetSeriesWordOverrides(ctx, id, o); err != nil {
		return store.Series{}, nil, err
	}
	se, err := m.store.Series(ctx, id)
	if err != nil {
		return se, nil, err
	}
	p, err := m.profile(ctx, se)
	if err != nil {
		return se, nil, err
	}
	eps, err := m.store.Episodes(ctx, id)
	if err != nil {
		return se, nil, err
	}
	var open []store.Episode
	for _, e := range eps {
		runtime := e.Runtime
		if runtime == 0 {
			runtime = se.Runtime
		}
		err := movies.Rescore(ctx, m.store, store.ForEpisode(e.ID), p, runtime, func(info release.Info) string {
			return matchEpisode(info, se, e, true)
		})
		if err != nil {
			return se, nil, err
		}
		switch e.State {
		case store.MovieSearching, store.MovieWaiting, store.MovieFailed:
			open = append(open, e)
		}
	}
	return se, open, nil
}
