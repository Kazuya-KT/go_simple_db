package parser

type Statement interface {
	stmtNode()
}

// ---------- CREATE TABLE ----------

type CreateTableStmt struct {
	TableName string
	Columns   []ColumnDef
}

func (*CreateTableStmt) stmtNode() {}

type ColumnType int

const (
	ColumnTypeInt ColumnType = iota
	ColumnTypeText
)

type ColumnDef struct {
	Name       string
	Type       ColumnType
	PrimaryKey bool
}

// ----INSERT----

type InsertStmt struct {
	TableName string
	Columns   []string
	Values    any
}

func (*InsertStmt) stmtNode() {}

// ---------- SELECT ----------

type SelectStmt struct {
	TableName string
	Columns   []string
	Where     *WhereClause // nil = WHEREなし
}

func (*SelectStmt) stmtNode() {}

type WhereClause struct {
	Column string
	Value  any
}
