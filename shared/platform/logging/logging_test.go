package logging

import "testing"

func TestValidate(t *testing.T) {
	valid := []struct {
		level  string
		format string
	}{
		{level: "debug", format: "json"},
		{level: "info", format: "text"},
		{level: "warn", format: ""},
		{level: "", format: ""},
	}
	for _, tc := range valid {
		if err := Validate(tc.level, tc.format); err != nil {
			t.Errorf("Validate(%q, %q) returned error: %v", tc.level, tc.format, err)
		}
	}
	if err := Validate("trace", "json"); err == nil {
		t.Fatal("Validate accepted an unsupported level")
	}
	if err := Validate("info", "xml"); err == nil {
		t.Fatal("Validate accepted an unsupported format")
	}
}
