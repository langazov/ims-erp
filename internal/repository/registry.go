package repository

import (
	"fmt"
	"reflect"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/bsoncodec"
	"go.mongodb.org/mongo-driver/bson/bsonrw"
	"go.mongodb.org/mongo-driver/bson/bsontype"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

var (
	decimalType = reflect.TypeOf(decimal.Decimal{})
	uuidType    = reflect.TypeOf(uuid.UUID{})
)

// maxDecimalDigits is the precision of a BSON Decimal128.
const maxDecimalDigits = 34

// NewRegistry returns the BSON registry every MongoDB client must use.
//
// The driver has no knowledge of decimal.Decimal and would store it as an empty
// document, losing the amount. The registry stores decimals as Decimal128, and
// UUIDs as strings so they match the string IDs used in filters and events.
func NewRegistry() *bsoncodec.Registry {
	registry := bson.NewRegistry()
	registry.RegisterTypeEncoder(decimalType, bsoncodec.ValueEncoderFunc(encodeDecimal))
	registry.RegisterTypeDecoder(decimalType, bsoncodec.ValueDecoderFunc(decodeDecimal))
	registry.RegisterTypeEncoder(uuidType, bsoncodec.ValueEncoderFunc(encodeUUID))
	registry.RegisterTypeDecoder(uuidType, bsoncodec.ValueDecoderFunc(decodeUUID))
	return registry
}

func encodeDecimal(_ bsoncodec.EncodeContext, vw bsonrw.ValueWriter, val reflect.Value) error {
	value, ok := val.Interface().(decimal.Decimal)
	if !ok {
		return fmt.Errorf("cannot encode %s as a decimal", val.Type())
	}
	if digits := value.NumDigits(); digits > maxDecimalDigits {
		value = value.Round(int32(maxDecimalDigits-digits) - value.Exponent())
	}
	parsed, err := primitive.ParseDecimal128(value.String())
	if err != nil {
		return fmt.Errorf("failed to encode decimal %s: %w", value, err)
	}
	return vw.WriteDecimal128(parsed)
}

func decodeDecimal(_ bsoncodec.DecodeContext, vr bsonrw.ValueReader, val reflect.Value) error {
	var value decimal.Decimal
	switch vr.Type() {
	case bsontype.Decimal128:
		raw, err := vr.ReadDecimal128()
		if err != nil {
			return fmt.Errorf("failed to read decimal: %w", err)
		}
		if value, err = decimal.NewFromString(raw.String()); err != nil {
			return fmt.Errorf("failed to decode decimal: %w", err)
		}
	case bsontype.String:
		raw, err := vr.ReadString()
		if err != nil {
			return fmt.Errorf("failed to read decimal: %w", err)
		}
		if value, err = decimal.NewFromString(raw); err != nil {
			return fmt.Errorf("failed to decode decimal: %w", err)
		}
	case bsontype.Double:
		raw, err := vr.ReadDouble()
		if err != nil {
			return fmt.Errorf("failed to read decimal: %w", err)
		}
		value = decimal.NewFromFloat(raw)
	case bsontype.Int32:
		raw, err := vr.ReadInt32()
		if err != nil {
			return fmt.Errorf("failed to read decimal: %w", err)
		}
		value = decimal.NewFromInt32(raw)
	case bsontype.Int64:
		raw, err := vr.ReadInt64()
		if err != nil {
			return fmt.Errorf("failed to read decimal: %w", err)
		}
		value = decimal.NewFromInt(raw)
	case bsontype.Null:
		if err := vr.ReadNull(); err != nil {
			return fmt.Errorf("failed to read decimal: %w", err)
		}
	default:
		// Documents written before this codec existed hold an empty document.
		// The amount is gone, so zero is all that can be returned.
		if err := vr.Skip(); err != nil {
			return fmt.Errorf("failed to skip invalid decimal: %w", err)
		}
	}
	val.Set(reflect.ValueOf(value))
	return nil
}

func encodeUUID(_ bsoncodec.EncodeContext, vw bsonrw.ValueWriter, val reflect.Value) error {
	value, ok := val.Interface().(uuid.UUID)
	if !ok {
		return fmt.Errorf("cannot encode %s as a UUID", val.Type())
	}
	return vw.WriteString(value.String())
}

func decodeUUID(_ bsoncodec.DecodeContext, vr bsonrw.ValueReader, val reflect.Value) error {
	var value uuid.UUID
	switch vr.Type() {
	case bsontype.String:
		raw, err := vr.ReadString()
		if err != nil {
			return fmt.Errorf("failed to read UUID: %w", err)
		}
		if raw != "" {
			if value, err = uuid.Parse(raw); err != nil {
				return fmt.Errorf("failed to decode UUID: %w", err)
			}
		}
	case bsontype.Binary:
		raw, _, err := vr.ReadBinary()
		if err != nil {
			return fmt.Errorf("failed to read UUID: %w", err)
		}
		if value, err = uuid.FromBytes(raw); err != nil {
			return fmt.Errorf("failed to decode UUID: %w", err)
		}
	case bsontype.Null:
		if err := vr.ReadNull(); err != nil {
			return fmt.Errorf("failed to read UUID: %w", err)
		}
	default:
		return fmt.Errorf("cannot decode %s as a UUID", vr.Type())
	}
	val.Set(reflect.ValueOf(value))
	return nil
}
