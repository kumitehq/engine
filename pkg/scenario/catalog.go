package scenario

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Catalog is the current scenario set plus the roots it came from. Requests
// read Current without locking. Reload swaps in a new set and keeps the old
// one if the new content does not parse.
type Catalog struct {
	roots []string

	mu       sync.Mutex
	current  atomic.Pointer[Scenarios]
	hash     string
	stamp    string
	loadedAt time.Time
	lastErr  string
}

// Status is the last load result. It is used for logs and tests, not in http calls
type Status struct {
	Roots     []string
	Scenarios int
	Hash      string
	LoadedAt  time.Time
	LastError string
}

// NewCatalogFor builds a catalog from an already loaded set.
func NewCatalogFor(s Scenarios, roots ...string) *Catalog {
	c := &Catalog{roots: append([]string(nil), roots...)}
	c.set(s)
	c.stamp = fingerprint(c.roots)
	return c
}

// Current returns the current immutable snapshot.
func (c *Catalog) Current() Scenarios {
	p := c.current.Load()
	if p == nil {
		return nil
	}
	return *p
}

// Reload reads the roots again and swaps the snapshot. On failure the previous
// snapshot stays current.
func (c *Catalog) Reload() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	stamp := fingerprint(c.roots)
	s, err := Load(c.roots...)
	if err != nil {
		c.stamp = stamp
		c.lastErr = err.Error()
		log.Errorf("content: reload failed, keeping previous: %v", err)
		return err
	}

	if len(s) == 0 {
		err := errors.New("no scenarios")
		c.stamp = stamp
		c.lastErr = err.Error()
		log.Errorf("content: reload failed, keeping previous: %v", err)
		return err
	}

	c.set(s)
	c.stamp = stamp
	c.lastErr = ""

	log.Debugf("content: loaded count=%d hash=%s roots=%v", len(s), c.hash, c.roots)
	return nil
}

// Watch polls all roots at N seconds and reloads when their files change.
// The returned function stops the poller.
func (c *Catalog) Watch(interval time.Duration) func() {
	if interval <= 0 {
		interval = 5 * time.Second
	}

	done := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if c.changed() {
					_ = c.Reload()
				}
			case <-done:
				return
			}
		}
	}()

	return func() { once.Do(func() { close(done) }) }
}

func (c *Catalog) changed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return fingerprint(c.roots) != c.stamp
}

func (c *Catalog) set(s Scenarios) {
	snapshot := append(Scenarios(nil), s...)
	c.current.Store(&snapshot)
	c.hash = hashScenarios(snapshot)
	c.loadedAt = time.Now()
}

// Status returns the last load result.
func (c *Catalog) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Status{
		Roots:     append([]string(nil), c.roots...),
		Scenarios: len(c.Current()),
		Hash:      c.hash,
		LoadedAt:  c.loadedAt,
		LastError: c.lastErr,
	}
}

func hashScenarios(s Scenarios) string {
	b, err := json.Marshal(s)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// fingerprint identifies the roots by file path, size and modification time.
// It does not parse content.
func fingerprint(roots []string) string {
	var b strings.Builder
	for _, rootDir := range roots {
		root, err := filepath.EvalSymlinks(rootDir)
		if err != nil {
			continue
		}

		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".yaml" {
				return nil
			}

			info, err := d.Info()
			if err != nil {
				return nil
			}

			b.WriteString(path)
			b.WriteByte(0)
			b.WriteString(strconv.FormatInt(info.Size(), 10))
			b.WriteByte(0)
			b.WriteString(strconv.FormatInt(info.ModTime().UnixNano(), 10))
			b.WriteByte('\n')

			return nil
		})
	}
	return b.String()
}
