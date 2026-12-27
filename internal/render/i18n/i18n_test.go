package i18n

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"burnmint/internal/persona"
	"burnmint/internal/pricing"
)

func TestLocalesAreComplete(t *testing.T) {
	for _, l := range locales {
		for _, text := range []reflect.Value{reflect.ValueOf(l.Text), reflect.ValueOf(l.Text.Cards)} {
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
		{turkish, []string{"1.234.567", "1,5 bin", "1,00M", "1,20 milyar", "0,0042 $", "%94,5", "~1.234,50 $", "1 tur"}},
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
	for n, want := range map[int64]string{0: "0", 500: "500", 2500: "2,5 bin", 20_000_000: "20M"} {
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
