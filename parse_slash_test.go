package gotime

import (
	"errors"
	"fmt"
	"testing"
)

func TestParseSlashDistinctDates(t *testing.T) {
	t.Parallel()
	for _, order := range []DateOrder{DateOrderStrict, DateOrderMonthFirst, DateOrderDayFirst} {
		for month := 1; month <= 12; month++ {
			input := fmt.Sprintf("%02d/%02d/2026", month, month)
			d, err := ParseDate(input, WithDateOrder(order))
			if err != nil || int(d.Month()) != month || d.Day() != month {
				t.Errorf("%v %s: %v %v", order, input, d, err)
			}
		}
	}
	r := Parse("04/05/2026", WithDateOrder(DateOrderStrict))
	if r.Status() != StatusAmbiguous || len(r.Candidates()) != 2 {
		t.Errorf("strict: ambiguity missing")
	}
	if _, err := ParseDate("13/02/2026", WithDateOrder(DateOrderStrict)); err != nil {
		t.Error(err)
	}
	if _, err := ParseDate("31/02/2026", WithDateOrder(DateOrderStrict)); !errors.Is(err, ErrInvalidDate) {
		t.Error(err)
	}
	if _, err := ParseDate("13/02/2026", WithDateOrder(DateOrderMonthFirst)); !errors.Is(err, ErrInvalidDate) {
		t.Error(err)
	}
}
