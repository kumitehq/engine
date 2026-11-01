package handlers

// track.go holds the named entries into a track: /app/<path>/<collection>.
// The entry resolves the track's first drill, seals it into the progress
// cookie and redirects to /app, so a track has a shareable address while /app
// stays the only sticky one. Refreshing the entry must not rewind a run, which
// is why it is a redirect rather than a render.

import (
	"net/http"

	"github.com/tjblackheart/kumite-engine/pkg/scenario"
)

// EnterTrack points the progress cookie at the first drill of a track.
func (h Handler) EnterTrack(w http.ResponseWriter, r *http.Request) {
	trackPath := r.PathValue("path")
	collection := r.PathValue("collection")

	first := h.firstInTrack(trackPath, collection)
	if first == nil {
		log.Debug("enter: unknown track", "path", trackPath, "collection", collection)
		h.NotFound(w, r)
		return
	}

	// A live shell belongs to the track we are leaving.
	if id := sessionIDFromCtx(r.Context()); id.IsValid() {
		h.manager.Abandon(id)
	}

	h.resetLines(r)
	http.SetCookie(w, h.progressCookie(r, first.ID))
	http.Redirect(w, r, "/app", http.StatusSeeOther)
}

// firstInTrack returns the drill a track starts with: lowest order, then lowest
// id. An empty collection matches the first collection that has drills, which
// keeps /app/<path> usable for the common case of one collection.
func (h Handler) firstInTrack(trackPath, collection string) *scenario.Scenario {
	var first *scenario.Scenario
	for i := range h.scenarios {
		s := &h.scenarios[i]
		if s.Path != trackPath || !s.TrackListed {
			continue
		}
		if collection != "" && s.Collection != collection {
			continue
		}
		if first == nil || s.Order < first.Order || (s.Order == first.Order && s.ID < first.ID) {
			first = s
		}
	}
	return first
}
