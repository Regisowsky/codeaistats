package machine

import "testing"

func TestPlatformUUID(t *testing.T) {
	cases := []struct{ name, output, want string }{
		{"the line of the UUID", "  | {\n  |   \"IOPlatformSerialNumber\" = \"C02\"\n  |   \"IOPlatformUUID\" = \"1A2B-3C4D\"\n  | }\n", "1A2B-3C4D"},
		{"no UUID", "  |   \"IOPlatformSerialNumber\" = \"C02\"\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := platformUUID(c.output); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
