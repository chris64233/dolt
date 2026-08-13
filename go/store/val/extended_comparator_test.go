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

package val

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/dolthub/go-mysql-server/sql"
	"github.com/stretchr/testify/require"
)

func TestPrefixDescriptorComparesOutOfBandAdaptiveStrings(t *testing.T) {
	ctx := context.Background()
	vs := &adaptiveCompareStore{}
	handler := bytewiseExtendedHandler{}
	desc := NewTupleDescriptorWithArgs(
		TupleDescriptorArgs{
			Handlers:   []TupleTypeHandler{nil, handler},
			ValueStore: vs,
		},
		Type{Enc: StringAdaptiveEnc},
		Type{Enc: ExtendedEnc},
	)

	left := buildAdaptiveStringTuple(t, ctx, desc, vs, strings.Repeat("a", int(DefaultTupleLengthTarget)+1))
	right := buildAdaptiveStringTuple(t, ctx, desc, vs, strings.Repeat("b", int(DefaultTupleLengthTarget)+1))
	prefixDesc := desc.PrefixDesc(desc.Count())

	cmp, err := prefixDesc.Compare(ctx, left, right)
	require.NoError(t, err)
	require.Less(t, cmp, 0)
}

func buildAdaptiveStringTuple(t *testing.T, ctx context.Context, desc *TupleDesc, vs ValueStore, value string) Tuple {
	t.Helper()

	tb := NewTupleBuilder(desc, vs)
	require.NoError(t, tb.PutAdaptiveStringFromInline(ctx, 0, value))
	tb.PutExtended(1, []byte("same-key-suffix"))

	tup, err := tb.Build(ctx, testPool)
	require.NoError(t, err)
	require.True(t, AdaptiveValue(desc.GetField(0, tup)).IsOutOfBand())
	return tup
}

type adaptiveCompareStore struct {
	TestValueStore
}

func (s *adaptiveCompareStore) CompareAdaptive(ctx context.Context, l AdaptiveValue, r AdaptiveValue, encoding Encoding) (int, error) {
	left, err := l.getUnderlyingBytes(ctx, s)
	if err != nil {
		return 0, err
	}
	right, err := r.getUnderlyingBytes(ctx, s)
	if err != nil {
		return 0, err
	}
	return bytes.Compare(left, right), nil
}

func (s *adaptiveCompareStore) CompareAdaptiveCollatedStrings(ctx context.Context, l AdaptiveValue, r AdaptiveValue, collation sql.CollationID) (int, error) {
	return s.CompareAdaptive(ctx, l, r, StringAdaptiveEnc)
}

type bytewiseExtendedHandler struct{}

var _ TupleTypeHandler = bytewiseExtendedHandler{}

func (bytewiseExtendedHandler) SerializedCompare(ctx context.Context, v1 []byte, v2 []byte) (int, error) {
	return bytes.Compare(v1, v2), nil
}

func (bytewiseExtendedHandler) SerializeValue(ctx context.Context, val any) ([]byte, error) {
	switch v := val.(type) {
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	default:
		return nil, fmt.Errorf("unsupported extended value type %T", val)
	}
}

func (bytewiseExtendedHandler) DeserializeValue(ctx context.Context, val []byte) (any, error) {
	return append([]byte(nil), val...), nil
}

func (bytewiseExtendedHandler) FormatValue(val any) (string, error) {
	switch v := val.(type) {
	case []byte:
		return string(v), nil
	case string:
		return v, nil
	default:
		return "", fmt.Errorf("unsupported extended value type %T", val)
	}
}

func (bytewiseExtendedHandler) SerializationCompatible(other TupleTypeHandler) bool {
	_, ok := other.(bytewiseExtendedHandler)
	return ok
}

func (bytewiseExtendedHandler) ConvertSerialized(ctx context.Context, other TupleTypeHandler, val []byte) ([]byte, error) {
	return append([]byte(nil), val...), nil
}
