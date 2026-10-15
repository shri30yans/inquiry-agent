package migrate

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type atomicTestTx struct {
	pgx.Tx
	failLedger bool
	committed  bool
	rolledBack bool
	statements []string
}

func (t *atomicTestTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	t.statements = append(t.statements, sql)
	if t.failLedger && strings.Contains(sql, "INSERT INTO schema_migrations") {
		return pgconn.CommandTag{}, errors.New("ledger unavailable")
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}
func (t *atomicTestTx) Commit(context.Context) error   { t.committed = true; return nil }
func (t *atomicTestTx) Rollback(context.Context) error { t.rolledBack = true; return nil }

type atomicTestConn struct {
	conn
	tx *atomicTestTx
}

func (c atomicTestConn) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return c.tx, nil }

func TestMigrationLedgerFailureDoesNotCommitDDL(t *testing.T) {
	tx := &atomicTestTx{failLedger: true}
	err := applyOne(context.Background(), atomicTestConn{tx: tx}, Migration{Version: 1, Name: "sample", Up: "CREATE TABLE sample(id int)", Hash: "hash"})
	if err == nil || tx.committed || !tx.rolledBack {
		t.Fatalf("error=%v committed=%v rollback=%v", err, tx.committed, tx.rolledBack)
	}
	if len(tx.statements) != 2 {
		t.Fatalf("expected DDL and ledger in same transaction, got %v", tx.statements)
	}
}
func TestMigrationDDLAndLedgerCommitTogether(t *testing.T) {
	tx := &atomicTestTx{}
	if err := applyOne(context.Background(), atomicTestConn{tx: tx}, Migration{Version: 1, Name: "sample", Up: "SELECT 1", Hash: "hash"}); err != nil {
		t.Fatal(err)
	}
	if !tx.committed || len(tx.statements) != 2 || !strings.Contains(tx.statements[1], "schema_migrations") {
		t.Fatalf("ledger not committed with DDL: %+v", tx)
	}
}
