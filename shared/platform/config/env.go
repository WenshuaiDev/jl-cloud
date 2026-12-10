package config

import (
	"encoding"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var timeDurationType = reflect.TypeOf(time.Duration(0))

func applyEnvOverrides(out any) error {
	return applyEnvStruct(reflect.ValueOf(out).Elem(), "")
}

func applyEnvStruct(value reflect.Value, path string) error {
	var ok bool
	value, ok = indirectEnvStructValue(value)
	if !ok {
		return nil
	}
	for i := 0; i < value.NumField(); i++ {
		structField := value.Type().Field(i)
		if structField.PkgPath != "" {
			continue
		}
		field := value.Field(i)
		fieldPath := joinConfigPath(path, yamlFieldName(structField))
		envName := strings.TrimSpace(structField.Tag.Get("env"))
		if envName == "-" {
			continue
		}
		if envName != "" {
			if raw, ok := os.LookupEnv(envName); ok {
				if err := setStringValue(field, raw); err != nil {
					return fmt.Errorf("%s (%s): %w", fieldPath, envName, err)
				}
			}
		}
		if shouldDescend(field) {
			if err := applyEnvStruct(field, fieldPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func indirectEnvStructValue(value reflect.Value) (reflect.Value, bool) {
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			if !value.CanSet() || value.Type().Elem().Kind() != reflect.Struct || !typeHasSetEnv(value.Type().Elem(), make(map[reflect.Type]bool)) {
				return value, false
			}
			value.Set(reflect.New(value.Type().Elem()))
		}
		value = value.Elem()
	}
	return value, value.Kind() == reflect.Struct
}

func typeHasSetEnv(typ reflect.Type, seen map[reflect.Type]bool) bool {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return false
	}
	if seen[typ] {
		return false
	}
	seen[typ] = true
	for field := range typ.Fields() {
		if field.PkgPath != "" {
			continue
		}
		envName := strings.TrimSpace(field.Tag.Get("env"))
		if envName == "-" {
			continue
		}
		if envName != "" {
			if _, ok := os.LookupEnv(envName); ok {
				return true
			}
		}
		if typeHasSetEnv(field.Type, seen) {
			return true
		}
	}
	return false
}

func shouldDescend(value reflect.Value) bool {
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return value.Type().Elem().Kind() == reflect.Struct
		}
		value = value.Elem()
	}
	return value.Kind() == reflect.Struct
}

func setStringValue(value reflect.Value, raw string) error {
	if !value.CanSet() {
		return errors.New("field cannot be set")
	}
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			value.Set(reflect.New(value.Type().Elem()))
		}
		value = value.Elem()
	}
	if value.CanAddr() {
		if unmarshaler, ok := value.Addr().Interface().(encoding.TextUnmarshaler); ok {
			return unmarshaler.UnmarshalText([]byte(raw))
		}
	}
	if value.Type() == timeDurationType {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return errors.New("invalid duration")
		}
		value.SetInt(int64(parsed))
		return nil
	}

	switch value.Kind() {
	case reflect.String:
		value.SetString(raw)
		return nil
	case reflect.Bool:
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return errors.New("invalid boolean")
		}
		value.SetBool(parsed)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		parsed, err := strconv.ParseInt(raw, 10, value.Type().Bits())
		if err != nil {
			return errors.New("invalid integer")
		}
		value.SetInt(parsed)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		parsed, err := strconv.ParseUint(raw, 10, value.Type().Bits())
		if err != nil {
			return errors.New("invalid unsigned integer")
		}
		value.SetUint(parsed)
		return nil
	case reflect.Float32, reflect.Float64:
		parsed, err := strconv.ParseFloat(raw, value.Type().Bits())
		if err != nil {
			return errors.New("invalid float")
		}
		value.SetFloat(parsed)
		return nil
	case reflect.Slice:
		return setSliceValue(value, raw)
	default:
		return fmt.Errorf("unsupported type %s", value.Type())
	}
}

func setSliceValue(value reflect.Value, raw string) error {
	if raw == "" {
		value.Set(reflect.MakeSlice(value.Type(), 0, 0))
		return nil
	}
	parts := strings.Split(raw, ",")
	result := reflect.MakeSlice(value.Type(), len(parts), len(parts))
	for i, part := range parts {
		if err := setStringValue(result.Index(i), strings.TrimSpace(part)); err != nil {
			return fmt.Errorf("element %d: %w", i, err)
		}
	}
	value.Set(result)
	return nil
}

func yamlFieldName(field reflect.StructField) string {
	if tag := field.Tag.Get("yaml"); tag != "" {
		name, _, _ := strings.Cut(tag, ",")
		if name != "" && name != "-" {
			return name
		}
	}
	return strings.ToLower(field.Name)
}

func joinConfigPath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "." + name
}
