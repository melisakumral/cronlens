// Package cron parses standard five-field cron expressions and computes
// their run times using Vixie cron semantics.
package cron

import (
	"fmt"
	"strconv"
	"strings"
)

// Field identifies one of the five positions of a cron expression.
type Field int

// The five cron fields in expression order.
const (
	Minute Field = iota
	Hour
	DayOfMonth
	Month
	DayOfWeek
)

// String returns the human name of the field.
func (f Field) String() string {
	switch f {
	case Minute:
		return "minute"
	case Hour:
		return "hour"
	case DayOfMonth:
		return "day-of-month"
	case Month:
		return "month"
	case DayOfWeek:
		return "day-of-week"
	}
	return "field(" + strconv.Itoa(int(f)) + ")"
}

type bounds struct {
	min, max int
	names    map[string]int
}

var monthNames = map[string]int{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
	"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
}

var dayNames = map[string]int{
	"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6,
}

var fieldBounds = [5]bounds{
	Minute:     {0, 59, nil},
	Hour:       {0, 23, nil},
	DayOfMonth: {1, 31, nil},
	Month:      {1, 12, monthNames},
	DayOfWeek:  {0, 7, dayNames}, // 7 is an alias for Sunday
}

// Part is one comma-separated element of a field: a star, a single value,
// or a range, each with an optional step.
type Part struct {
	Star  bool // the element was written as "*" (or "*/n")
	Start int
	End   int
	Step  int // 1 when no step was given
}

// Single reports whether the part selects exactly one value.
func (p Part) Single() bool { return !p.Star && p.Start == p.End }

// ParseError describes a problem in one field of an expression.
type ParseError struct {
	Field Field
	Value string
	Msg   string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%s field %q: %s", e.Field, e.Value, e.Msg)
}

// parseField turns the text of one field into its parts and a bitset of
// the selected values.
func parseField(f Field, text string) ([]Part, uint64, error) {
	b := fieldBounds[f]
	if text == "" {
		return nil, 0, &ParseError{f, text, "empty field"}
	}
	var parts []Part
	var bits uint64
	for _, elem := range strings.Split(text, ",") {
		p, err := parsePart(f, b, elem)
		if err != nil {
			return nil, 0, err
		}
		for v := p.Start; v <= p.End; v += p.Step {
			if f == DayOfWeek && v == 7 {
				bits |= 1
				continue
			}
			bits |= 1 << uint(v)
		}
		parts = append(parts, p)
	}
	return parts, bits, nil
}

func parsePart(f Field, b bounds, elem string) (Part, error) {
	if elem == "" {
		return Part{}, &ParseError{f, elem, "empty list element"}
	}
	p := Part{Step: 1}
	rng, step, hasStep := strings.Cut(elem, "/")
	if hasStep {
		n, err := strconv.Atoi(step)
		if err != nil || n <= 0 {
			return Part{}, &ParseError{f, elem, "step must be a positive number"}
		}
		if n > b.max-b.min+1 {
			return Part{}, &ParseError{f, elem, fmt.Sprintf("step %d is larger than the field range", n)}
		}
		p.Step = n
	}
	switch {
	case rng == "*":
		p.Star = true
		p.Start, p.End = b.min, b.max
		if f == DayOfWeek {
			p.End = 6
		}
	case strings.Contains(rng, "-"):
		lo, hi, _ := strings.Cut(rng, "-")
		a, err := value(f, b, lo, elem)
		if err != nil {
			return Part{}, err
		}
		z, err := value(f, b, hi, elem)
		if err != nil {
			return Part{}, err
		}
		if a > z {
			return Part{}, &ParseError{f, elem, fmt.Sprintf("range start %d is after end %d", a, z)}
		}
		p.Start, p.End = a, z
	default:
		v, err := value(f, b, rng, elem)
		if err != nil {
			return Part{}, err
		}
		p.Start, p.End = v, v
		if hasStep { // "a/n" means a through the field maximum
			p.End = b.max
			if f == DayOfWeek {
				p.End = 6
			}
		}
	}
	return p, nil
}

func value(f Field, b bounds, s, elem string) (int, error) {
	if b.names != nil {
		if v, ok := b.names[strings.ToLower(s)]; ok {
			return v, nil
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, &ParseError{f, elem, fmt.Sprintf("%q is not a number or name", s)}
	}
	if v < b.min || v > b.max {
		return 0, &ParseError{f, elem, fmt.Sprintf("%d is outside %d-%d", v, b.min, b.max)}
	}
	return v, nil
}
