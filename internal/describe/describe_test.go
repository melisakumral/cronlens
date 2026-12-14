package describe

import (
	"testing"

	"github.com/melisakumral/cronlens/internal/cron"
)

func TestDescribe(t *testing.T) {
	cases := map[string]string{
		"0 3 * * 1":            "Every Monday at 03:00",
		"0 3 * * *":            "Every day at 03:00",
		"30 2 * * *":           "Every day at 02:30",
		"* * * * *":            "Every minute",
		"*/15 * * * *":         "Every 15 minutes",
		"5 * * * *":            "At minute 5 past every hour",
		"0,30 * * * *":         "At minutes 0 and 30 past every hour",
		"0 */2 * * *":          "At minute 0 every 2 hours",
		"30 8,12,18 * * *":     "Every day at 08:30, 12:30 and 18:30",
		"*/5 9-18 * * 1-5":     "Every 5 minutes between 09:00 and 18:59, every weekday (Monday through Friday)",
		"0 8 * * MON":          "Every Monday at 08:00",
		"0 10 * * 6,0":         "Every Saturday and Sunday at 10:00",
		"0 10 * * 1,3,5":       "Every Monday, Wednesday and Friday at 10:00",
		"0 10 * * 2-4":         "Every day from Tuesday through Thursday at 10:00",
		"0 10 * * 5-7":         "Every day from Friday through Sunday at 10:00",
		"0 6 1,15 * *":         "On the 1st and 15th of the month at 06:00",
		"0 4 1 * *":            "On the 1st of the month at 04:00",
		"0 0 1-7 * *":          "On the 1st through the 7th of the month at 00:00",
		"0 9 1 * 5":            "On the 1st of the month or every Friday at 09:00",
		"0 2 1 1,4,7,10 *":     "On the 1st of the month at 02:00, only in January, April, July and October",
		"0 12 29 2 *":          "On February 29 at 12:00",
		"0 0 31 2 *":           "On February 31 at 00:00",
		"0 9 1,15 3 *":         "On March 1 and 15 at 09:00",
		"0 0 * 6-8 *":          "Every day at 00:00, June through August",
		"* 3 * * *":            "Every minute during the 03:00 hour",
		"10-20 * * * *":        "Every minute from 10 through 20",
		"0-30/10 4 * * *":      "Every 10 minutes from 0 through 30 during the 04:00 hour",
		"0 0 */2 * *":          "Every 2 days of the month starting on the 1st at 00:00",
		"0 0 */2 * 1":          "Every 2 days of the month starting on the 1st, only when it is a Monday at 00:00",
		"15 */6 * * *":         "At minute 15 every 6 hours",
		"0 9-17/2 * * *":       "At minute 0 every 2 hours between 09:00 and 17:59",
		"0 0,12 1 * *":         "On the 1st of the month at 00:00 and 12:00",
		"0 0 1-31/2 * *":       "On 16 days of the month (1st ... 31st) at 00:00",
		"@daily":               "Every day at 00:00",
		"@weekly":              "Every Sunday at 00:00",
		"@hourly":              "Every hour, on the hour",
		"@reboot":              "At system startup",
		"@yearly":              "Every year on January 1 at 00:00",
		"0 1 * * 0":            "Every Sunday at 01:00",
		"0,10,20,30 1,2 * * *": "At minutes 0, 10, 20 and 30 during the 01:00 and 02:00 hours",
	}
	for expr, want := range cases {
		if got := Describe(cron.MustParse(expr)); got != want {
			t.Errorf("Describe(%q)\n got: %s\nwant: %s", expr, got, want)
		}
	}
}

func TestOrdinal(t *testing.T) {
	want := map[int]string{1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 13: "13th", 21: "21st", 22: "22nd", 23: "23rd", 31: "31st", 111: "111th"}
	for n, w := range want {
		if got := Ordinal(n); got != w {
			t.Errorf("Ordinal(%d) = %s, want %s", n, got, w)
		}
	}
}

func TestJoin(t *testing.T) {
	if join(nil) != "" || join([]string{"a"}) != "a" || join([]string{"a", "b"}) != "a and b" ||
		join([]string{"a", "b", "c"}) != "a, b and c" {
		t.Error("join produced an unexpected list")
	}
}
