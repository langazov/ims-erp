package repository

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
)

type registryDoc struct {
	ID     uuid.UUID       `bson:"_id"`
	Parent *uuid.UUID      `bson:"parent"`
	Amount decimal.Decimal `bson:"amount"`
}

func TestRegistry_RoundTrip(t *testing.T) {
	parent := uuid.New()
	for _, amount := range []string{"0", "12.34", "-0.01", "100000000000000.99", "0.3333333333333333"} {
		t.Run(amount, func(t *testing.T) {
			want := registryDoc{ID: uuid.New(), Parent: &parent, Amount: decimal.RequireFromString(amount)}
			data, err := bson.MarshalWithRegistry(NewRegistry(), want)
			require.NoError(t, err)

			assert.Equal(t, want.ID.String(), bson.Raw(data).Lookup("_id").StringValue())

			var got registryDoc
			require.NoError(t, bson.UnmarshalWithRegistry(NewRegistry(), data, &got))
			assert.True(t, want.Amount.Equal(got.Amount), "got %s", got.Amount)
			assert.Equal(t, want.ID, got.ID)
			assert.Equal(t, parent, *got.Parent)
		})
	}
}

func TestRegistry_NilPointer(t *testing.T) {
	data, err := bson.MarshalWithRegistry(NewRegistry(), registryDoc{ID: uuid.New()})
	require.NoError(t, err)
	var got registryDoc
	require.NoError(t, bson.UnmarshalWithRegistry(NewRegistry(), data, &got))
	assert.Nil(t, got.Parent)
}

func TestRegistry_RoundsBeyondDecimal128Precision(t *testing.T) {
	amount := decimal.RequireFromString("1.23456789012345678901234567890123456789")
	data, err := bson.MarshalWithRegistry(NewRegistry(), registryDoc{Amount: amount})
	require.NoError(t, err)
	var got registryDoc
	require.NoError(t, bson.UnmarshalWithRegistry(NewRegistry(), data, &got))
	assert.True(t, amount.Sub(got.Amount).Abs().LessThan(decimal.New(1, -30)))
}

func TestRegistry_DecodesOldValues(t *testing.T) {
	id := uuid.New()
	tests := []struct {
		name   string
		amount interface{}
		want   string
	}{
		{"string", "5.50", "5.5"},
		{"double", 2.5, "2.5"},
		{"int32", int32(7), "7"},
		{"int64", int64(8), "8"},
		{"null", nil, "0"},
		{"lost amount", bson.D{}, "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := bson.Marshal(bson.M{"_id": id, "amount": tt.amount}) // binary UUID
			require.NoError(t, err)
			var got registryDoc
			require.NoError(t, bson.UnmarshalWithRegistry(NewRegistry(), data, &got))
			assert.Equal(t, id, got.ID)
			assert.Equal(t, tt.want, got.Amount.String())
		})
	}
}
