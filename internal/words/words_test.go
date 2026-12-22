package words

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestOf(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"plain words lose punctuation and capitals", "Zrób Ekran, „logowania”! (szybko)", "zrób ekran logowania szybko"},
		{"short and too long words", "kod " + strings.Repeat("a", 25) + " mapa", "mapa"},
		{"stop words", "please które would przycisk", "przycisk"},
		{"addresses and paths", `https://example.com/secret C:\Users\ann\plik /etc/passwd ~/notes /tajny folder/ .env`, ""},
		{"mail, handles and hosts", "ann.kowalska@example.com @kowalska example.com", ""},
		{"keys and passwords", "sk-ant-api03-AbCdEf Passw0rd123 ghp_1234567890abcdef hasłoZłożone AKIAIOSFODNN7EXAMPLE token=abcdef xK9$mQ2", ""},
		{"identifiers", "camelCase PascalCase snake_case kebab-case obj.method() `klient`", ""},
		{"a shouted word", "PILNE", ""},
		{"scripts without spaces", "これは秘密の文章です 秘密计划内容 ความลับของเรา", ""},
		{"pasted and added blocks", "najpierw <pasted_content file=\"a.txt\">sekretny klient</pasted_content> <system-reminder>ukryte zasady</system-reminder> " +
			"<ide_opened_file>otwarty plik</ide_opened_file> potem", "najpierw potem"},
		{"nested blocks of one name", "<note><note>głęboko</note> nadal</note> wynik", "wynik"},
		{"two blocks keep the words between them", "<a>pierwszy</a> środek <a>drugi</a>", "środek"},
		{"an added block without an end", "najpierw <system-reminder> dalej ukryte", "najpierw"},
		{"a lone tag of the person", "znacznik <br> zostaje", "znacznik zostaje"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := strings.Join(Of(c.text), " "); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestLongMessageGivesNoWords(t *testing.T) {
	text := strings.Repeat("przycisk ", 80)
	if got := len(Of(text)); got != 80 {
		t.Errorf("a message of 80 words gave %d words", got)
	}
	if got := Of(text + "ekran"); got != nil {
		t.Errorf("a message of 81 words gave %v", got)
	}
}

func TestTop(t *testing.T) {
	totals := map[string]Total{"rzadkie": {4, 4}, "krótko": {50, 2}, "beta": {5, 3}, "alfa": {5, 3}, "częste": {9, 3}}
	got := Top(totals)
	if want := []Word{{"częste", 9, 3}, {"alfa", 5, 3}, {"beta", 5, 3}}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for i := range 80 {
		totals[fmt.Sprintf("word%c%c", 'a'+i/26, 'a'+i%26)] = Total{10, 5}
	}
	if got := Top(totals); len(got) != 50 || got[0].Word != "wordaa" {
		t.Errorf("got %d words starting with %v", len(got), got[0])
	}
}

func TestHistoryCountsEachDayOnce(t *testing.T) {
	first := Daily{"2026-12-01": {"mapa": 2}, "2026-12-02": {"mapa": 1}}
	h := History{}.Until(first, "2026-12-02")
	// The second day grew, and the first one is read again.
	second := Daily{"2026-12-01": {"mapa": 2}, "2026-12-02": {"mapa": 4}, "2026-12-03": {"mapa": 1}}
	if got := h.With(second)["mapa"]; got != (Total{7, 3}) {
		t.Errorf("got %+v, want 7 uses on 3 days", got)
	}
	h = h.Until(second, "2026-12-03")
	if h.Words["mapa"] != (Total{6, 2}) || h.Through != "2026-12-03" {
		t.Errorf("got %+v", h)
	}
	if back := h.Until(second, "2026-12-01"); back.Words["mapa"] != h.Words["mapa"] || back.Through != h.Through {
		t.Errorf("an earlier day changed the history: %+v", back)
	}
}

func TestHistoryDropsTheRarest(t *testing.T) {
	used := map[string]int{"częste": 3}
	for i := range maxKept {
		used[fmt.Sprint("w", i)] = 2
	}
	used["rzadkie"] = 1
	h := History{}.Until(Daily{"2026-12-01": used}, "2026-12-02")
	if _, rare := h.Words["rzadkie"]; rare || len(h.Words) != maxKept || h.Words["częste"].Count != 3 {
		t.Errorf("got %d words, the rarest kept: %v", len(h.Words), rare)
	}
}
