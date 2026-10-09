package public

import (
	"encoding/json"
	"fmt"
)

type Manifest map[string]map[string]any

func parseManifest() (Manifest, error) {
	mf := make(Manifest)

	b, err := Assets.ReadFile("assets/dist/manifest.json")
	if err != nil {
		return mf, fmt.Errorf("error parsing manifest: %s", err)
	}

	if err := json.Unmarshal(b, &mf); err != nil {
		return mf, fmt.Errorf("unmarshal manifest: %s", err)
	}

	return mf, nil
}

func (mf Manifest) entry(key string) map[string]any {
	return mf[key]
}
