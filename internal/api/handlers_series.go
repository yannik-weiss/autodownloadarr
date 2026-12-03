package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/shyper/autodownloadarr/internal/access"
	"github.com/shyper/autodownloadarr/internal/metadata/tmdb"
	"github.com/shyper/autodownloadarr/internal/series"
	"github.com/shyper/autodownloadarr/internal/store"
)

type showResult struct {
	tmdb.Show
	PosterURL string `json:"posterUrl,omitempty"`
	SeriesID  int64  `json:"seriesId,omitempty"`
}

func (s *server) handleSearchShows(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, []showResult{})
		return
	}
	client, err := s.Services.TMDB(r.Context())
	if err != nil {
		s.writeStoreError(w, "tmdb", err)
		return
	}
	found, err := client.SearchShows(r.Context(), q)
	if err != nil {
		s.writeStoreError(w, "search shows", err)
		return
	}
	out := make([]showResult, 0, len(found))
	for _, sh := range found {
		res := showResult{Show: sh, PosterURL: tmdb.PosterURL(sh.PosterPath, "w342")}
		if existing, err := s.Store.SeriesByTMDB(r.Context(), sh.ID); err == nil {
			res.SeriesID = existing.ID
		}
		out = append(out, res)
	}
	writeJSON(w, http.StatusOK, out)
}

// handleShowDetails returns the seasons of a show for the request dialog.
func (s *server) handleShowDetails(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "tmdbId"))
	client, err := s.Services.TMDB(r.Context())
	if err != nil {
		s.writeStoreError(w, "tmdb", err)
		return
	}
	show, err := client.Show(r.Context(), id)
	if err != nil {
		s.writeStoreError(w, "show details", err)
		return
	}
	writeJSON(w, http.StatusOK, showResult{Show: show, PosterURL: tmdb.PosterURL(show.PosterPath, "w342")})
}

// seriesView adds the poster and episode counts per state.
type seriesView struct {
	store.Series
	PosterURL string         `json:"posterUrl,omitempty"`
	Counts    map[string]int `json:"counts"`
	// Current is the episode being watched or next up, Upcoming the next
	// one still to be broadcast.
	Current           *episodeRef `json:"current,omitempty"`
	Upcoming          *episodeRef `json:"upcoming,omitempty"`
	LatestAvailableAt *time.Time  `json:"latestAvailableAt,omitempty"`
}

type episodeRef struct {
	ID       int64   `json:"id"`
	Season   int     `json:"season"`
	Episode  int     `json:"episode"`
	Progress float64 `json:"progress"`
	AirDate  string  `json:"airDate,omitempty"`
}

func refOf(e *store.Episode) *episodeRef {
	if e == nil {
		return nil
	}
	return &episodeRef{ID: e.ID, Season: e.Season, Episode: e.Episode, Progress: e.Progress, AirDate: e.AirDate}
}

// episodeView is an episode as the signed-in user sees it, with how far
// the other viewers are when several watch the series.
type episodeView struct {
	store.Episode
	Viewers []episodeViewer `json:"viewers,omitempty"`
}

type episodeViewer struct {
	UserID   int64   `json:"userId"`
	UserName string  `json:"userName"`
	Progress float64 `json:"progress"`
	Watched  bool    `json:"watched"`
}

// seriesView builds the series as the signed-in user sees it. A viewer sees
// their own watch state, position and counts; others see the summary of
// all viewers.
func (s *server) seriesView(r *http.Request, se store.Series) (seriesView, []episodeView, error) {
	ctx := r.Context()
	eps, err := s.Store.Episodes(ctx, se.ID)
	if err != nil {
		return seriesView{}, nil, err
	}
	viewers, err := s.Store.ActiveViewers(ctx, store.ViewerSeries, se.ID)
	if err != nil {
		return seriesView{}, nil, err
	}
	ids := make([]int64, len(eps))
	for i, e := range eps {
		ids[i] = e.ID
	}
	rows, err := s.Store.ItemProgress(ctx, store.ItemEpisode, ids...)
	if err != nil {
		return seriesView{}, nil, err
	}
	user, _, _ := currentUser(ctx)
	mine := false
	for _, v := range viewers {
		mine = mine || v.UserID == user.ID
	}
	// Where each viewer stands and which episodes their window holds.
	var positions []series.ViewerPosition
	if mine || len(viewers) > 1 {
		if positions, err = s.Series.ViewerPositions(ctx, se.ID); err != nil {
			return seriesView{}, nil, err
		}
	}
	position := func(userID int64) (series.ViewerPosition, bool) {
		for _, p := range positions {
			if p.UserID == userID {
				return p, true
			}
		}
		return series.ViewerPosition{}, false
	}
	// waiting reports whether an episode is still to come for a viewer: after
	// their current episode, beyond their window and not seen by them.
	waiting := func(userID int64, e store.Episode, p store.Progress) bool {
		pos, ok := position(userID)
		if !ok || pos.Current == nil || p.Consumed(0.9) || p.Progress > 0 {
			return false
		}
		if e.Season < pos.Current.Season || e.Season == pos.Current.Season && e.Episode <= pos.Current.Episode {
			return false
		}
		for _, id := range pos.Window {
			if id == e.ID {
				return false
			}
		}
		return true
	}

	out := make([]episodeView, len(eps))
	for i, e := range eps {
		present := e.State == store.MovieAvailable || e.State == store.MovieWatched
		removed := (e.State == store.MovieDeleted || e.State == store.MovieExpired) && store.Refetchable(e.DeleteReason)
		if mine {
			p, ok := rows[e.ID][user.ID]
			switch {
			case (present || removed) && waiting(user.ID, e, p):
				// There for someone else, or removed after another viewer
				// saw it: for this viewer it is simply not due yet.
				e.State, e.DeleteAt = store.EpisodePending, nil
				e.Progress, e.StartedAt, e.WatchedAt = 0, nil, nil
			case !ok && len(rows[e.ID]) == 0:
				// No viewer has watch data yet: the summary is accurate.
			case present:
				e.Progress, e.StartedAt, e.WatchedAt = p.Progress, p.StartedAt, p.WatchedAt
				e.State = store.MovieAvailable
				if p.WatchedAt != nil {
					e.State = store.MovieWatched
				}
			default:
				e.Progress, e.StartedAt, e.WatchedAt = p.Progress, p.StartedAt, p.WatchedAt
			}
		}
		out[i] = episodeView{Episode: e}
		if present && len(viewers) > 1 {
			for _, v := range viewers {
				p := rows[e.ID][v.UserID]
				if p.WatchedAt == nil && waiting(v.UserID, e, p) {
					continue // not for them yet
				}
				out[i].Viewers = append(out[i].Viewers, episodeViewer{UserID: v.UserID, UserName: v.UserName,
					Progress: p.Progress, Watched: p.WatchedAt != nil})
			}
		}
		eps[i] = e
	}

	v := seriesView{Series: se, PosterURL: tmdb.PosterURL(se.PosterPath, "w342"), Counts: map[string]int{}}
	for _, e := range eps {
		v.Counts[e.State]++
		if (e.State == store.MovieAvailable || e.State == store.MovieWatched) && e.AvailableAt != nil &&
			(v.LatestAvailableAt == nil || e.AvailableAt.After(*v.LatestAvailableAt)) {
			v.LatestAvailableAt = e.AvailableAt
		}
	}
	current, upcoming := series.Position(se, eps, time.Now())
	if p, ok := position(user.ID); mine && ok {
		// The viewer's own place, which may lie in a gap still to be fetched.
		current = nil
		if p.Current != nil {
			c := *p.Current
			if row, ok := rows[c.ID][user.ID]; ok {
				c.Progress = row.Progress
			}
			current = &c
		}
	}
	v.Current, v.Upcoming = refOf(current), refOf(upcoming)
	return v, out, nil
}

func (s *server) handleListSeries(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.SeriesList(r.Context())
	if err != nil {
		s.internalError(w, "list series", err)
		return
	}
	out := make([]seriesView, 0, len(list))
	for _, se := range list {
		v, _, err := s.seriesView(r, se)
		if err != nil {
			s.internalError(w, "list series", err)
			return
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
}

type requestSeries struct {
	TMDBID int `json:"tmdbId"`
	series.RequestOptions
}

func (s *server) handleRequestSeries(w http.ResponseWriter, r *http.Request) {
	var req requestSeries
	if !decodeJSON(w, r, &req) {
		return
	}
	user, _, _ := currentUser(r.Context())
	if existing, err := s.Store.SeriesByTMDB(r.Context(), req.TMDBID); err == nil && existing.ExpiredAt != nil &&
		!access.MayRestore(r.Context(), s.Store, user, store.ViewerSeries, existing.ID, existing.RequestedBy) {
		writeError(w, http.StatusForbidden, "forbidden", "only the request owner or an administrator may restore this item")
		return
	}
	se, err := s.Series.Request(r.Context(), req.TMDBID, user.ID, req.RequestOptions)
	if errors.Is(err, series.ErrAlreadyRequested) {
		v, _, _ := s.seriesView(r, se)
		writeJSON(w, http.StatusOK, v)
		return
	}
	if err != nil {
		s.writeStoreError(w, "request series", err)
		return
	}
	v, _, err := s.seriesView(r, se)
	if err != nil {
		s.internalError(w, "read series", err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

type seriesDetail struct {
	seriesView
	ProfileWords profileWords  `json:"profileWords"`
	Episodes     []episodeView `json:"episodes"`
}

func (s *server) handleGetSeries(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	se, err := s.Store.Series(r.Context(), id)
	if err != nil {
		s.writeStoreError(w, "read series", err)
		return
	}
	if se.Genres == nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if client, err := s.Services.TMDB(ctx); err == nil {
			if meta, err := client.Show(ctx, se.TMDBID); err == nil {
				se.Genres = meta.Genres
				if err := s.Store.SetSeriesGenres(ctx, se.ID, meta.Genres); err != nil {
					s.Log.Warn("cache genres", "err", err)
				}
			}
		}
	}

	v, eps, err := s.seriesView(r, se)
	if err != nil {
		s.internalError(w, "read episodes", err)
		return
	}
	words, err := s.profileWords(r.Context(), se.ProfileID)
	if err != nil {
		s.internalError(w, "read profile", err)
		return
	}
	writeJSON(w, http.StatusOK, seriesDetail{seriesView: v, ProfileWords: words, Episodes: eps})
}

func (s *server) handleUpdateSeries(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	var st series.Settings
	if !decodeJSON(w, r, &st) {
		return
	}
	if st.Seasons == nil {
		st.Seasons = []int{}
	}
	if _, err := s.Series.Update(r.Context(), id, st); err != nil {
		s.writeStoreError(w, "update series", err)
		return
	}
	s.handleGetSeries(w, r)
}

func (s *server) handleDeleteSeries(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	if err := s.Series.Delete(r.Context(), id); err != nil {
		s.writeStoreError(w, "delete series", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type episodeDetail struct {
	store.Episode
	Releases  []store.Release        `json:"releases"`
	Attempts  []store.Attempt        `json:"attempts"`
	Blocklist []store.BlocklistEntry `json:"blocklist"`
}

func (s *server) handleGetEpisode(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	e, err := s.Store.Episode(r.Context(), id)
	if err != nil {
		s.writeStoreError(w, "read episode", err)
		return
	}
	d := episodeDetail{Episode: e}
	o := store.ForEpisode(id)
	if d.Releases, err = s.Store.ReleasesOf(r.Context(), o); err != nil {
		s.internalError(w, "read releases", err)
		return
	}
	if d.Attempts, err = s.Store.AttemptsOf(r.Context(), o); err != nil {
		s.internalError(w, "read attempts", err)
		return
	}
	if d.Blocklist, err = s.Store.BlocklistOf(r.Context(), o); err != nil {
		s.internalError(w, "read blocklist", err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *server) handleEpisodeSearch(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	e, err := s.Series.SearchEpisode(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.writeStoreError(w, "search episode", err)
			return
		}
		writeError(w, http.StatusConflict, "invalid_state", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *server) handleEpisodeSkip(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	if err := s.Series.SkipRelease(r.Context(), id); err != nil {
		writeError(w, http.StatusConflict, "invalid_state", err.Error())
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *server) handleEpisodeDownloadRelease(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	releaseID, _ := idParam(r, "releaseId")
	e, err := s.Series.DownloadRelease(r.Context(), id, releaseID)
	if err != nil {
		s.writeStoreError(w, "download release", err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *server) handleEpisodeDownloads(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Series.Downloads())
}

// handleEpisodeReport rejects a faulty release and requests its replacement.
func (s *server) handleEpisodeReport(w http.ResponseWriter, r *http.Request) {
	id, _ := idParam(r, "id")
	var req struct {
		ReleaseKey string `json:"releaseKey"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	item, err := s.Series.ReportRelease(r.Context(), id, req.ReleaseKey)
	if err != nil {
		s.writeStoreError(w, "report episode release", err)
		return
	}
	writeJSON(w, http.StatusAccepted, item)
}
