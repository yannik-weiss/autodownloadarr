package release

import (
	"slices"
	"strings"
)

// RequiredOverride replaces the required words of a profile and how many of
// them must match.
type RequiredOverride struct {
	Words []string `json:"words"`
	// Mode is "any" or "all", like Profile.RequiredMode.
	Mode string `json:"mode"`
}

// WordOverrides replaces word rules of a profile for one movie or series.
// A nil field keeps the profile's rule; a set field replaces it, so an empty
// list removes the rule.
type WordOverrides struct {
	Required  *RequiredOverride `json:"required,omitempty"`
	Forbidden *[]string         `json:"forbidden,omitempty"`
	Preferred *[]WordScore      `json:"preferred,omitempty"`
}

// IsZero reports whether nothing is overridden.
func (o WordOverrides) IsZero() bool {
	return o.Required == nil && o.Forbidden == nil && o.Preferred == nil
}

// Apply returns p with the overridden rules replaced.
func (o WordOverrides) Apply(p Profile) Profile {
	if o.Required != nil {
		p.RequiredWords = slices.Clone(o.Required.Words)
		p.RequiredMode = o.Required.Mode
	}
	if o.Forbidden != nil {
		p.ForbiddenWords = slices.Clone(*o.Forbidden)
	}
	if o.Preferred != nil {
		p.PreferredWords = slices.Clone(*o.Preferred)
	}
	return p
}

// Normalized trims the terms and drops empty ones.
func (o WordOverrides) Normalized() WordOverrides {
	if o.Required != nil {
		mode := strings.TrimSpace(o.Required.Mode)
		if mode == "" {
			mode = "any"
		}
		o.Required = &RequiredOverride{Words: cleanTerms(o.Required.Words), Mode: mode}
	}
	if o.Forbidden != nil {
		f := cleanTerms(*o.Forbidden)
		o.Forbidden = &f
	}
	if o.Preferred != nil {
		p := []WordScore{}
		for _, w := range *o.Preferred {
			if t := strings.TrimSpace(w.Term); t != "" {
				p = append(p, WordScore{Term: t, Score: w.Score})
			}
		}
		o.Preferred = &p
	}
	return o
}

// Validate checks the overridden rules, e.g. that regular expressions
// compile.
func (o WordOverrides) Validate() error {
	return o.Apply(Profile{}).Validate()
}

func cleanTerms(terms []string) []string {
	out := []string{}
	for _, t := range terms {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// ProfileRejection reports whether a stored verdict ("code" or "code:
// detail") comes from the profile rules, as opposed to checks of the search
// context such as a wrong movie or episode.
func ProfileRejection(rejected string) bool {
	code, _, _ := strings.Cut(rejected, ":")
	switch code {
	case RejectResolutionHigh, RejectResolutionLow, RejectRequired, RejectForbidden,
		RejectLowQuality, RejectTooSmall, RejectTooLarge, RejectPassword:
		return true
	}
	return false
}
