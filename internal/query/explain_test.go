package query

import (
	"errors"
	"strings"
	"testing"
)

const sortedScanPlan = `[{"Plan": {
	"Node Type": "Sort", "Total Cost": 1284000.4, "Plan Rows": 4000000,
	"Plans": [{
		"Node Type": "Hash Join", "Total Cost": 210000, "Plan Rows": 4000000,
		"Plans": [
			{"Node Type": "Seq Scan", "Relation Name": "orders", "Schema": "public", "Total Cost": 72000, "Plan Rows": 4000000},
			{"Node Type": "Hash", "Total Cost": 30, "Plan Rows": 1000, "Plans": [
				{"Node Type": "Seq Scan", "Relation Name": "customers", "Schema": "public", "Total Cost": 20, "Plan Rows": 1000}
			]}
		]
	}]
}}]`

func TestCheckPlanOverTheLimit(t *testing.T) {
	plan, err := parsePlan(sortedScanPlan)
	if err != nil {
		t.Fatal(err)
	}
	costErr, ok := errors.AsType[*CostError](checkPlan(plan, 100_000))
	if !ok {
		t.Fatal("checkPlan accepted a plan over the limit")
	}
	want := []string{
		"Sort, cost 1,074,000, 4,000,000 rows",
		"Hash Join, cost 137,970, 4,000,000 rows",
		"Seq Scan on public.orders, cost 72,000, 4,000,000 rows",
	}
	if strings.Join(costErr.Steps, "|") != strings.Join(want, "|") {
		t.Errorf("steps = %q, want %q", costErr.Steps, want)
	}
	msg := costErr.Error()
	for _, part := range []string{"estimated cost 1,284,000 is over the limit of 100,000", "Most expensive steps, by the cost of the step alone:", "Add a WHERE"} {
		if !strings.Contains(msg, part) {
			t.Errorf("message %q does not contain %q", msg, part)
		}
	}
}

func TestCheckPlanWithinTheLimit(t *testing.T) {
	plan, err := parsePlan(`[{"Plan": {"Node Type": "Limit", "Total Cost": 0.4, "Plan Rows": 10, "Plans": [
		{"Node Type": "Seq Scan", "Relation Name": "orders", "Schema": "public", "Total Cost": 72000, "Plan Rows": 4000000}
	]}}]`)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPlan(plan, 100); err != nil {
		t.Errorf("a LIMIT over an expensive scan was rejected: %v", err)
	}
}

func TestParsePlanErrors(t *testing.T) {
	for _, output := range []string{"not json", "[]"} {
		if _, err := parsePlan(output); err == nil {
			t.Errorf("parsePlan(%q) accepted invalid output", output)
		}
	}
}

func TestFormatNumber(t *testing.T) {
	cases := map[float64]string{0: "0", 999.6: "1,000", 1234: "1,234", 100000: "100,000", 1284000.4: "1,284,000"}
	for in, want := range cases {
		if got := formatNumber(in); got != want {
			t.Errorf("formatNumber(%v) = %q, want %q", in, got, want)
		}
	}
}
