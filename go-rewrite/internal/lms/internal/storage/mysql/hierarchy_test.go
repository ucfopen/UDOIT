package mysql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"rewritetest/internal/lms/internal/record"
)

type hierarchyConnector struct {
	state *hierarchyDBState
}

func (c hierarchyConnector) Connect(context.Context) (driver.Conn, error) {
	return &hierarchyConn{state: c.state}, nil
}

func (hierarchyConnector) Driver() driver.Driver { return hierarchyDriver{} }

type hierarchyDriver struct{}

func (hierarchyDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("hierarchy test driver requires connector")
}

type hierarchyDBState struct {
	statements []string
	failAt     int
	committed  bool
	rolledBack bool
}

type hierarchyConn struct {
	state *hierarchyDBState
}

func (c *hierarchyConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("Prepare is not implemented")
}

func (*hierarchyConn) Close() error { return nil }

func (c *hierarchyConn) Begin() (driver.Tx, error) {
	return &hierarchyTx{state: c.state}, nil
}

func (c *hierarchyConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return c.Begin()
}

func (c *hierarchyConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.state.statements = append(c.state.statements, query)
	if c.state.failAt > 0 && len(c.state.statements) == c.state.failAt {
		return nil, errors.New("forced hierarchy write failure")
	}
	return driver.RowsAffected(1), nil
}

type hierarchyTx struct {
	state *hierarchyDBState
}

func (tx *hierarchyTx) Commit() error {
	tx.state.committed = true
	return nil
}

func (tx *hierarchyTx) Rollback() error {
	tx.state.rolledBack = true
	return nil
}

func newHierarchyTestStore(t *testing.T, state *hierarchyDBState) *Store {
	t.Helper()
	db := sql.OpenDB(hierarchyConnector{state: state})
	t.Cleanup(func() { _ = db.Close() })
	return New(db, nil)
}

func TestSyncHierarchyReplacesSnapshotTransactionally(t *testing.T) {
	state := &hierarchyDBState{}
	store := newHierarchyTestStore(t, state)

	err := store.SyncHierarchy(
		context.Background(), 42,
		[]record.HierarchyNode{{CourseID: 42, ExternalID: "module:9", Kind: "module", Title: "Week 1"}},
		[]record.ResourceMembership{
			{CourseID: 42, ExternalID: "module-item:91", HierarchyExternalID: "module:9", ResourceKind: "file", ResourceExternalID: "file:34"},
			{CourseID: 42, ExternalID: "module-item:92", HierarchyExternalID: "module:9", ResourceKind: "file", ResourceExternalID: "file:34"},
		},
	)
	if err != nil {
		t.Fatalf("SyncHierarchy returned error: %v", err)
	}
	if !state.committed || state.rolledBack {
		t.Fatalf("transaction state: committed=%t rolledBack=%t, want committed only", state.committed, state.rolledBack)
	}
	if len(state.statements) != 5 {
		t.Fatalf("executed %d statements, want 5: %v", len(state.statements), state.statements)
	}
	if !strings.Contains(state.statements[0], "DELETE FROM lms_resource_membership") || !strings.Contains(state.statements[1], "DELETE FROM lms_hierarchy_node") {
		t.Fatalf("snapshot deletions were not ordered before inserts: %v", state.statements)
	}
	if !strings.Contains(state.statements[3], "INSERT INTO lms_resource_membership") || !strings.Contains(state.statements[4], "INSERT INTO lms_resource_membership") {
		t.Fatalf("both repeated placements were not inserted: %v", state.statements)
	}
}

func TestSyncHierarchyRollsBackOnWriteFailure(t *testing.T) {
	state := &hierarchyDBState{failAt: 3}
	store := newHierarchyTestStore(t, state)

	err := store.SyncHierarchy(
		context.Background(), 42,
		[]record.HierarchyNode{{CourseID: 42, ExternalID: "module:9", Kind: "module", Title: "Week 1"}},
		nil,
	)
	if err == nil {
		t.Fatal("SyncHierarchy returned nil error, want forced database failure")
	}
	if state.committed || !state.rolledBack {
		t.Fatalf("transaction state: committed=%t rolledBack=%t, want rollback only", state.committed, state.rolledBack)
	}
}

func TestHierarchyNodesParentFirstSortsAndRejectsInvalidTrees(t *testing.T) {
	nodes := []record.HierarchyNode{
		{ExternalID: "leaf", ParentExternalID: "child"},
		{ExternalID: "child", ParentExternalID: "root"},
		{ExternalID: "root"},
	}
	ordered, err := hierarchyNodesParentFirst(nodes)
	if err != nil {
		t.Fatalf("hierarchyNodesParentFirst returned error: %v", err)
	}
	if len(ordered) != 3 || ordered[0].ExternalID != "root" || ordered[1].ExternalID != "child" || ordered[2].ExternalID != "leaf" {
		t.Fatalf("ordered hierarchy = %+v, want root, child, leaf", ordered)
	}

	for name, invalid := range map[string][]record.HierarchyNode{
		"missing parent": {{ExternalID: "child", ParentExternalID: "missing"}},
		"cycle": {
			{ExternalID: "first", ParentExternalID: "second"},
			{ExternalID: "second", ParentExternalID: "first"},
		},
		"duplicate ID": {{ExternalID: "same"}, {ExternalID: "same"}},
		"empty ID":     {{ExternalID: ""}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := hierarchyNodesParentFirst(invalid); err == nil {
				t.Fatal("hierarchyNodesParentFirst returned nil error for invalid tree")
			}
		})
	}
}
