package plot

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// scale maps values to the length of an axis, from zero to one.
type scale struct {
	low, high float64
	log       bool
	ticks     []float64
	labels    []string
}

func (s *scale) place(v float64) float64 {
	if s.log {
		return (math.Log10(v) - math.Log10(s.low)) / (math.Log10(s.high) - math.Log10(s.low))
	}
	return (v - s.low) / (s.high - s.low)
}

// niceStep is a round number near a fifth of span.
func niceStep(span float64) float64 {
	step := span / 5
	unit := math.Pow(10, math.Floor(math.Log10(step)))
	switch f := step / unit; {
	case f < 1.5:
		return unit
	case f < 2.5:
		return 2 * unit
	case f < 4:
		return 3 * unit
	case f < 7:
		return 5 * unit
	}
	return 10 * unit
}

// valueScale has room for the values from low to high and, unless it is of magnitudes,
// for zero.
func valueScale(low, high float64, log bool) scale {
	if log {
		return logScale(low, high)
	}
	low, high = min(low, 0), max(high, 0)
	if low >= high { // also when there is no value
		low, high = 0, 1
	}
	step := niceStep(high - low)
	first, last := math.Floor(low/step+1e-9), math.Ceil(high/step-1e-9)
	s := scale{low: first * step, high: last * step}
	decimals := max(int(-math.Floor(math.Log10(step))), 0)
	for i := first; i <= last; i++ {
		s.ticks = append(s.ticks, i*step)
		s.labels = append(s.labels, grouped(strconv.FormatFloat(i*step+0, 'f', decimals, 64)))
	}
	return s
}

func logScale(low, high float64) scale {
	if !(low > 0) || math.IsInf(low, 0) {
		low, high = 1, 10
	}
	first, last := math.Floor(math.Log10(low)), math.Ceil(math.Log10(high))
	if first == last {
		last++
	}
	s := scale{low: math.Pow(10, first), high: math.Pow(10, last), log: true}
	step := math.Ceil((last - first) / 10)
	for e := first; e <= last; e += step {
		s.ticks = append(s.ticks, math.Pow(10, e))
		s.labels = append(s.labels, FormatValue(math.Pow(10, e)))
	}
	return s
}

// FormatValue writes a value with its thousands separated, as the plot does.
func FormatValue(v float64) string { return grouped(strconv.FormatFloat(v, 'f', -1, 64)) }

func grouped(text string) string {
	whole, decimals, _ := strings.Cut(text, ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign, whole = "-", whole[1:]
	}
	for at := len(whole) - 3; at > 0; at -= 3 {
		whole = whole[:at] + "," + whole[at:]
	}
	if decimals != "" {
		whole += "." + decimals
	}
	return sign + whole
}

// timeSteps are the distances between the marks of a time axis up to days.
var timeSteps = []time.Duration{
	time.Millisecond, 2 * time.Millisecond, 5 * time.Millisecond, 10 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond,
	100 * time.Millisecond, 200 * time.Millisecond, 500 * time.Millisecond,
	time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second, 30 * time.Second,
	time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 30 * time.Minute,
	time.Hour, 2 * time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour,
}

// timeScale marks full hours, days, months or years, at most most of them. Times are
// milliseconds since 1970 and shown in the zone of the computer.
func timeScale(low, high float64, most int) scale {
	if !(high > low) {
		if math.IsInf(low, 0) {
			low = 0
		}
		low, high = low-500, low+500
	}
	s := scale{low: low, high: high}
	from, to := clock(low), clock(high)
	mark := func(at time.Time) {
		s.ticks = append(s.ticks, float64(at.UnixNano())/1e6)
		s.labels = append(s.labels, markLabel(at))
	}
	span := time.Duration((high - low) * 1e6)
	for _, step := range timeSteps {
		if int(span/step) > most {
			continue
		}
		day := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
		at := day.Add((from.Sub(day) + step - 1) / step * step)
		for ; !at.After(to); at = at.Add(step) {
			mark(at)
		}
		return s
	}
	for _, step := range []struct{ years, months, days int }{{0, 0, 1}, {0, 0, 2}, {0, 0, 5}, {0, 0, 10}, {0, 1, 0}, {0, 3, 0}, {0, 6, 0}, {1, 0, 0}, {2, 0, 0}, {5, 0, 0}, {10, 0, 0}, {50, 0, 0}, {100, 0, 0}, {1000, 0, 0}} {
		if days := float64(step.years*365 + step.months*30 + step.days); span.Hours()/24/days > float64(most) {
			continue
		}
		year, month := from.Year(), from.Month()
		switch {
		case step.years > 0:
			year, month = year/step.years*step.years, time.January
		case step.months > 0:
			month = (month-1)/time.Month(step.months)*time.Month(step.months) + 1
		}
		for at := time.Date(year, month, 1, 0, 0, 0, 0, from.Location()); !at.After(to); {
			// Days are counted from the first of each month, which keeps the marks on
			// the same days; the last ones would crowd the next month.
			if !at.Before(from) && (step.days == 0 || (at.Day()-1)%step.days == 0 && (step.days < 5 || at.Day() < 30-step.days/2)) {
				mark(at)
			}
			if at = at.AddDate(step.years, step.months, 0); step.days > 0 {
				at = at.AddDate(0, 0, 1)
			}
		}
		return s
	}
	return s
}

func clock(ms float64) time.Time { return time.Unix(0, 0).Add(time.Duration(ms * 1e6)).Local() }

// markLabel tells of a time what is new at it: the year, the month, the day or the hour.
func markLabel(at time.Time) string {
	switch hour, minute, second := at.Clock(); {
	case at.Nanosecond() != 0:
		return at.Format("05.000")
	case second != 0:
		return at.Format("15:04:05")
	case hour != 0 || minute != 0:
		return at.Format("15:04")
	case at.Day() != 1:
		return strconv.Itoa(at.Day())
	case at.Month() != time.January:
		return at.Format("Jan")
	}
	return strconv.Itoa(at.Year())
}
