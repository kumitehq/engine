package scenario

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/tjblackheart/kumite-engine/pkg/container"
	"github.com/tjblackheart/kumite-engine/pkg/logger"
	"gopkg.in/yaml.v3"
)

const metaFile = "_meta.yaml"

type (
	// Scenario defines one exercise.
	// ID comes from the YAML map key, so there is one identifier per scenario
	// and no copy to drift.
	Scenario struct {
		ID               string   `yaml:"-"`
		Title            string   `yaml:"title"`
		Instructions     string   `yaml:"instructions"`
		Hints            []string `yaml:"hints"`
		RequiredCommands []string `yaml:"required_commands"`
		Checks           []Check  `yaml:"checks"`
		Order            int      `yaml:"order"`

		// Fixtures are server-only and never reach the client. See seed.go.
		Files []File   `yaml:"files"`
		Setup []string `yaml:"setup"`

		// Cwd is the shell's directory when the scenario loads. Empty means
		// the workspace root.
		Cwd string `yaml:"cwd"`

		// Links point at manuals and references the task is based on.
		Links []Link `yaml:"links"`

		// Reference is one way to the goal. It stays server-side and is only
		// rendered after the checks pass, so it cannot leak early.
		Reference []string `yaml:"reference"`

		// ShowReference lets graded content keep the reference hidden. Nil
		// means true.
		ShowReference *bool `yaml:"show_reference"`

		// Reset wipes /workspace before seeding. Nil means true, so a recycled
		// container cannot leak files. Set false to build on the previous scenario.
		Reset *bool `yaml:"reset"`

		// Path and Collection come from the directory layout. Collection is an
		// opaque grouping label; content decides what it means.
		Path       string `yaml:"-"`
		Collection string `yaml:"-"`

		// Track fields come from _meta.yaml. Display only: identity stays
		// path + collection.
		TrackName        string `yaml:"-"`
		TrackDescription string `yaml:"-"`
		TrackOrder       int    `yaml:"-"`
		TrackHasOrder    bool   `yaml:"-"`
		TrackListed      bool   `yaml:"-"`
		TrackNext        string `yaml:"-"`
		TrackDone        string `yaml:"-"`
		TrackImage       string `yaml:"-"`
		TrackMemory      string `yaml:"-"`
		TrackCPUs        string `yaml:"-"`
	}

	// Track is the optional _meta.yaml a track directory may carry.
	Track struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		// Order is a pointer so an explicit 0 is a position, not "unset".
		Order *int `yaml:"order"`
		// Listed false keeps a track out of the menu and the entry route.
		// Nil means true, so older content stays visible.
		Listed *bool `yaml:"listed"`
		// Next is the follow-up track, "path" or "path/collection".
		Next string `yaml:"next"`
		// Done is the closing line shown when a track is finished.
		Done string `yaml:"done"`
		// Image, Memory and CPUs override the default sandbox for this set.
		// Empty values keep kumite/base:latest, 64m and .25 CPUs.
		Image  string `yaml:"image"`
		Memory string `yaml:"memory"`
		CPUs   string `yaml:"cpus"`
	}

	// TrackInfo is one track as the UI needs it: where to link, what to call it.
	TrackInfo struct {
		Path        string
		Collection  string
		Name        string
		Description string
		Order       int
		HasOrder    bool
		Count       int
	}

	// Link is an external manual or reference shown with the task.
	Link struct {
		Label string `yaml:"label"`
		URL   string `yaml:"url"`
	}

	// File is a fixture written before the shell starts. Content goes over exec
	// stdin and only Path is passed as argv, so arbitrary bytes are safe.
	File struct {
		Path    string `yaml:"path"`
		Content string `yaml:"content"`
	}

	Scenarios []Scenario

	// Task is the client-facing view of a scenario. It has no checks or
	// fixtures.
	Task struct {
		ID           string
		Title        string
		Collection   string
		Instructions string
		Path         string
		Order        int
		Links        []Link
	}

	// Summary is the list view: enough to navigate, no solution data.
	Summary struct {
		ID         string
		Title      string
		Collection string
		Path       string
		Order      int
	}

	// Check is one end-state probe. Name is optional and labels the result in
	// a report.
	Check struct {
		Name   string   `yaml:"name"`
		Run    []string `yaml:"run"`
		Equals string   `yaml:"equals"`
	}

	// CheckResult is one named check and whether it passed.
	CheckResult struct {
		Name     string `json:"name"`
		Passed   bool   `json:"passed"`
		Authored bool   `json:"authored,omitempty"`
	}
)

var (
	log         = logger.New("scenario")
	ErrNotFound = errors.New("scenario not found")
)

// IsListed reports whether the track belongs in the playground menu.
func (t Track) IsListed() bool { return t.Listed == nil || *t.Listed }

// Sandbox returns the container spec for this set. Empty track fields fall
// back to the engine default in container.NewContainer.
func (s Scenario) Sandbox() container.Spec {
	return container.Spec{Image: s.TrackImage, Memory: s.TrackMemory, CPUs: s.TrackCPUs}
}

// Load reads all YAML scenarios in the given roots. Duplicate ids or orders fail.
// A missing root is skipped.
func Load(roots ...string) (Scenarios, error) {
	var all Scenarios
	seen := make(map[string]string) // id -> root

	for _, rootDir := range roots {
		root, err := filepath.EvalSymlinks(rootDir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("resolve scenarios root %s: %w", rootDir, err)
		}

		scenarios, err := loadRoot(root)
		if err != nil {
			return nil, err
		}
		for i := range scenarios {
			s := &scenarios[i]
			if prev, dup := seen[s.ID]; dup {
				return nil, fmt.Errorf("duplicate scenario id %q (%s and %s)", s.ID, prev, rootDir)
			}
			seen[s.ID] = rootDir
		}
		all = append(all, scenarios...)
	}

	for i := range all {
		if n := all[i].TrackNext; n != "" && !trackExists(all, n) {
			return nil, fmt.Errorf("scenario %q: next track %q does not exist", all[i].ID, n)
		}
	}

	if err := checkOrder(all); err != nil {
		return nil, err
	}

	if len(all) > 0 {
		tracks := make(map[string]int)
		for _, s := range all {
			tracks[s.Path+"/"+s.Collection]++
		}
		log.Debug("load", "count", len(all), "roots", roots, "tracks", tracks)
	}

	return all, nil
}

// loadRoot reads one root. Track metadata stays local to the root, so two
// roots may reuse path/collection labels without sharing _meta.yaml.
func loadRoot(root string) (Scenarios, error) {
	var scenarios Scenarios
	ids := make(map[string]bool)
	trackMeta := make(map[string]Track)

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || filepath.Ext(path) != ".yaml" {
			return nil
		}

		if filepath.Base(path) == metaFile {
			b, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read %s: %w", path, err)
			}
			var t Track
			if err := yaml.Unmarshal(b, &t); err != nil {
				return fmt.Errorf("parse %s: %w", path, err)
			}
			p, collection, err := dirCollection(root, path)
			if err != nil {
				return err
			}
			trackMeta[p+"/"+collection] = t
			return nil
		}

		b, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}

		var docs map[string]Scenario
		if err := yaml.Unmarshal(b, &docs); err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}

		keys := make([]string, 0, len(docs))
		for k := range docs {
			keys = append(keys, k)
		}
		sort.Strings(keys) // deterministic load order

		for _, key := range keys {
			s := docs[key]
			s.ID = key // map key is the canonical id
			if ids[s.ID] {
				return fmt.Errorf("duplicate scenario id %q (%s)", s.ID, path)
			}

			p, collection, err := dirCollection(root, path)
			if err != nil {
				return err
			}
			s.Path, s.Collection = p, collection

			if err := validateScenario(s); err != nil {
				return err
			}

			scenarios = append(scenarios, s)
			ids[s.ID] = true
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	for i := range scenarios {
		s := &scenarios[i]
		t, ok := trackMeta[s.Path+"/"+s.Collection]
		if !ok {
			t.Name = titleCase(s.Path)
		}
		if t.Name == "" {
			t.Name = titleCase(s.Path)
		}
		s.TrackName, s.TrackDescription, s.TrackListed = t.Name, t.Description, t.IsListed()
		if t.Order != nil {
			s.TrackOrder, s.TrackHasOrder = *t.Order, true
		}
		s.TrackNext = t.Next
		s.TrackDone = t.Done
		s.TrackImage, s.TrackMemory, s.TrackCPUs = t.Image, t.Memory, t.CPUs
	}

	return scenarios, nil
}

// Tracks groups the scenarios by path and collection, ordered the way the menu
// shows them: explicit order first, then name.
func (s Scenarios) Tracks() []TrackInfo {
	byKey := make(map[string]*TrackInfo)
	for i := range s {
		sc := &s[i]
		if !sc.TrackListed {
			continue
		}
		key := sc.Path + "/" + sc.Collection
		t, ok := byKey[key]
		if !ok {
			t = &TrackInfo{
				Path:        sc.Path,
				Collection:  sc.Collection,
				Name:        sc.TrackName,
				Description: sc.TrackDescription,
				Order:       sc.TrackOrder,
				HasOrder:    sc.TrackHasOrder,
			}
			byKey[key] = t
		}
		t.Count++
	}

	out := make([]TrackInfo, 0, len(byKey))
	for _, t := range byKey {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool {
		// A track without an explicit order follows the ordered ones; an
		// explicit 0 is a position, and sorts first.
		if out[i].HasOrder != out[j].HasOrder {
			return out[i].HasOrder
		}
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// trackExists reports whether spec ("path" or "path/collection") names a
// listed track.
func trackExists(s Scenarios, spec string) bool {
	for i := range s {
		sc := &s[i]
		if !sc.TrackListed {
			continue
		}
		if sc.Path == spec || sc.Path+"/"+sc.Collection == spec {
			return true
		}
	}
	return false
}

// titleCase is the fallback label for a track without _track.yaml.
func titleCase(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// dirCollection returns path and collection from root/<path>/<collection>/.
// Both segments are required; the collection is only a grouping label.
func dirCollection(rootDir, file string) (path, collection string, err error) {
	rel, err := filepath.Rel(rootDir, filepath.Dir(file))
	if err != nil {
		return "", "", err
	}

	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 || parts[0] == "" || parts[0] == "." || parts[1] == "" {
		return "", "", fmt.Errorf("scenario outside path/collection dirs: %s", file)
	}

	return parts[0], parts[1], nil
}

// checkOrder rejects duplicate orders in one track so progression stays
// unambiguous. The same order in different tracks is fine.
func checkOrder(scenarios Scenarios) error {
	seen := make(map[string]map[int]string) // "path/collection" -> order -> id
	for _, s := range scenarios {
		track := s.Path + "/" + s.Collection
		orders, ok := seen[track]
		if !ok {
			orders = make(map[int]string)
			seen[track] = orders
		}

		if prev, dup := orders[s.Order]; dup {
			return fmt.Errorf("duplicate order %d in %s (%s and %s)", s.Order, track, prev, s.ID)
		}

		orders[s.Order] = s.ID
	}
	return nil
}

func (s Scenario) Task() Task {
	return Task{
		ID:           s.ID,
		Title:        s.Title,
		Collection:   s.Collection,
		Instructions: s.Instructions,
		Path:         s.Path,
		Order:        s.Order,
		Links:        s.Links,
	}
}

// Summary returns the list view: navigation only.
func (s Scenario) Summary() Summary {
	return Summary{
		ID:         s.ID,
		Title:      s.Title,
		Collection: s.Collection,
		Path:       s.Path,
		Order:      s.Order,
	}
}

// ValidateSolution validates a scenario solution in a given container. It
// stops at the first failing check, which is all a training verdict needs.
func (s Scenario) ValidateSolution(c *container.Container) bool {
	if c == nil {
		log.Warnf("validate: container is nil, cannot validate")
		return false
	}

	for _, check := range s.Checks {
		if !s.checkPasses(c, check) {
			return false
		}
	}

	return true
}

// Report runs every check and returns the full result, including checks after
// the first failure. A report needs the whole picture, not just the verdict.
func (s Scenario) Report(c *container.Container) []CheckResult {
	out := make([]CheckResult, 0, len(s.Checks))
	for i, check := range s.Checks {
		name := strings.TrimSpace(check.Name)
		authored := name != ""
		if !authored {
			name = fmt.Sprintf("Check %d", i+1)
		}
		passed := c != nil && s.checkPasses(c, check)
		out = append(out, CheckResult{Name: name, Passed: passed, Authored: authored})
	}
	return out
}

func (s Scenario) checkPasses(c *container.Container, check Check) bool {
	log.Debug("check", "id", s.ID, "run", check.Run)

	out, err := c.ExecNoninteractive(check.Run...).CombinedOutput()
	if err != nil {
		log.Debug("check failed", "id", s.ID, "err", err, "output", clip(string(out), 300))
		return false
	}

	if check.Equals != "" {
		got := strings.Trim(string(out), " \r\n\t")
		if !bytes.Equal([]byte(check.Equals), []byte(got)) {
			log.Debug("check mismatch", "id", s.ID, "got", clip(got, 300), "want", clip(check.Equals, 300))
			return false
		}
	}

	return true
}

// clip trims and shortens a check message for the debug log.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// MissingCommands returns required commands that never appear in the input
// lines. Matching uses only the command word; flags, paths, arguments, and
// leading VAR=value assignments are ignored.
//
// Advisory only: ValidateSolution decides the verdict.
func (s Scenario) MissingCommands(lines []string) []string {
	if len(s.RequiredCommands) == 0 {
		return nil
	}

	seen := make(map[string]struct{})
	for _, line := range lines {
		for _, cmd := range commandWords(line) {
			seen[cmd] = struct{}{}
		}
	}

	var missed []string
	for _, req := range s.RequiredCommands {
		req = strings.TrimSpace(req)
		if req == "" {
			continue
		}
		if _, ok := seen[req]; !ok {
			missed = append(missed, req)
		}
	}

	return missed
}

// commandWords returns the command word of each simple command in a line.
func commandWords(line string) []string {
	var words []string

	for _, part := range strings.FieldsFunc(line, func(r rune) bool {
		return r == '\n' || r == ';' || r == '|' || r == '&'
	}) {
		fields := strings.Fields(part)
		for len(fields) > 0 && isAssignment(fields[0]) {
			fields = fields[1:]
		}
		if len(fields) > 0 {
			words = append(words, fields[0])
		}
	}

	return words
}

// isAssignment reports whether s is a leading VAR=value assignment.
func isAssignment(s string) bool {
	name, _, ok := strings.Cut(s, "=")
	if !ok || name == "" {
		return false
	}

	for _, r := range name {
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}

	return true
}

// Summaries returns all scenarios sorted by path, collection, order, then ID.
func (s Scenarios) Summaries() []Summary {
	out := make([]Summary, 0, len(s))
	for _, sc := range s {
		out = append(out, sc.Summary())
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		if out[i].Collection != out[j].Collection {
			return out[i].Collection < out[j].Collection
		}
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})

	return out
}

// FirstByID returns the alphabetically first scenario ID. It is the
// content-free fallback when no entry scenario is configured.
func (s Scenarios) FirstByID() *Scenario {
	if len(s) == 0 {
		return nil
	}

	// Never make unlisted content the default entry: it is not in the menu, so
	// nobody would know why they landed there. Fall back only if nothing is
	// listed.
	var first *Scenario
	for i := range s {
		sc := &s[i]
		if !sc.TrackListed {
			continue
		}
		if first == nil || sc.ID < first.ID {
			first = sc
		}
	}
	if first != nil {
		return first
	}

	first = &s[0]
	for i := 1; i < len(s); i++ {
		if s[i].ID < first.ID {
			first = &s[i]
		}
	}
	return first
}

// ByPath returns the scenarios of one path ordered for progression.
func (s Scenarios) ByPath(path string) Scenarios {
	var out Scenarios
	for _, sc := range s {
		if sc.Path == path {
			out = append(out, sc)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})

	return out
}

// ByTrack returns the scenarios of one track ordered for progression. A track
// is path + collection: docker/basics and docker/compose are different tracks
// even though they share the docker path.
func (s Scenarios) ByTrack(path, collection string) Scenarios {
	var out Scenarios
	for _, sc := range s {
		if sc.Path == path && sc.Collection == collection {
			out = append(out, sc)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})

	return out
}

// NextInPath returns the next scenario in id's own track, or nil at the end
// of the track or for unknown IDs. Tracks never cross.
func (s Scenarios) NextInPath(id string) *Scenario {
	cur, err := s.Get(id)
	if err != nil {
		return nil
	}

	for _, sc := range s.ByTrack(cur.Path, cur.Collection) {
		if sc.Order > cur.Order {
			next := sc
			return &next
		}
	}

	return nil
}

// Get returns a specific scenario by id or ErrNotFound.
func (s Scenarios) Get(id string) (*Scenario, error) {
	for i := range s {
		if s[i].ID == id {
			return &s[i], nil
		}
	}
	return nil, ErrNotFound
}

// FirstInPath returns the first scenario in id's own track, or nil for an
// unknown ID. It is the reset-progress target.
func (s Scenarios) FirstInPath(id string) *Scenario {
	cur, err := s.Get(id)
	if err != nil {
		return nil
	}

	byTrack := s.ByTrack(cur.Path, cur.Collection)
	if len(byTrack) == 0 {
		return nil
	}

	first := byTrack[0]
	return &first
}
