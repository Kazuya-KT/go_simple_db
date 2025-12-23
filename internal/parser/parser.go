package parser

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

var (
	ErrUnsupported = errors.New("unsupported SQL")
	ErrInvalidSQL  = errors.New("invalid SQL")
)

// Parse parses a single SQL statement (toy dialect).
func Parse(sql string) (Statement, error) {
	sql = strings.TrimSpace(sql)
	sql = strings.TrimSuffix(sql, ";")
	if sql == "" {
		return nil, ErrInvalidSQL
	}

	upper := strings.ToUpper(sql)

	switch {
	case strings.HasPrefix(upper, "CREATE TABLE "):
		return parseCreateTable(sql)
	case strings.HasPrefix(upper, "INSERT INTO "):
		return parseInsert(sql)
	case strings.HasPrefix(upper, "SELECT "):
		return parseSelect(sql)
	default:
		return nil, ErrUnsupported
	}
}

// -------------------- CREATE TABLE --------------------
// CREATE TABLE users (id INT PRIMARY KEY, name TEXT)
func parseCreateTable(sql string) (Statement, error) {
	// Split "CREATE TABLE <name> (<cols...>)"
	// Find first '('
	i := strings.Index(sql, "(")
	j := strings.LastIndex(sql, ")")
	if i < 0 || j < 0 || j < i {
		return nil, fmt.Errorf("%w: missing parentheses", ErrInvalidSQL)
	}

	head := strings.TrimSpace(sql[:i])      // CREATE TABLE users
	body := strings.TrimSpace(sql[i+1 : j]) // id INT PRIMARY KEY, name TEXT

	headParts := strings.Fields(head)
	if len(headParts) < 3 {
		return nil, fmt.Errorf("%w: bad CREATE TABLE header", ErrInvalidSQL)
	}
	// headParts: ["CREATE","TABLE","users"]
	tableName := headParts[2]

	colDefsRaw := splitComma(body)
	if len(colDefsRaw) == 0 {
		return nil, fmt.Errorf("%w: no columns", ErrInvalidSQL)
	}

	var cols []ColumnDef
	for _, raw := range colDefsRaw {
		raw = strings.TrimSpace(raw)
		parts := strings.Fields(raw)
		// e.g. ["id","INT","PRIMARY","KEY"]
		if len(parts) < 2 {
			return nil, fmt.Errorf("%w: bad column def: %q", ErrInvalidSQL, raw)
		}

		colName := parts[0]
		colType, err := parseColumnType(parts[1])
		if err != nil {
			return nil, err
		}

		pk := false
		if len(parts) >= 4 {
			// accept "... PRIMARY KEY"
			if strings.ToUpper(parts[2]) == "PRIMARY" && strings.ToUpper(parts[3]) == "KEY" {
				pk = true
			}
		}

		cols = append(cols, ColumnDef{
			Name:       colName,
			Type:       colType,
			PrimaryKey: pk,
		})
	}

	return &CreateTableStmt{
		TableName: tableName,
		Columns:   cols,
	}, nil
}

func parseColumnType(s string) (ColumnType, error) {
	switch strings.ToUpper(s) {
	case "INT", "INTEGER":
		return ColumnTypeInt, nil
	case "TEXT", "STRING":
		return ColumnTypeText, nil
	default:
		return 0, fmt.Errorf("%w: unknown type %q", ErrInvalidSQL, s)
	}
}

// -------------------- INSERT --------------------
// INSERT INTO users (id, name) VALUES (1, 'Alice')
func parseInsert(sql string) (Statement, error) {
	upper := strings.ToUpper(sql)

	// "INSERT INTO " prefix is assumed
	rest := strings.TrimSpace(sql[len("INSERT INTO "):])

	// Find "(...)" for columns
	i := strings.Index(rest, "(")
	j := strings.Index(rest, ")")
	if i < 0 || j < 0 || j < i {
		return nil, fmt.Errorf("%w: bad INSERT columns", ErrInvalidSQL)
	}

	tableName := strings.TrimSpace(rest[:i])
	colsRaw := strings.TrimSpace(rest[i+1 : j])
	cols := splitCSV(colsRaw)

	afterCols := strings.TrimSpace(rest[j+1:])
	if !strings.HasPrefix(strings.ToUpper(afterCols), "VALUES") {
		return nil, fmt.Errorf("%w: INSERT missing VALUES", ErrInvalidSQL)
	}
	afterValues := strings.TrimSpace(afterCols[len("VALUES"):])

	// Expect "(...)" for values
	vi := strings.Index(afterValues, "(")
	vj := strings.LastIndex(afterValues, ")")
	if vi < 0 || vj < 0 || vj < vi {
		return nil, fmt.Errorf("%w: bad INSERT values", ErrInvalidSQL)
	}

	valsRaw := strings.TrimSpace(afterValues[vi+1 : vj])
	valTokens := splitComma(valsRaw)

	values := make([]any, 0, len(valTokens))
	for _, t := range valTokens {
		v, err := parseValue(strings.TrimSpace(t))
		if err != nil {
			return nil, err
		}
		values = append(values, v)
	}

	_ = upper // (unused guard if you add debugging)

	return &InsertStmt{
		TableName: tableName,
		Columns:   cols,
		Values:    values,
	}, nil
}

// -------------------- SELECT --------------------
// SELECT id, name FROM users WHERE id = 1
func parseSelect(sql string) (Statement, error) {
	upper := strings.ToUpper(sql)

	// Find " FROM "
	fromIdx := strings.Index(upper, " FROM ")
	if fromIdx < 0 {
		return nil, fmt.Errorf("%w: SELECT missing FROM", ErrInvalidSQL)
	}

	selectPart := strings.TrimSpace(sql[len("SELECT "):fromIdx]) // cols
	rest := strings.TrimSpace(sql[fromIdx+len(" FROM "):])       // users WHERE ...

	cols := splitCSV(selectPart)

	// Optional WHERE
	whereIdx := strings.Index(strings.ToUpper(rest), " WHERE ")
	tableName := ""
	var where *WhereClause

	if whereIdx < 0 {
		tableName = strings.TrimSpace(rest)
	} else {
		tableName = strings.TrimSpace(rest[:whereIdx])
		cond := strings.TrimSpace(rest[whereIdx+len(" WHERE "):])

		// only support: <col> = <value>
		eq := strings.Index(cond, "=")
		if eq < 0 {
			return nil, fmt.Errorf("%w: WHERE must be col = value", ErrInvalidSQL)
		}
		col := strings.TrimSpace(cond[:eq])
		valRaw := strings.TrimSpace(cond[eq+1:])

		v, err := parseValue(valRaw)
		if err != nil {
			return nil, err
		}
		where = &WhereClause{Column: col, Value: v}
	}

	return &SelectStmt{
		TableName: tableName,
		Columns:   cols,
		Where:     where,
	}, nil
}

// -------------------- helpers --------------------

// splitCSV splits "a, b, c" into []string{"a","b","c"} and trims spaces.
func splitCSV(s string) []string {
	parts := splitComma(s)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// splitComma splits by commas, but does NOT handle commas inside quotes.
// (good enough for v1; we’ll improve later if needed)
func splitComma(s string) []string {
	raw := strings.Split(s, ",")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

// parseValue parses INT or single-quoted TEXT.
// Examples: 123, 'Alice'
func parseValue(tok string) (any, error) {
	if strings.HasPrefix(tok, "'") && strings.HasSuffix(tok, "'") {
		return tok[1 : len(tok)-1], nil
	}

	if strings.HasPrefix(tok, "\"") && strings.HasSuffix(tok, "\"") {
		return tok[1 : len(tok)-1], nil
	}

	tokInt, e := strconv.Atoi(tok)
	if e == nil {
		return tokInt, nil
	}
	// 仮実装（未完成扱いにしたいのでエラー返す）
	_ = tok
	return nil, fmt.Errorf("%w: parseValue not implemented", ErrInvalidSQL)
}

// tiny helper: checks all digits
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
