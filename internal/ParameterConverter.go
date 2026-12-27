// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"encoding"
	"errors"
	"fmt"
	"reflect"
	"strconv"
)

func supportsStringConversion(target reflect.Type) bool {
	if target == nil {
		return false
	}
	return canConvertString(target)
}

func canConvertString(typ reflect.Type) bool {
	if typ == nil {
		return false
	}
	if typ.Kind() == reflect.Ptr {
		if typ.Implements(textUnmarshalerType) {
			return true
		}
		return canConvertString(typ.Elem())
	}
	if reflect.PointerTo(typ).Implements(textUnmarshalerType) {
		return true
	}
	return isStringScalarKind(typ.Kind())
}

func isStringScalarKind(kind reflect.Kind) bool {
	switch kind {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

func convertStringValue(value string, typ reflect.Type) (reflect.Value, error) {
	if typ == nil {
		return reflect.Value{}, errors.New("target type cannot be nil")
	}
	if !canConvertString(typ) {
		return reflect.Value{}, fmt.Errorf("unsupported struct field type %q", typ.String())
	}
	if typ.Kind() == reflect.Ptr {
		if typ.Implements(textUnmarshalerType) {
			pointer := reflect.New(typ.Elem())
			if err := pointer.Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(value)); err != nil {
				return reflect.Value{}, fmt.Errorf("cannot bind value as %s: %w", typ.String(), err)
			}
			return pointer, nil
		}
		converted, err := convertStringValue(value, typ.Elem())
		if err != nil {
			return reflect.Value{}, err
		}
		pointer := reflect.New(typ.Elem())
		pointer.Elem().Set(converted)
		return pointer, nil
	}
	if reflect.PointerTo(typ).Implements(textUnmarshalerType) {
		pointer := reflect.New(typ)
		if err := pointer.Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(value)); err != nil {
			return reflect.Value{}, fmt.Errorf("cannot bind value as %s: %w", typ.String(), err)
		}
		return pointer.Elem(), nil
	}
	result := reflect.New(typ).Elem()
	if err := setScalarString(value, result); err != nil {
		return reflect.Value{}, err
	}
	return result, nil
}

func assignStringValue(value string, destination reflect.Value) error {
	if !destination.IsValid() || !destination.CanSet() {
		return errors.New("parameter field cannot be assigned")
	}
	typ := destination.Type()
	if !canConvertString(typ) {
		return fmt.Errorf("unsupported struct field type %q", typ.String())
	}
	if typ.Kind() == reflect.Ptr || typ.Implements(textUnmarshalerType) || reflect.PointerTo(typ).Implements(textUnmarshalerType) {
		converted, err := convertStringValue(value, typ)
		if err != nil {
			return err
		}
		if !converted.Type().AssignableTo(typ) {
			return fmt.Errorf("parameter value of type %s cannot be assigned to field of type %s", converted.Type(), typ)
		}
		destination.Set(converted)
		return nil
	}
	return setScalarString(value, destination)
}

func setScalarString(value string, destination reflect.Value) error {
	switch destination.Kind() {
	case reflect.String:
		destination.SetString(value)
	case reflect.Bool:
		converted, err := strconv.ParseBool(value)
		if err != nil {
			return err
		}
		destination.SetBool(converted)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		converted, err := strconv.ParseInt(value, 10, destination.Type().Bits())
		if err != nil {
			return err
		}
		destination.SetInt(converted)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		converted, err := strconv.ParseUint(value, 10, destination.Type().Bits())
		if err != nil {
			return err
		}
		destination.SetUint(converted)
	case reflect.Float32, reflect.Float64:
		converted, err := strconv.ParseFloat(value, destination.Type().Bits())
		if err != nil {
			return err
		}
		destination.SetFloat(converted)
	default:
		return fmt.Errorf("unsupported struct field type %q", destination.Type().String())
	}
	return nil
}
