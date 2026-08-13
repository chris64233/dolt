// Copyright 2023 Dolthub, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package dsess

import (
	"context"
	"fmt"
	"io"
	"testing"

	"github.com/dolthub/go-mysql-server/sql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dolthub/dolt/go/libraries/doltcore/doltdb"
	"github.com/dolthub/dolt/go/libraries/doltcore/ref"
	"github.com/dolthub/dolt/go/libraries/doltcore/sqle/dsess/mutexmap"
	"github.com/dolthub/dolt/go/libraries/doltcore/sqle/globalstate"
	"github.com/dolthub/dolt/go/store/hash"
)

func TestCoerceAutoIncrementValue(t *testing.T) {
	tests := []struct {
		val interface{}
		exp uint64
		err bool
	}{
		{
			val: nil,
			exp: uint64(0),
		},
		{
			val: int32(0),
			exp: uint64(0),
		},
		{
			val: int32(1),
			exp: uint64(1),
		},
		{
			val: uint32(1),
			exp: uint64(1),
		},
		{
			val: float32(1),
			exp: uint64(1),
		},
		{
			val: float32(1.1),
			exp: uint64(1),
		},
		{
			val: float32(1.9),
			exp: uint64(2),
		},
	}

	ctx := sql.NewEmptyContext()
	for _, test := range tests {
		name := fmt.Sprintf("Coerce %v to %v", test.val, test.exp)
		t.Run(name, func(t *testing.T) {
			act, err := doltdb.CoerceAutoIncrementValue(ctx, test.val)
			if test.err {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, test.exp, act)
		})
	}
}

func TestInitWithRoots(t *testing.T) {
	t.Run("EmptyRoots", func(t *testing.T) {
		ait := AutoIncrementTracker{
			dbName:     "test_database",
			sequences:  &SyncMap[string, doltdb.AutoIncrementState]{},
			mm:         mutexmap.NewMutexMap(),
			init:       make(chan struct{}),
			cancelInit: make(chan struct{}),
		}
		go ait.initWithRoots(context.Background())
		assert.NoError(t, ait.waitForInit())
	})
	t.Run("CloseCancelsInit", func(t *testing.T) {
		ait := AutoIncrementTracker{
			dbName:     "test_database",
			sequences:  &SyncMap[string, doltdb.AutoIncrementState]{},
			mm:         mutexmap.NewMutexMap(),
			init:       make(chan struct{}),
			cancelInit: make(chan struct{}),
		}
		go ait.initWithRoots(context.Background(), blockingRoot{})
		ait.Close()
		assert.Error(t, ait.waitForInit())
	})
}

func TestInitializeTableAutoIncrementReturnsLoadedState(t *testing.T) {
	table := fakeSequenceRelation{state: doltdb.AutoIncrementState(42)}
	ait := newTestAutoIncrementTracker("seq_test", table)
	ait.sequences.Store("seq_test", doltdb.AutoIncrementState(42))
	sqlCtx := newTestAutoIncrementContext(ait)

	state, ok, err := ait.initializeTableAutoIncrement(sqlCtx, "seq_test", nil)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, doltdb.AutoIncrementState(42), state)
}

func newTestAutoIncrementTracker(tableName string, table fakeSequenceRelation) *SequenceTracker[fakeSequenceRelation, doltdb.AutoIncrementState, uint64] {
	ait := &SequenceTracker[fakeSequenceRelation, doltdb.AutoIncrementState, uint64]{
		dbName:         "dolt",
		sequences:      &SyncMap[string, doltdb.AutoIncrementState]{},
		mm:             mutexmap.NewMutexMap(),
		init:           make(chan struct{}),
		cancelInit:     make(chan struct{}),
		relationSource: fakeRelationSource{tableName: tableName, table: table},
	}
	close(ait.init)
	return ait
}

func newTestAutoIncrementContext(ait *SequenceTracker[fakeSequenceRelation, doltdb.AutoIncrementState, uint64]) *sql.Context {
	ws := doltdb.EmptyWorkingSet(ref.NewWorkingSetRef("heads/main"))
	sessionState := newEmptyDatabaseSessionState()
	sessionState.dbName = "dolt"
	sessionState.checkedOutRevSpec = "main"
	sessionState.globalState = fakeGlobalState{tracker: ait}
	mainState := sessionState.NewEmptyBranchState("main", RevisionTypeBranch)
	mainState.workingSet = ws
	sess := DefaultSession(emptyDatabaseProvider(), nil)
	sess.dbStates["dolt"] = sessionState
	sess.SetCurrentDatabase("dolt")
	return sql.NewContext(context.Background(), sql.WithSession(sess))
}

type fakeSequenceRelation struct {
	state doltdb.AutoIncrementState
}

func (r fakeSequenceRelation) GetSequenceState(context.Context) (doltdb.AutoIncrementState, error) {
	return r.state, nil
}

func (r fakeSequenceRelation) HasSequenceState(context.Context) (bool, error) {
	return true, nil
}

func (r fakeSequenceRelation) GetSequenceSqlType(context.Context) (sql.Type, bool, error) {
	return nil, false, nil
}

func (r fakeSequenceRelation) SetSequenceState(context.Context, doltdb.AutoIncrementState) (fakeSequenceRelation, error) {
	return r, nil
}

func (r fakeSequenceRelation) TrySetSequenceState(*sql.Context, doltdb.AutoIncrementState) (fakeSequenceRelation, bool, error) {
	return r, true, nil
}

type fakeRelationSource struct {
	tableName string
	table     fakeSequenceRelation
}

func (s fakeRelationSource) GetRelation(context.Context, doltdb.RootValue, doltdb.TableName) (fakeSequenceRelation, string, bool, error) {
	return s.table, s.tableName, true, nil
}

func (s fakeRelationSource) GetRelations(context.Context, doltdb.RootValue, func(doltdb.TableName, fakeSequenceRelation) (bool, error)) error {
	return nil
}

type fakeGlobalState struct {
	tracker *SequenceTracker[fakeSequenceRelation, doltdb.AutoIncrementState, uint64]
}

func (s fakeGlobalState) GetSequenceTracker(*sql.Context, interface{}) (globalstate.SequenceTrackerBase, error) {
	return s.tracker, nil
}

func (s fakeGlobalState) AddSequenceTracker(*sql.Context, interface{}, globalstate.SequenceTrackerBase) error {
	return nil
}

func (s fakeGlobalState) InitWithRoots(*sql.Context, ...doltdb.Rootish) error {
	return nil
}

type emptyRowIter struct{}

func (emptyRowIter) Next(*sql.Context) (sql.Row, error) {
	return nil, io.EOF
}

func (emptyRowIter) Close(*sql.Context) error {
	return nil
}

type blockingRoot struct {
}

func (blockingRoot) ResolveRootValue(ctx context.Context) (doltdb.RootValue, error) {
	<-ctx.Done()
	return nil, context.Cause(ctx)
}

func (blockingRoot) HashOf() (hash.Hash, error) {
	return hash.Hash{}, nil
}
