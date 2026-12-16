package domain

import (
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type AcademicRule struct {
	Code     string
	Patterns []string
}

type AcademicPolicy struct{ patterns []string }

func NewAcademicPolicy(version int, rules []AcademicRule) (*AcademicPolicy, error) {
	if version != 1 || len(rules) == 0 {
		return nil, fmt.Errorf("academic policy requires version 1 and nonempty rules")
	}
	p := &AcademicPolicy{}
	codes := map[string]bool{}
	for _, rule := range rules {
		if strings.TrimSpace(rule.Code) == "" || codes[rule.Code] || len(rule.Patterns) == 0 {
			return nil, fmt.Errorf("invalid or duplicate academic rule")
		}
		codes[rule.Code] = true
		for _, raw := range rule.Patterns {
			pattern := screeningText(raw)
			if len(strings.Fields(pattern)) < 2 {
				return nil, fmt.Errorf("academic rules must use explicit phrases, not single keywords")
			}
			p.patterns = append(p.patterns, " "+pattern+" ")
		}
	}
	return p, nil
}

// Screening normalization never changes the submitted/stored content. Whole
// phrases are matched independently in each field, including meeting details.
func (p *AcademicPolicy) Check(fields ...string) error {
	for _, field := range fields {
		text := " " + screeningText(field) + " "
		for _, pattern := range p.patterns {
			if strings.Contains(text, pattern) {
				return &Error{Kind: InvalidInput, Code: "ACADEMIC_CONTENT_PROHIBITED", Message: "Remove requests for exam impersonation, submitted work done by others, cheating, fabricated results or unreleased exam materials."}
			}
		}
	}
	return nil
}

func screeningText(text string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(text)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if r == 'đ' {
			r = 'd'
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
