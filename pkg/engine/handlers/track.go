package handlers

import (
	"net/http"
	"sort"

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

// firstInTrack returns a track's first drill: lowest order, then lowest id.
// An empty collection matches the first listed collection.
func (h Handler) firstInTrack(trackPath, collection string) *scenario.Scenario {
	var first *scenario.Scenario

	scenarios := h.scenarios()
	for i := range scenarios {
		s := &scenarios[i]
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

// trackMeta is the track a scenario belongs to, as the end card needs it.
type trackMeta struct {
	Name        string
	Description string
	Done        string
	Count       int
}

// trackLabel returns the track of a scenario, empty when the id is unknown.
func (h Handler) trackLabel(id string) trackMeta {
	s, err := h.scenarios().Get(id)
	if err != nil {
		return trackMeta{}
	}

	for _, t := range h.scenarios().Tracks() {
		if t.Path == s.Path && t.Collection == s.Collection {
			return trackMeta{Name: t.Name, Description: t.Description, Done: s.TrackDone, Count: t.Count}
		}
	}

	return trackMeta{}
}

// trackPosition returns a scenario's place in its track, counting from one.
func (h Handler) trackPosition(id string) (position, total int) {
	cur, err := h.scenarios().Get(id)
	if err != nil {
		return 0, 0
	}

	var list []*scenario.Scenario

	scenarios := h.scenarios()
	for i := range scenarios {
		s := &scenarios[i]
		if s.Path == cur.Path && s.Collection == cur.Collection {
			list = append(list, s)
		}
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].Order != list[j].Order {
			return list[i].Order < list[j].Order
		}
		return list[i].ID < list[j].ID
	})

	for i, s := range list {
		if s.ID == cur.ID {
			return i + 1, len(list)
		}
	}

	return 0, len(list)
}

// nextTrack returns the declared follow-up's label and entry URL.
func (h Handler) nextTrack(id string) (name, href string) {
	s, err := h.scenarios().Get(id)
	if err != nil || s.TrackNext == "" {
		return "", ""
	}

	for _, t := range h.scenarios().Tracks() {
		if t.Path == s.TrackNext || t.Path+"/"+t.Collection == s.TrackNext {
			return t.Name, "/app/" + t.Path + "/" + t.Collection
		}
	}

	return "", ""
}
