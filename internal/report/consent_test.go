package report

import "testing"

func TestInForce(t *testing.T) {
	options := []string{"true", "", "false", "TRUE", "True", "1", "yes", " true", "advanced"}
	details := []string{"advanced", "basic", "", "Advanced", "true"}
	for _, option := range options {
		for _, detail := range details {
			want := option == "true" && detail == "advanced"
			if got := inForce(option, detail); got != want {
				t.Errorf("option %q and account %q: got %v, want %v", option, detail, got, want)
			}
		}
	}
}
