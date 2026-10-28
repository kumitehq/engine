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

type (
	// Scenario defines one exercise.
	// ID comes from the YAML map key, so there is one identifier per scenario
	// and no copy to drift.
	// TODO: move scenario storage behind an import step.
	Scenario struct {
		ID               string   `yaml:"-" json:"id"`
		Title            string   `yaml:"title" json:"title"`
		Instructions     string   `yaml:"instructions" json:"instructions"`
		Hints            []string `yaml:"hints" json:"hints"`
		RequiredCommands []string `yaml:"required_commands" json:"required_commands"`
		Checks           []Check  `yaml:"checks" json:"-"`
		Order            int      `yaml:"order" json:"order"`
		// Fixtures are server-only and never reach the client. See seed.go.
		Files []File   `yaml:"files" json:"-"`
		Setup []string `yaml:"setup" json:"-"`
		// Reset wipes /workspace before seeding. Nil means true, so a recycled
		// container cannot leak files. Set false to build on the previous scenario.
		Reset *bool `yaml:"reset" json:"-"`
		// Path and Collection come from the directory layout. Collection is an
		// opaque grouping label; content decides what it means.
		Path       string `yaml:"-" json:"path"`
		Collection string `yaml:"-" json:"collection"`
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
		ID           string `json:"id"`
		Title        string `json:"title"`
		Collection   string `json:"collection"`
		Instructions string `json:"instructions"`
		Path         string `json:"path"`
		Order        int    `json:"order"`
	}

	// Summary is the list view: enough to navigate, no solution data.
	Summary struct {
		ID         string `json:"id"`
		Title      string `json:"title"`
		Collection string `json:"collection"`
		Path       string `json:"path"`
		Order      int    `json:"order"`
	}

	// Check is one end-state probe.
	Check struct {
		Run    []string `yaml:"run"`
		Equals string   `yaml:"equals"`
	}

	// Verdict is the result of a check run.
	Verdict struct {
		Valid bool `json:"valid"`
	}
)

var (
	log         = logger.New("scenario")
	lookup      = make(map[string]int)
	ErrNotFound = errors.New("scenario not found")
)

// Load reads all YAML scenarios below rootDir. Each file holds a map of
// id to scenario; path and collection come from the directory. Duplicate IDs
// or orders fail startup.
func Load(rootDir string) (Scenarios, error) {
	var scenarios Scenarios
	lookup = make(map[string]int) // reset for tests

	root, err := filepath.EvalSymlinks(rootDir)
	if err != nil {
		return nil, fmt.Errorf("resolve scenarios root %s: %w", rootDir, err)
	}

	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || filepath.Ext(path) != ".yaml" {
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
			if _, dup := lookup[s.ID]; dup {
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
			lookup[s.ID] = len(scenarios) - 1
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	if err := checkOrder(scenarios); err != nil {
		return nil, err
	}

	tracks := make(map[string]int)
	for _, s := range scenarios {
		tracks[s.Path+"/"+s.Collection]++
	}
	log.Debug("load", "count", len(scenarios), "root", rootDir, "tracks", tracks)

	return scenarios, nil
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

// ValidateSolution validates a scenario solution in a given container.
func (s Scenario) ValidateSolution(c *container.Container) bool {
	if c == nil {
		log.Warnf("validate: container is nil, cannot validate")
		return false
	}

	for _, check := range s.Checks {
		log.Debug("check", "id", s.ID, "run", check.Run)

		out, err := c.ExecNoninteractive(check.Run...).CombinedOutput()
		if err != nil {
			log.Debug("check failed", "id", s.ID, "err", err, "output", clip(string(out), 300))
			return false
		}

		if check.Equals != "" {
			out = []byte(strings.Trim(string(out), " \r\n\t"))
			if !bytes.Equal([]byte(check.Equals), out) {
				log.Debug("check mismatch", "id", s.ID, "got", clip(string(out), 300), "want", clip(check.Equals, 300))
				return false
			}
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

	first := s[0]
	for _, sc := range s[1:] {
		if sc.ID < first.ID {
			first = sc
		}
	}

	return &first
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

// NextInPath returns the next scenario in id's own path, or nil at the end
// of the path or for unknown IDs. Tracks never cross.
func (s Scenarios) NextInPath(id string) *Scenario {
	cur, err := s.Get(id)
	if err != nil {
		return nil
	}

	for _, sc := range s.ByPath(cur.Path) {
		if sc.Order > cur.Order {
			next := sc
			return &next
		}
	}

	return nil
}

// Get returns a specific scenario by id or ErrNotFound.
func (s Scenarios) Get(id string) (*Scenario, error) {
	if i, ok := lookup[id]; ok {
		return &s[i], nil
	}
	return nil, ErrNotFound
}

// FirstInPath returns the first scenario in id's own path, or nil for an
// unknown ID. It is the reset-progress target.
func (s Scenarios) FirstInPath(id string) *Scenario {
	cur, err := s.Get(id)
	if err != nil {
		return nil
	}

	byPath := s.ByPath(cur.Path)
	if len(byPath) == 0 {
		return nil
	}

	first := byPath[0]
	return &first
}
