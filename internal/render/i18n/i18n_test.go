package i18n

import (
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/dogukanoklu/burnmint/internal/persona"
	"github.com/dogukanoklu/burnmint/internal/pricing"
)

func TestLocalesAreComplete(t *testing.T) {
	for _, l := range locales {
		for _, text := range []reflect.Value{reflect.ValueOf(l.Text), reflect.ValueOf(l.Text.Cards), reflect.ValueOf(l.Text.Limits)} {
			for i := range text.NumField() {
				name, value := text.Type().Field(i).Name, text.Field(i)
				if value.IsZero() {
					t.Errorf("%s: %s is empty", l.Code, name)
				}
				if strings.HasSuffix(name, "Format") && strings.Count(value.String(), "%s") != 1 {
					t.Errorf("%s: %s = %q, want one %%s verb", l.Code, name, value)
				}
			}
		}
		for i, month := range l.months {
			if month == "" {
				t.Errorf("%s: month %d is empty", l.Code, i+1)
			}
		}
		for _, b := range persona.All() {
			if text := l.Text.BadgeTexts[b]; text.Name == "" || text.Description == "" {
				t.Errorf("%s: badge %q is incomplete", l.Code, b)
			}
		}
	}
}

func TestFormats(t *testing.T) {
	partial := pricing.Estimate{Cost: 1234.5, Unpriced: []string{"m"}}
	for _, tt := range []struct {
		locale *Locale
		want   []string
	}{
		{english, []string{"1,234,567", "1.5k", "1.00M", "1.20B", "$0.0042", "94.5%", "~$1,234.50", "1 turn"}},
		{turkish, []string{"1.234.567", "1,5 bin", "1,00 Mn", "1,20 Mr", "0,0042 $", "%94,5", "~1.234,50 $", "1 tur"}},
		{sorani, []string{
			"\u20661,234,567\u2069", "\u20661.5k\u2069", "\u20661.00M\u2069", "\u20661.20B\u2069",
			"\u2066$0.0042\u2069", "\u206694.5%\u2069", "\u2066~$1,234.50\u2069", "\u20661\u2069 گەڕ",
		}},
	} {
		l := tt.locale
		got := []string{
			l.Number(1234567), l.Short(1500), l.Short(999_999), l.Short(1_200_000_000),
			l.Dollars(0.0042), l.Percent(94.5), l.Cost(partial), l.Count(1, l.Text.Turn),
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\n got %q\nwant %q", l.Code, got, tt.want)
		}
	}
}

func TestSignedDollars(t *testing.T) {
	for v, want := range map[float64]string{-1234.5: "-$1,234.50", math.Copysign(0, -1): "$0.00"} {
		if got := english.Dollars(v); got != want {
			t.Errorf("Dollars(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestTick(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 500: "500", 2500: "2,5 bin", 20_000_000: "20 Mn"} {
		if got := turkish.Tick(n); got != want {
			t.Errorf("Tick(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestDates(t *testing.T) {
	day := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	for l, want := range map[*Locale]string{english: "December 27, 2026", turkish: "27 Aralık 2026"} {
		if got := l.Date(day); got != want {
			t.Errorf("%s: Date = %q, want %q", l.Code, got, want)
		}
	}
	if got := turkish.Upper("nisan"); got != "NİSAN" {
		t.Errorf("Upper(nisan) = %q, want NİSAN", got)
	}
}

func TestGet(t *testing.T) {
	if l, err := Get("CKB"); err != nil || l != sorani {
		t.Errorf("Get(CKB) = %v, %v; want Sorani", l, err)
	}
	if _, err := Get("xx"); err == nil {
		t.Error("Get(xx) succeeded, want an error")
	}
}

func TestScaled(t *testing.T) {
	type scaled struct {
		number string
		power  int
	}
	for n, want := range map[int64]scaled{
		7: {"7", 0}, 1500: {"1,5", 1}, 999_999: {"1,0", 2}, 111_600_000: {"111,6", 2}, 2_340_000_000: {"2,3", 3},
	} {
		if number, power := turkish.Scaled(n); (scaled{number, power}) != want {
			t.Errorf("Scaled(%d) = %q, %d; want %v", n, number, power, want)
		}
	}
}

// texts returns every translated string of l by the path of its field, such as
// "Turn.One" or "Cards.Open".
func texts(l *Locale) map[string]string {
	found := map[string]string{}
	var walk func(path string, v reflect.Value)
	walk = func(path string, v reflect.Value) {
		switch v.Kind() {
		case reflect.String:
			found[path] = v.String()
		case reflect.Struct:
			for i := range v.NumField() {
				walk(strings.TrimPrefix(path+"."+v.Type().Field(i).Name, "."), v.Field(i))
			}
		case reflect.Map:
			for _, key := range v.MapKeys() {
				walk(path+"."+key.String(), v.MapIndex(key))
			}
		default:
			panic("unexpected field " + path)
		}
	}
	walk("", reflect.ValueOf(l.Text))
	for i, name := range l.months {
		found["month."+time.Month(i+1).String()] = name
	}
	for i, name := range l.weekdays {
		found["weekday."+time.Weekday(i).String()] = name
	}
	return found
}

var verb = regexp.MustCompile(`%(\[\d+\])?[+#0-9.]*[a-zA-Z]`)

// All languages need the same keys and placeholders.
func TestTranslationsMatchEnglish(t *testing.T) {
	want := texts(english)
	for _, l := range locales {
		got := texts(l)
		for key := range got {
			if _, ok := want[key]; !ok {
				t.Errorf("%s: %s does not exist in English", l.Code, key)
			}
		}
		for key, source := range want {
			text := got[key]
			if strings.TrimSpace(text) == "" || text != strings.TrimSpace(text) {
				t.Errorf("%s: %s = %q is empty or has outer spaces", l.Code, key, text)
			}
			if g, w := verb.FindAllString(text, -1), verb.FindAllString(source, -1); !slices.Equal(g, w) {
				t.Errorf("%s: %s = %q has placeholders %q, want %q", l.Code, key, text, g, w)
			}
		}
	}
}

// A text equal to the English one is probably not translated. The exceptions
// are loanwords and names.
func TestTranslationsAreNotEnglish(t *testing.T) {
	same := map[string][]string{
		"tr":  {"Model", "Cards.Name"},
		"kmr": {"Model", "Cards.Name"},
		"ckb": {"Cards.RecordLabel", "Cards.Name"},
	}
	source := texts(english)
	for _, l := range locales[1:] {
		var got []string
		for key, text := range texts(l) {
			if strings.EqualFold(text, source[key]) {
				got = append(got, key)
			}
		}
		slices.Sort(got)
		slices.Sort(same[l.Code])
		if !slices.Equal(got, same[l.Code]) {
			t.Errorf("%s: texts equal to English: %q, want %q", l.Code, got, same[l.Code])
		}
	}
}

// Each language must use the letters of its own alphabet. This catches Arabic
// letters that look like Sorani ones, and Turkish letters in Kurmanji.
func TestAlphabets(t *testing.T) {
	const latin = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	alphabets := map[string]string{
		"en":  latin,
		"tr":  latin + "çğıöşüâîûÇĞİÖŞÜÂÎÛ",
		"kmr": latin + "çêîşûÇÊÎŞÛ",
		// Not among them: ك, ي, ى, ة, and the Arabic digits.
		"ckb": latin + "ئابپتجچحخدرڕزژسشعغفڤقکگلڵمنهەوۆیێ",
	}
	for _, l := range locales {
		for key, text := range texts(l) {
			for _, r := range text {
				if (unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) && r > '9') && !strings.ContainsRune(alphabets[l.Code], r) {
					t.Errorf("%s: %s = %q contains %q (%U)", l.Code, key, text, r, r)
				}
			}
			for word := range strings.FieldsFuncSeq(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
				if strings.HasSuffix(word, "ه") {
					t.Errorf("%s: %s = %q ends a word with U+0647, want the vowel U+06D5", l.Code, key, text)
				}
			}
			open := strings.Count(text, leftToRightIsolate)
			if open != strings.Count(text, popIsolate) || open > 0 && !l.RTL {
				t.Errorf("%s: %s = %q has unexpected direction marks", l.Code, key, text)
			}
		}
	}
}

// Axis labels cut the names of months, which must stay distinct.
func TestShortMonthsAreDistinct(t *testing.T) {
	for _, l := range locales {
		short := l.Format().ShortMonths
		slices.Sort(short[:])
		if n := len(slices.Compact(short[:])); n != 12 {
			t.Errorf("%s: %d distinct short months, want 12", l.Code, n)
		}
	}
}
