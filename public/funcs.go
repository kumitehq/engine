package public

import (
	"html/template"
	"strings"
)

// this file keeps template funcs.

// join joins a []string with sep, for template lists (e.g. command names).
func join(items []string, sep string) string {
	return strings.Join(items, sep)
}

func asset(key string) any {
	if manifest == nil {
		log.Errorf("manifest: asset: cannot lookup: manifest is nil")
		return ""
	}
	e := manifest.entry(key)
	if e == nil {
		log.Warnf("asset: no entry for key %s", key)
		return ""
	}
	s, _ := e["file"]
	return s
}

func markdown(src string) template.HTML {
	var b strings.Builder
	if err := md.Convert([]byte(src), &b); err != nil {
		log.Errorf("md: convert: %s", err)
		return template.HTML(template.HTMLEscapeString(src))
	}
	return template.HTML(b.String())
}
