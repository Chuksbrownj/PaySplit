package core

import (
	"testing"
	"time"
)

func TestComputeNextExpectedDate_MonthEndClamping(t *testing.T) {
	// Day 31 in February 2026 (non-leap year) must clamp to Feb 28.
	febNow := time.Date(2026, time.February, 10, 12, 0, 0, 0, time.UTC)
	next, isToday := ComputeNextExpectedDate(31, febNow)
	if isToday {
		t.Fatal("expected isToday=false on Feb 10")
	}
	if next.Month() != time.February || next.Day() != 28 {
		t.Fatalf("expected Feb 28, got %s", next.Format("2006-01-02"))
	}

	// Past pay day in March rolls over to April 30.
	marLate := time.Date(2026, time.March, 31, 18, 0, 0, 0, time.UTC)
	nextApr, isTodayMar := ComputeNextExpectedDate(31, marLate)
	if !isTodayMar {
		t.Fatal("expected isToday=true on March 31")
	}
	if nextApr.Day() != 31 {
		t.Fatalf("expected March 31, got %s", nextApr.Format("2006-01-02"))
	}

	marPassed := time.Date(2026, time.March, 28, 12, 0, 0, 0, time.UTC)
	nextApr2, _ := ComputeNextExpectedDate(15, marPassed)
	if nextApr2.Month() != time.April || nextApr2.Day() != 15 {
		t.Fatalf("expected April 15, got %s", nextApr2.Format("2006-01-02"))
	}
}

func TestFormatAmounts(t *testing.T) {
	if got := FormatNaira(60_000_000); got != "₦600,000.00" {
		t.Fatalf("expected ₦600,000.00, got %s", got)
	}
	if got := formatPDFAmount(15_050); got != "NGN 150.50" {
		t.Fatalf("expected NGN 150.50, got %s", got)
	}
}
