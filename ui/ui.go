package ui

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"strings"

	"github.com/tjblackheart/kumite-engine/pkg/logger"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer/html"
)

const (
	pagesRoot    = "pages"
	partialsRoot = "partials"
)

var (
	//go:embed templates/*
	templates embed.FS

	//go:embed assets/dist/*
	Assets embed.FS

	pages    map[string]*template.Template
	partials map[string]*template.Template
	manifest Manifest

	log = logger.New("ui")
	md  = goldmark.New(goldmark.WithRendererOptions(html.WithHardWraps()))
)

func ParseTemplates() error {
	var err error
	pages = make(map[string]*template.Template)
	partials = make(map[string]*template.Template)

	manifest, err = parseManifest()
	if err != nil {
		return fmt.Errorf("parse manifest: %s", err)
	}

	parts := []string{"templates/base.gohtml", "templates/partials/*.gohtml"}
	if err := walk(pagesRoot, pages, parts); err != nil {
		return fmt.Errorf("pages: %w", err)
	}

	parts = []string{"templates/partials/*.gohtml"}
	if err := walk(partialsRoot, partials, parts); err != nil {
		return fmt.Errorf("partials: %w", err)
	}

	return nil
}

func GetPage(name string) (*template.Template, error) {
	if p, ok := pages[name]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("page '%s' not in map", name)
}

func GetPartial(name string) (*template.Template, error) {
	if p, ok := partials[name]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("partial '%s' not in map", name)
}

func walk(root string, dst map[string]*template.Template, parts []string) error {
	return fs.WalkDir(templates, "templates/"+root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || !strings.HasSuffix(d.Name(), ".gohtml") {
			return nil
		}

		name := strings.Replace(path, "templates/", "", 1) // keep nested subdirs
		patterns := append(append([]string{}, parts...), "templates/"+name)
		funcs := template.FuncMap{
			"asset":     asset,
			"md":        markdown,
			"join":      join,
			"pluralize": pluralize,
		}

		t, err := template.New(name).Funcs(funcs).ParseFS(templates, patterns...)
		if err != nil {
			return fmt.Errorf("parse template '%s': %w", path, err)
		}

		dst[name] = t

		return nil
	})
}
