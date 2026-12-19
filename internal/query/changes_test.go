package query

import (
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
	"github.com/MarcosAlvesTJr/dbguardian/internal/policy"
)

func TestWriteSummary(t *testing.T) {
	cascade := []TableChange{
		{Table: "public.accounts", Deleted: 1},
		{Table: "public.entries", Deleted: 10},
	}
	cases := []struct {
		name string
		w    WriteResult
		want string
	}{
		{"preview", WriteResult{Command: "DELETE", Changes: cascade, Limit: 100},
			"rolled back; DELETE would change 11 rows: public.accounts 1 deleted, public.entries 10 deleted. Pass --commit to apply it."},
		{"preview over the limit", WriteResult{Command: "DELETE", Changes: cascade, Limit: 5},
			"rolled back; DELETE would change 11 rows: public.accounts 1 deleted, public.entries 10 deleted. That is over the limit of 5 rows, so --commit would be rejected."},
		{"committed", WriteResult{Command: "UPDATE", Changes: []TableChange{{Table: "public.accounts", Updated: 1}}, Limit: 100, Committed: true},
			"committed; UPDATE changed 1 row: public.accounts 1 updated."},
		{"schema change", WriteResult{Command: "CREATE TABLE", Limit: 100},
			"rolled back; CREATE TABLE would change no rows. Pass --commit to apply it."},
		{"estimated removal", WriteResult{Command: "TRUNCATE TABLE", Changes: []TableChange{{Table: "public.big", Removed: 1000, Estimated: true}}, Limit: 2000, Committed: true},
			"committed; TRUNCATE TABLE changed about 1,000 rows: public.big about 1,000 removed."},
		{"insert and update in one table", WriteResult{Command: "INSERT", Changes: []TableChange{{Table: "public.a", Inserted: 2, Updated: 3}}, Limit: 100},
			"rolled back; INSERT would change 5 rows: public.a 2 inserted, 3 updated. Pass --commit to apply it."},
	}
	for _, tc := range cases {
		if got := tc.w.Summary(); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func TestChangeLimitError(t *testing.T) {
	err := &ChangeLimitError{Write: WriteResult{Command: "DELETE", Limit: 20, Changes: []TableChange{
		{Table: "public.accounts", Deleted: 2}, {Table: "public.entries", Deleted: 20},
	}}}
	want := "DELETE would change 22 rows, over the limit of 20; nothing was changed\npublic.accounts 2 deleted, public.entries 20 deleted"
	if err.Error() != want {
		t.Errorf("Error() = %q, want %q", err.Error(), want)
	}
}

func TestCommandName(t *testing.T) {
	cases := map[string]string{
		"UPDATE 2": "UPDATE", "INSERT 0 1": "INSERT", "DELETE 0": "DELETE",
		"CREATE TABLE": "CREATE TABLE", "TRUNCATE TABLE": "TRUNCATE TABLE", "SELECT 1000": "CREATE TABLE AS",
	}
	for tag, want := range cases {
		if got := commandName(pgconn.NewCommandTag(tag)); got != want {
			t.Errorf("commandName(%q) = %q, want %q", tag, got, want)
		}
	}
}

func TestPolicyOptionsByLevel(t *testing.T) {
	cases := map[connection.Level]policy.Options{
		connection.LevelSchema:  {CatalogOnly: true},
		connection.LevelRead:    {},
		connection.LevelAnalyze: {AllowExplainAnalyze: true},
		connection.LevelWrite:   {AllowExplainAnalyze: true, AllowDML: true},
		connection.LevelDDL:     {AllowExplainAnalyze: true, AllowDML: true, AllowDDL: true},
	}
	for level, want := range cases {
		if got := PolicyOptions(level); got != want {
			t.Errorf("PolicyOptions(%s) = %+v, want %+v", level, got, want)
		}
	}
}
