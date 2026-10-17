package public

import (
	"html/template"
	"strings"
)

// this file keeps template funcs.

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

func markdown(s string) template.HTML {
	var b strings.Builder
	if err := md.Convert([]byte(s), &b); err != nil {
		log.Errorf("md: convert: %s", err)
		return template.HTML(template.HTMLEscapeString(s))
	}
	return template.HTML(b.String())
}

func pluralize(list []string) string {
	if len(list) == 1 {
		return "it"
	}
	return "them"
}
