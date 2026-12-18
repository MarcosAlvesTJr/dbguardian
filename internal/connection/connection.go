// Package connection stores database connections and decides which one a query uses.
package connection

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Level is how much a connection lets queries do.
type Level string

const (
	LevelSchema  Level = "schema"
	LevelRead    Level = "read"
	LevelAnalyze Level = "analyze"
	LevelWrite   Level = "write"
	LevelDDL     Level = "ddl"
)

var levels = []Level{LevelSchema, LevelRead, LevelAnalyze, LevelWrite, LevelDDL}

func ParseLevel(s string) (Level, error) {
	for _, l := range levels {
		if string(l) == s {
			return l, nil
		}
	}
	return "", fmt.Errorf("unknown level %q; use one of %s", s, joinLevels())
}

// Writes reports whether the level allows statements that change data or schema.
func (l Level) Writes() bool {
	return l == LevelWrite || l == LevelDDL
}

func joinLevels() string {
	names := make([]string, len(levels))
	for i, l := range levels {
		names[i] = string(l)
	}
	return strings.Join(names, ", ")
}

// Environment labels a connection. A production connection is never used by default.
type Environment string

const (
	EnvLocal      Environment = "local"
	EnvStaging    Environment = "staging"
	EnvProduction Environment = "production"
)

func ParseEnvironment(s string) (Environment, error) {
	switch e := Environment(s); e {
	case EnvLocal, EnvStaging, EnvProduction:
		return e, nil
	}
	return "", fmt.Errorf("unknown environment %q; use local, staging or production", s)
}

// Limits override the defaults of a connection's level. Zero means the level default.
type Limits struct {
	Timeout        time.Duration `json:"timeout,omitempty"`
	MaxRows        int           `json:"max_rows,omitempty"`
	MaxChangedRows int           `json:"max_changed_rows,omitempty"`
	// MaxCost is the highest planner cost estimate a query may have.
	MaxCost float64 `json:"max_cost,omitempty"`
}

var defaultLimits = map[Level]Limits{
	LevelSchema:  {Timeout: 5 * time.Second, MaxRows: 500, MaxCost: 100_000},
	LevelRead:    {Timeout: 10 * time.Second, MaxRows: 500, MaxCost: 100_000},
	LevelAnalyze: {Timeout: 60 * time.Second, MaxRows: 5000, MaxCost: 10_000_000},
	LevelWrite:   {Timeout: 10 * time.Second, MaxRows: 500, MaxChangedRows: 100, MaxCost: 100_000},
	LevelDDL:     {Timeout: 10 * time.Second, MaxRows: 500, MaxChangedRows: 100, MaxCost: 100_000},
}

// EffectiveLimits returns the connection's limits, with the level defaults
// in place of zero values.
func (s Settings) EffectiveLimits() Limits {
	l := defaultLimits[s.Level]
	if s.Limits.Timeout > 0 {
		l.Timeout = s.Limits.Timeout
	}
	if s.Limits.MaxRows > 0 {
		l.MaxRows = s.Limits.MaxRows
	}
	if s.Limits.MaxChangedRows > 0 {
		l.MaxChangedRows = s.Limits.MaxChangedRows
	}
	if s.Limits.MaxCost > 0 {
		l.MaxCost = s.Limits.MaxCost
	}
	return l
}

// Settings are what a query relies on. They are stored in the Keychain, where
// only dbguardian can read or change them, so Claude cannot raise a level.
type Settings struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database"`
	User     string `json:"user"`
	Password string `json:"password"`
	SSLMode  string `json:"sslmode"`
	Level    Level  `json:"level"`
	Limits   Limits `json:"limits"`
}

// URL returns the connection string for the settings.
func (s Settings) URL() string {
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(s.User, s.Password),
		Host:   s.Host + ":" + strconv.Itoa(s.Port),
		Path:   "/" + s.Database,
	}
	q := url.Values{}
	q.Set("sslmode", s.SSLMode)
	q.Set("connect_timeout", "5")
	q.Set("application_name", "dbguardian")
	u.RawQuery = q.Encode()
	return u.String()
}

var sslModes = []string{"disable", "allow", "prefer", "require", "verify-ca", "verify-full"}

func ValidateSSLMode(mode string) error {
	if slices.Contains(sslModes, mode) {
		return nil
	}
	return fmt.Errorf("unknown sslmode %q; use one of %s", mode, strings.Join(sslModes, ", "))
}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

func ValidateName(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("invalid connection name %q: use lowercase letters, digits, - and _", name)
	}
	return nil
}
