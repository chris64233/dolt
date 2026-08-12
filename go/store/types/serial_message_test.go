// Copyright 2026 Dolthub, Inc.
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

package types

import (
	"testing"

	flatbuffers "github.com/dolthub/flatbuffers/v23/go"
	"github.com/stretchr/testify/assert"

	"github.com/dolthub/dolt/go/gen/fb/serial"
)

func TestSerialMessageHumanReadableStringWithCheckConstraints(t *testing.T) {
	msg := SerialMessage(testTableSchemaMessageWithCheckConstraint())

	humanReadable := msg.HumanReadableString()
	assert.Contains(t, humanReadable, "Name: chk_c1")
	assert.Contains(t, humanReadable, "Expression: c1 > 3")
	assert.Contains(t, humanReadable, "Enforced: true")
}

func testTableSchemaMessageWithCheckConstraint() []byte {
	builder := flatbuffers.NewBuilder(128)

	checkName := builder.CreateString("chk_c1")
	checkExpression := builder.CreateString("c1 > 3")
	serial.CheckConstraintStart(builder)
	serial.CheckConstraintAddName(builder, checkName)
	serial.CheckConstraintAddExpression(builder, checkExpression)
	serial.CheckConstraintAddEnforced(builder, true)
	check := serial.CheckConstraintEnd(builder)

	serial.TableSchemaStartChecksVector(builder, 1)
	builder.PrependUOffsetT(check)
	checks := builder.EndVector(1)

	serial.IndexStartIndexColumnsVector(builder, 0)
	indexColumns := builder.EndVector(0)
	serial.IndexStartKeyColumnsVector(builder, 0)
	keyColumns := builder.EndVector(0)
	serial.IndexStartValueColumnsVector(builder, 0)
	valueColumns := builder.EndVector(0)

	indexName := builder.CreateString("primary")
	serial.IndexStart(builder)
	serial.IndexAddName(builder, indexName)
	serial.IndexAddIndexColumns(builder, indexColumns)
	serial.IndexAddKeyColumns(builder, keyColumns)
	serial.IndexAddValueColumns(builder, valueColumns)
	serial.IndexAddPrimaryKey(builder, true)
	clusteredIndex := serial.IndexEnd(builder)

	serial.TableSchemaStartColumnsVector(builder, 0)
	columns := builder.EndVector(0)
	serial.TableSchemaStartSecondaryIndexesVector(builder, 0)
	secondaryIndexes := builder.EndVector(0)

	serial.TableSchemaStart(builder)
	serial.TableSchemaAddColumns(builder, columns)
	serial.TableSchemaAddClusteredIndex(builder, clusteredIndex)
	serial.TableSchemaAddSecondaryIndexes(builder, secondaryIndexes)
	serial.TableSchemaAddChecks(builder, checks)
	tableSchema := serial.TableSchemaEnd(builder)

	return serial.FinishMessage(builder, tableSchema, []byte(serial.TableSchemaFileID))
}
