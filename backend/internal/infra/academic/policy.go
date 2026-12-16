package academic

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"FlashHelper/data"
	"FlashHelper/internal/domain"
)

func NewPolicy() (*domain.AcademicPolicy, error) {
	var document struct {
		Version int `json:"version"`
		Rules   []struct {
			Code     string   `json:"code"`
			Patterns []string `json:"patterns"`
		} `json:"rules"`
		AllowedExamples []string `json:"allowed_examples"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data.AcademicRulesJSON))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("parse bundled academic policy: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("academic policy must contain one JSON document")
	}
	rules := make([]domain.AcademicRule, 0, len(document.Rules))
	for _, r := range document.Rules {
		rules = append(rules, domain.AcademicRule{Code: r.Code, Patterns: r.Patterns})
	}
	policy, err := domain.NewAcademicPolicy(document.Version, rules)
	if err != nil {
		return nil, err
	}
	for _, example := range document.AllowedExamples {
		if err := policy.Check(example); err != nil {
			return nil, fmt.Errorf("academic policy conflicts with an allowed example")
		}
	}
	return policy, nil
}
