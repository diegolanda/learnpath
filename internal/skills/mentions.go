package skills

import (
	"strings"
	"unicode"
)

const longestMentionWords = 3

const mentionSeparators = ",;:!?()[]{}\"'/*_`|<>•"

var lowercaseIsNotASkill = map[string]bool{"go": true, "rest": true, "shell": true, "spring": true, "lambda": true, "design": true, "mobile": true}

var pluralIsNotASkill = map[string]bool{"node": true}

func (g *Graph) Mentions(text string) []Skill {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(mentionSeparators, r)
	})
	for i, w := range words {
		words[i] = strings.TrimRight(w, ".")
	}
	var found []Skill
	seen := map[ID]bool{}
	for i := 0; i < len(words); i++ {
		for n := min(longestMentionWords, len(words)-i); n > 0; n-- {
			phrase := strings.Join(words[i:i+n], " ")
			s, ok := g.findSingular(phrase, n == 1)
			if !ok {
				continue
			}
			if !seen[s.ID] {
				seen[s.ID] = true
				found = append(found, s)
			}
			i += n - 1
			break
		}
	}
	return found
}

func (g *Graph) findSingular(phrase string, oneWord bool) (Skill, bool) {
	for _, form := range singularForms(phrase) {
		if oneWord && isEnglishWord(form, form != phrase) {
			continue
		}
		if s, ok := g.FindByName(form); ok {
			return s, true
		}
	}
	return Skill{}, false
}

func isEnglishWord(form string, stripped bool) bool {
	return lowercaseIsNotASkill[form] || (stripped && pluralIsNotASkill[strings.ToLower(form)])
}

func singularForms(phrase string) []string {
	forms := []string{phrase}
	for _, suffix := range []string{"es", "s"} {
		stem, ok := strings.CutSuffix(phrase, suffix)
		if ok && len(stem) >= 2 && !strings.HasSuffix(stem, " ") {
			forms = append(forms, stem)
		}
	}
	return forms
}
