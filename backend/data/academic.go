package data

import _ "embed"

// AcademicRulesJSON is the versioned policy bundled with the server binary.
//
//go:embed academic_rules.json
var AcademicRulesJSON []byte
