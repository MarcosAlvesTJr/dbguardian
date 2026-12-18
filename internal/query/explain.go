package query

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// maxSteps is how many of the most expensive plan steps a CostError lists.
const maxSteps = 3

type planNode struct {
	NodeType     string     `json:"Node Type"`
	RelationName string     `json:"Relation Name"`
	Schema       string     `json:"Schema"`
	TotalCost    float64    `json:"Total Cost"`
	PlanRows     float64    `json:"Plan Rows"`
	Plans        []planNode `json:"Plans"`
}

// CostError means the planner estimates the query costs more than the limit.
type CostError struct {
	Cost  float64
	Limit float64
	// Steps are the plan steps with the highest cost of their own, highest first.
	Steps []string
}

func (e *CostError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "estimated cost %s is over the limit of %s", formatNumber(e.Cost), formatNumber(e.Limit))
	if len(e.Steps) > 0 {
		b.WriteString("\nMost expensive steps, by the cost of the step alone:")
		for _, step := range e.Steps {
			b.WriteString("\n  " + step)
		}
	}
	b.WriteString("\nAdd a WHERE on an indexed column, a LIMIT, or fewer joins.")
	return b.String()
}

// checkCost plans query without running it, with VERBOSE so that each scan
// names its schema.
func checkCost(ctx context.Context, tx pgx.Tx, query string, maxCost float64) error {
	var output string
	if err := tx.QueryRow(ctx, "EXPLAIN (FORMAT JSON, VERBOSE) "+query).Scan(&output); err != nil {
		return err
	}
	plan, err := parsePlan(output)
	if err != nil {
		return err
	}
	return checkPlan(plan, maxCost)
}

func parsePlan(output string) (planNode, error) {
	var plans []struct {
		Plan planNode `json:"Plan"`
	}
	if err := json.Unmarshal([]byte(output), &plans); err != nil {
		return planNode{}, fmt.Errorf("cannot read the query plan: %w", err)
	}
	if len(plans) != 1 {
		return planNode{}, fmt.Errorf("cannot read the query plan: found %d plans", len(plans))
	}
	return plans[0].Plan, nil
}

func checkPlan(plan planNode, maxCost float64) error {
	if plan.TotalCost <= maxCost {
		return nil
	}
	var steps []step
	collect(plan, &steps)
	slices.SortStableFunc(steps, func(a, b step) int { return cmp.Compare(b.cost, a.cost) })
	described := make([]string, 0, maxSteps)
	for _, st := range steps[:min(maxSteps, len(steps))] {
		described = append(described, describeStep(st))
	}
	return &CostError{Cost: plan.TotalCost, Limit: maxCost, Steps: described}
}

type step struct {
	node planNode
	cost float64
}

// collect adds every node with its own cost: Total Cost includes the
// children's, so without subtracting them the top nodes always rank first. A
// Limit costs less than its children, hence the floor at zero.
func collect(n planNode, steps *[]step) {
	own := n.TotalCost
	for _, child := range n.Plans {
		own -= child.TotalCost
		collect(child, steps)
	}
	*steps = append(*steps, step{node: n, cost: max(own, 0)})
}

func describeStep(st step) string {
	n := st.node
	label := n.NodeType
	if n.RelationName != "" {
		relation := n.RelationName
		if n.Schema != "" {
			relation = n.Schema + "." + relation
		}
		label += " on " + relation
	}
	return fmt.Sprintf("%s, cost %s, %s rows", label, formatNumber(st.cost), formatNumber(n.PlanRows))
}

// formatNumber rounds to a whole number and groups digits by thousands.
func formatNumber(f float64) string {
	digits := strconv.FormatFloat(f, 'f', 0, 64)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}
