package public

import (
	"embed"
	"fmt"
	"html/template"

	"github.com/tjblackheart/tpg/logger"
)

var (
	//go:embed templates/*
	templates embed.FS

	//go:embed assets/dist/*
	Assets embed.FS

	pages map[string]*template.Template
	mf    Manifest

	log = logger.New("public")
)

func init() {
	var err error

	pages = make(map[string]*template.Template)
	mf, err = parseManifest()
	if err != nil {
		log.Warnf("parse manifest: %s", err)
	}

	funcs := template.FuncMap{
		"asset": func(key string) any {
			e := mf.entry(key)
			if e == nil {
				log.Warnf("asset: no entry for key %s", key)
				return ""
			}
			s, _ := e["file"]
			return s
		},
	}

	for _, p := range []string{"index"} {
		pages[p] = template.Must(template.New(p).Funcs(funcs).ParseFS(
			templates,
			"templates/base.gohtml",
			"templates/partials/*.gohtml",
			"templates/pages/"+p+".gohtml",
		))
	}
}

func GetPage(name string) (*template.Template, error) {
	if p, ok := pages[name]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("no page %q in map", name)
}
