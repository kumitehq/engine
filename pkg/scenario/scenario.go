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

	"github.com/tjblackheart/tpg/pkg/container"
	"github.com/tjblackheart/tpg/pkg/logger"
	"gopkg.in/yaml.v3"
)

type (
	// Scenario defines one exercise.
	// ID is derived from the YAML map key, never from the document itself, so
	// there is one identifier per task and no duplication to drift.
	// TODO: refactor to DB storage and define on import.
	Scenario struct {
		ID               string   `yaml:"-" json:"id"`
		Title            string   `yaml:"title" json:"title"`
		Instructions     string   `yaml:"instructions" json:"instructions"`
		Hints            []string `yaml:"hints" json:"hints"`
		RequiredCommands []string `yaml:"required_commands" json:"required_commands"`
		Checks           []Check  `yaml:"checks" json:"-"`
		Order            int      `yaml:"order" json:"order"`
		// Fixtures seed the container before the shell starts. Server-only:
		// they never leave the backend, exactly like Checks. See seed.go.
		Files []File   `yaml:"files" json:"-"`
		Setup []string `yaml:"setup" json:"-"`
		// Reset controls the pre-seed wipe of /workspace. Absent (nil) means
		// true: a fresh connect must never inherit a recycled container's
		// files. A task built on its predecessor's state sets reset: false.
		Reset *bool `yaml:"reset" json:"-"`
		// Path and Tier are derived from location, i.e. "root/<path>/<tier>"
		Path string `yaml:"-" json:"path"`
		Tier string `yaml:"-" json:"tier"`
	}

	// File is one fixture written into the container before the shell
	// starts. Content is piped over exec stdin and never interpolated into
	// a shell, so arbitrary bytes are safe; only Path is argv-passed.
	File struct {
		Path    string `yaml:"path"`
		Content string `yaml:"content"`
	}

	Scenarios []Scenario

	// Task defines one scenario to be handled by the user.
	// It only contains data needed to get started, but not the solution.
	Task struct {
		ID           string `json:"id"`
		Title        string `json:"title"`
		Tier         string `json:"tier"`
		Instructions string `json:"instructions"`
		// Checkable reports whether the task has anything to check: the
		// frontend shows the check button only then (unchecked tasks would
		// always read valid).
		// TODO: as of now every task is checkable. still needed?
		Checkable bool   `json:"checkable"`
		Path      string `json:"path"`
		Order     int    `json:"order"`
	}

	// Summary is the cheat-free list view of a scenario: enough to
	// navigate, nothing to solve with. Used by list and path endpoints.
	Summary struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Tier  string `json:"tier"`
		Path  string `json:"path"`
		Order int    `json:"order"`
	}

	// Path groups scenarios into a track (linux, docker, ...).
	Path struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Count int    `json:"count"`
	}

	// Hint is a single numbered hint. Clients walk n = 1..Total;
	// past-the-end 404s, which is how the client learns the count.
	Hint struct {
		N     int    `json:"n"`
		Text  string `json:"text"`
		Total int    `json:"total"`
	}

	// Check defines what is needed to verdict a scenario.
	Check struct {
		Run    []string `yaml:"run"`
		Equals string   `yaml:"equals"`
	}

	// Verdict is the end result on check.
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
// id → scenario; the scenario path comes from the file's directory
// relative to rootDir. Duplicate ids or duplicate orders within a path
// are load errors: content mistakes must fail startup, not ship silently.
func Load(rootDir string) (Scenarios, error) {
	var scenarios Scenarios
	lookup = make(map[string]int) // reset for tests

	err := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".yaml" {
			return err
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

			p, tier, err := dirTier(rootDir, path)
			if err != nil {
				return err
			}
			s.Path, s.Tier = p, tier

			if err := validateFixtures(s); err != nil {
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

	return scenarios, nil
}

// dirTier returns the scenario path and tier from the file location:
// root/<path>/<tier>/.... Both segments are required and tier must be
// free or pro — anything else is a content mistake that must fail
// startup, not ship silently (a misplaced premium task is either given
// away or invisible).
func dirTier(rootDir, file string) (path, tier string, err error) {
	rel, err := filepath.Rel(rootDir, filepath.Dir(file))
	if err != nil {
		return "", "", err
	}

	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 || parts[0] == "" || parts[0] == "." {
		return "", "", fmt.Errorf("task outside path/tier dirs: %s", file)
	}

	if parts[1] != "free" && parts[1] != "pro" {
		return "", "", fmt.Errorf("unknown tier dir %q (%s): want free or pro", parts[1], file)
	}

	return parts[0], parts[1], nil
}

// checkOrder rejects duplicate orders within a path+tier track:
// progression must be unambiguous, and a copy-paste mistake should fail
// startup, not ship. Same order across tracks is fine.
func checkOrder(scenarios Scenarios) error {
	seen := make(map[string]map[int]string) // "path/tier" -> order -> id
	for _, s := range scenarios {
		track := s.Path + "/" + s.Tier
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
		Tier:         s.Tier,
		Instructions: s.Instructions,
		Path:         s.Path,
		Order:        s.Order,
		Checkable:    len(s.Checks) > 0,
	}
}

// Summary returns the cheat-free list view: navigation only.
func (s Scenario) Summary() Summary {
	return Summary{
		ID:    s.ID,
		Title: s.Title,
		Tier:  s.Tier,
		Path:  s.Path,
		Order: s.Order,
	}
}

// ValidateSolution validates a scenario solution in a given container.
func (s Scenario) ValidateSolution(c *container.Container) bool {
	if c == nil {
		log.Warnf("validate: container is nil, cannot validate")
		return false
	}

	for _, check := range s.Checks {
		out, err := c.ExecNoninteractive(check.Run...).CombinedOutput()
		if err != nil {
			return false
		}

		if check.Equals != "" {
			out = []byte(strings.Trim(string(out), " \r\n\t"))
			if !bytes.Equal([]byte(check.Equals), out) {
				return false
			}
		}
	}

	return true
}

// MissingCommands returns the required commands that never appear in the
// captured input lines. A requirement is met by the command word alone:
// flags, paths and arguments are ignored, so any invocation counts. A line
// may hold several simple commands (shell separators split it), and leading
// VAR=value assignments are skipped to reach the command.
//
// Advisory only: the verdict is the end-state checks (ValidateSolution).
// This feeds the "you got there without ..." note, it never gates.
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

// commandWords extracts the command word of every simple command in a line.
// Shell separators split a line into simple commands; a leading run of
// VAR=value assignments is discarded, since the command follows them.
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

// Summaries returns all scenarios as summaries, path-then-order stable.
func (s Scenarios) Summaries() []Summary {
	out := make([]Summary, 0, len(s))
	for _, sc := range s {
		out = append(out, sc.Summary())
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})

	return out
}

// Paths returns path metadata derived from loaded scenarios, sorted by id.
func (s Scenarios) Paths() []Path {
	counts := make(map[string]int)
	for _, sc := range s {
		counts[sc.Path]++
	}

	out := make([]Path, 0, len(counts))
	for id, n := range counts {
		title := id
		if title == "" {
			title = "general"
		} else {
			title = strings.ToUpper(title[:1]) + title[1:]
		}
		out = append(out, Path{ID: id, Title: title, Count: n})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })

	return out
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

// NextInPath returns the scenario following id in its own path track
// (order ascending), or nil at the end of the path or for unknown ids.
// Tracks never cross: the last linux task has no next even if other
// paths hold higher orders.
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

// FirstInPath returns the first scenario of id's own path track (order
// ascending), or nil for unknown ids. It is the reset-progress target and
// mirrors NextInPath: tracks never cross.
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
