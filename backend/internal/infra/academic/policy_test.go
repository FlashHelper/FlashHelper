package academic

import (
	"encoding/json"
	"strings"
	"testing"

	"FlashHelper/data"
	"FlashHelper/internal/domain"

	"golang.org/x/text/unicode/norm"
)

func TestBundledAcademicPolicy(t *testing.T) {
	p, err := NewPolicy()
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Rules           []struct{ Patterns []string }
		AllowedExamples []string `json:"allowed_examples"`
	}
	if err := json.Unmarshal(data.AcademicRulesJSON, &document); err != nil {
		t.Fatal(err)
	}
	for _, rule := range document.Rules {
		for _, pattern := range rule.Patterns {
			for _, text := range []string{pattern, strings.ToUpper(pattern), norm.NFD.String(pattern), strings.ReplaceAll(pattern, " ", " - \n ")} {
				if err := p.Check("Nhờ giúp: " + text + "!"); err == nil {
					t.Fatalf("prohibited phrase accepted: %q", text)
				}
			}
		}
	}
	for _, text := range append(document.AllowedExamples, "Mượn hộp bút để đi thi", "thi hộp", "borrow an exam calculator") {
		if err := p.Check(text); err != nil {
			t.Fatalf("allowed request blocked: %q", text)
		}
	}
	if err := p.Check("Borrow a calculator", "Please take my exam for me"); err == nil {
		t.Fatal("description not screened")
	}
	if err := p.Check("thi", "hộ"); err != nil {
		t.Fatal("phrase crossed field boundary")
	}
}

func TestAcademicPolicyRejectsInvalidRules(t *testing.T) {
	for _, rules := range [][]domain.AcademicRule{nil, {{Code: "broad", Patterns: []string{"thi"}}}, {{Code: "empty", Patterns: []string{" - "}}},
		{{Code: "duplicate", Patterns: []string{"thi hộ"}}, {Code: "duplicate", Patterns: []string{"thi thay"}}}} {
		if _, err := domain.NewAcademicPolicy(1, rules); err == nil {
			t.Fatal("invalid policy accepted")
		}
	}
}
