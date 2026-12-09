package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"kraken/internal/store"
	"kraken/internal/util"
)

// cmd_sql.go — `kraken sql "<query>" [--limit N] [--json]`: one read-only SQL
// statement against kraken.db, proxied to kraken serve's POST /api/sql
// (internal/api/sql.go, store.ReadOnlyQuery). The serve holds the database,
// so the verb never opens kraken.db itself. Output is tab-separated with a
// header line, or the server's result as JSON with --json.

// sqlHTTPTimeout outlasts the route's own 10s query bound, so a slow query
// prints the server's error rather than a client timeout.
const sqlHTTPTimeout = 15 * time.Second

const sqlUsage = `usage: kraken sql "<query>" [--limit N] [--json]`

type sqlCmd struct {
	Query string
	Limit int
	JSON  bool
}

func parseSQLArgs(args []string) (sqlCmd, error) {
	var c sqlCmd
	var words []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--json":
			c.JSON = true
		case a == "--limit" || strings.HasPrefix(a, "--limit="):
			v, ok := strings.CutPrefix(a, "--limit=")
			if !ok {
				if i+1 >= len(args) {
					return c, fmt.Errorf("--limit needs a number\n%s", sqlUsage)
				}
				i++
				v = args[i]
			}
			n, err := strconv.Atoi(v)
			if err != nil || n <= 0 {
				return c, fmt.Errorf("--limit takes a positive whole number, got %q\n%s", v, sqlUsage)
			}
			c.Limit = n
		default:
			words = append(words, a)
		}
	}
	c.Query = strings.TrimSpace(strings.Join(words, " "))
	if c.Query == "" {
		return c, fmt.Errorf("%s", sqlUsage)
	}
	return c, nil
}

func cmdSQL(args []string) {
	c, err := parseSQLArgs(args)
	if err != nil {
		util.Die("%v", err)
	}
	body := map[string]any{"query": c.Query}
	if c.Limit > 0 {
		body["limit"] = c.Limit
	}
	raw, err := qfPostWith("/api/sql", body, nil, sqlHTTPTimeout)
	if err != nil {
		util.Die("%v", err)
	}
	var res store.QueryResult
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // keep integers exact rather than float64
	if err := dec.Decode(&res); err != nil {
		util.Die("decode kraken serve's answer: %v", err)
	}
	if _, err := os.Stdout.WriteString(formatSQLResult(res, c.JSON)); err != nil {
		util.Die("write stdout: %v", err)
	}
}

// formatSQLResult renders a query result: tab-separated with a header line,
// NULL for a nil value and a tab or newline inside a value printed as one
// space, plus a closing note when the rows were cut off; or the result as
// JSON with asJSON.
func formatSQLResult(res store.QueryResult, asJSON bool) string {
	if asJSON {
		buf, err := json.Marshal(res)
		if err != nil {
			return fmt.Sprintf("{\"error\":%q}\n", err.Error())
		}
		return string(buf) + "\n"
	}
	var b strings.Builder
	cells := make([]string, 0, len(res.Columns))
	for _, c := range res.Columns {
		cells = append(cells, flattenSQLText(c))
	}
	b.WriteString(strings.Join(cells, "\t"))
	b.WriteByte('\n')
	for _, row := range res.Rows {
		cells = cells[:0]
		for _, v := range row {
			cells = append(cells, sqlCell(v))
		}
		b.WriteString(strings.Join(cells, "\t"))
		b.WriteByte('\n')
	}
	if res.Truncated {
		fmt.Fprintf(&b, "(truncated at %d rows)\n", len(res.Rows))
	}
	return b.String()
}

// sqlCell is one value as printed in the plain form.
func sqlCell(v any) string {
	var s string
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		s = x
	case []byte:
		s = string(x)
	case float64:
		s = strconv.FormatFloat(x, 'f', -1, 64)
	default:
		s = fmt.Sprint(x)
	}
	return flattenSQLText(s)
}

// sqlFlattener prints a tab or line break inside a name or value as one space,
// so it cannot break the tab-separated layout.
var sqlFlattener = strings.NewReplacer("\t", " ", "\r\n", " ", "\n", " ", "\r", " ")

func flattenSQLText(s string) string { return sqlFlattener.Replace(s) }
