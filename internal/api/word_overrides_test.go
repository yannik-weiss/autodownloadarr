package api

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/shyper/autodownloadarr/internal/store"
)

func TestWordOverrideEndpoints(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	e.completeSetup(t, c)
	ctx := t.Context()
	mv, err := e.store.CreateMovie(ctx, store.Movie{TMDBID: 1, Title: "Movie", State: store.MovieAvailable}, 1)
	if err != nil {
		t.Fatal(err)
	}
	se, err := e.store.CreateSeries(ctx, store.Series{TMDBID: 2, Title: "Show", WindowSize: 3, DeleteTrigger: "watched"}, 1)
	if err != nil {
		t.Fatal(err)
	}

	resp, body := e.do(t, c, "GET", fmt.Sprintf("/api/v1/movies/%d", mv.ID), nil)
	words, _ := body["profileWords"].(map[string]any)
	if resp.StatusCode != http.StatusOK || words["name"] == nil || words["requiredMode"] != "any" {
		t.Fatalf("movie detail: %d %v", resp.StatusCode, body)
	}

	override := map[string]any{"required": map[string]any{"words": []string{"Japanese"}, "mode": "any"}}
	resp, body = e.do(t, c, "PUT", fmt.Sprintf("/api/v1/movies/%d/word-overrides", mv.ID), override)
	o, _ := body["wordOverrides"].(map[string]any)
	if resp.StatusCode != http.StatusOK || o["required"] == nil || o["forbidden"] != nil || body["releases"] == nil {
		t.Fatalf("movie override: %d %v", resp.StatusCode, body)
	}
	resp, body = e.do(t, c, "PUT", fmt.Sprintf("/api/v1/movies/%d/word-overrides", mv.ID), map[string]any{"forbidden": []string{"/(/"}})
	if resp.StatusCode != http.StatusBadRequest || errorCode(body) != "invalid_input" {
		t.Fatalf("invalid regex: %d %v", resp.StatusCode, body)
	}

	resp, body = e.do(t, c, "PUT", fmt.Sprintf("/api/v1/series/%d/word-overrides", se.ID), map[string]any{"forbidden": []string{}})
	o, _ = body["wordOverrides"].(map[string]any)
	if resp.StatusCode != http.StatusOK || o["forbidden"] == nil || body["profileWords"] == nil {
		t.Fatalf("series override: %d %v", resp.StatusCode, body)
	}
	got, err := e.store.Series(ctx, se.ID)
	if err != nil || got.WordOverrides.Forbidden == nil || len(*got.WordOverrides.Forbidden) != 0 {
		t.Fatalf("stored series overrides: %+v %v", got.WordOverrides, err)
	}
}
