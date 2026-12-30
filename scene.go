package main

import (
	"errors"
	"slices"
	"strings"
)

type sceneLook struct {
	Frame      string `json:"frame"`
	Background string `json:"background"`
	Dim        int    `json:"dim"`
	Light      int    `json:"light"`
	Sign       string `json:"sign"`
	SignText   string `json:"sign_text"`
}
type scenePreset struct {
	Name string    `json:"name"`
	Look sceneLook `json:"look"`
}
type sceneConfig struct {
	Look    sceneLook     `json:"look"`
	Presets []scenePreset `json:"presets"`
}

func validLook(s sceneLook) bool {
	return slices.Contains([]string{"deco", "multiplex", "classic", "minimal", "neon", "walnut"}, s.Frame) &&
		slices.Contains([]string{"deco", "modern", "palace"}, s.Background) &&
		s.Dim >= 30 && s.Dim <= 90 && s.Light >= 0 && s.Light <= 100 &&
		slices.Contains([]string{"auto", "now", "soon", "custom", "off"}, s.Sign) &&
		(s.SignText == "" || validText(s.SignText, 96)) &&
		(s.Sign != "custom" || s.SignText != "")
}
func validateScene(s *sceneConfig) error {
	if s == nil || !validLook(s.Look) || s.Presets == nil || len(s.Presets) > 12 {
		return errors.New("Invalid theater scene or too many presets (maximum 12).")
	}
	for i, p := range s.Presets {
		if !validText(p.Name, 60) || !validLook(p.Look) {
			return errors.New("Invalid scene preset.")
		}
		for _, old := range s.Presets[:i] {
			if strings.EqualFold(old.Name, p.Name) {
				return errors.New("Preset names must be unique.")
			}
		}
	}
	return nil
}
