package config

import (
	"errors"
	"fmt"
	"math"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrInvalidValue reports a value that cannot be parsed into its target type.
	ErrInvalidValue = errors.New("invalid config value")
	// ErrMissingEnv reports an environment variable that is not set.
	ErrMissingEnv = errors.New("environment variable is not set")
	// ErrInvalidEnvRef reports an invalid env reference table.
	ErrInvalidEnvRef = errors.New("invalid environment reference")
	// ErrUnsupportedType reports a value type that is not supported.
	ErrUnsupportedType = errors.New("unsupported config value type")
)

// Value holds a TOML literal or an env reference table.
type Value[T any] struct {
	value *T
}

// Or returns the value, or the fallback when the value is not set.
func (v Value[T]) Or(fallback T) T {
	if v.value != nil {
		return *v.value
	}

	return fallback
}

// WithDefault returns the value, or a value holding fallback when it is not set.
func (v Value[T]) WithDefault(fallback T) Value[T] {
	if v.value != nil {
		return v
	}

	return Value[T]{value: &fallback}
}

// UnmarshalTOML implements toml.Unmarshaler.
func (v *Value[T]) UnmarshalTOML(raw any) error {
	name, ref, err := envName(raw)
	if err != nil {
		return err
	}

	if ref {
		value, ok := os.LookupEnv(name)
		if !ok {
			return fmt.Errorf("%w: %s", ErrMissingEnv, name)
		}

		raw = value
	}

	value, err := parseValue[T](raw)
	if err != nil {
		return err
	}

	v.value = &value

	return nil
}

func envName(raw any) (string, bool, error) {
	table, ok := raw.(map[string]any)
	if !ok {
		return "", false, nil
	}

	if len(table) != 1 {
		return "", true, fmt.Errorf("%w: expected only an env key", ErrInvalidEnvRef)
	}

	name, ok := table["env"].(string)
	if !ok || name == "" {
		return "", true, fmt.Errorf("%w: missing env key", ErrInvalidEnvRef)
	}

	return name, true, nil
}

//nolint:gocyclo // Scalar type dispatch is a linear switch.
func parseValue[T any](raw any) (T, error) {
	var out T

	switch ptr := any(&out).(type) {
	case *string:
		value, err := rawString(raw)
		if err != nil {
			return out, err
		}

		*ptr = value
	case *bool:
		switch value := raw.(type) {
		case bool:
			*ptr = value
		case string:
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return out, fmt.Errorf("%w: %w", ErrInvalidValue, err)
			}

			*ptr = parsed
		default:
			return out, invalidValue(raw, "bool")
		}
	case *int:
		switch value := raw.(type) {
		case int64:
			*ptr = int(value)
		case string:
			parsed, err := strconv.Atoi(value)
			if err != nil {
				return out, fmt.Errorf("%w: %w", ErrInvalidValue, err)
			}

			*ptr = parsed
		default:
			return out, invalidValue(raw, "int")
		}
	case *int64:
		switch value := raw.(type) {
		case int64:
			*ptr = value
		case string:
			parsed, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return out, fmt.Errorf("%w: %w", ErrInvalidValue, err)
			}

			*ptr = parsed
		default:
			return out, invalidValue(raw, "int64")
		}
	case *uint32:
		switch value := raw.(type) {
		case int64:
			if value < 0 || value > math.MaxUint32 {
				return out, invalidValue(raw, "uint32")
			}

			*ptr = uint32(value)
		case string:
			parsed, err := strconv.ParseUint(value, 10, 32)
			if err != nil {
				return out, fmt.Errorf("%w: %w", ErrInvalidValue, err)
			}

			*ptr = uint32(parsed)
		default:
			return out, invalidValue(raw, "uint32")
		}
	case *uint64:
		switch value := raw.(type) {
		case int64:
			if value < 0 {
				return out, invalidValue(raw, "uint64")
			}

			*ptr = uint64(value)
		case string:
			parsed, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				return out, fmt.Errorf("%w: %w", ErrInvalidValue, err)
			}

			*ptr = parsed
		default:
			return out, invalidValue(raw, "uint64")
		}
	case *float32:
		switch value := raw.(type) {
		case float64:
			*ptr = float32(value)
		case int64:
			*ptr = float32(value)
		case string:
			parsed, err := strconv.ParseFloat(value, 32)
			if err != nil {
				return out, fmt.Errorf("%w: %w", ErrInvalidValue, err)
			}

			*ptr = float32(parsed)
		default:
			return out, invalidValue(raw, "float")
		}
	case *time.Duration:
		text, err := rawString(raw)
		if err != nil {
			return out, err
		}

		value, err := time.ParseDuration(text)
		if err != nil {
			return out, fmt.Errorf("%w: %w", ErrInvalidValue, err)
		}

		*ptr = value
	case *netip.Prefix:
		text, err := rawString(raw)
		if err != nil {
			return out, err
		}

		value, err := netip.ParsePrefix(text)
		if err != nil {
			return out, fmt.Errorf("%w: %w", ErrInvalidValue, err)
		}

		*ptr = value
	case *[]string:
		value, err := parseStrings(raw)
		if err != nil {
			return out, err
		}

		*ptr = value
	default:
		return out, fmt.Errorf("%w: %T", ErrUnsupportedType, out)
	}

	return out, nil
}

func rawString(raw any) (string, error) {
	value, ok := raw.(string)
	if !ok {
		return "", invalidValue(raw, "string")
	}

	return value, nil
}

func parseStrings(raw any) ([]string, error) {
	switch values := raw.(type) {
	case string:
		if values == "" {
			return []string{}, nil
		}

		parts := strings.Split(values, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}

		return parts, nil
	case []string:
		return append([]string(nil), values...), nil
	case []any:
		out := make([]string, len(values))
		for i, item := range values {
			value, ok := item.(string)
			if !ok {
				return nil, invalidValue(item, "string")
			}

			out[i] = value
		}

		return out, nil
	default:
		return nil, invalidValue(raw, "string array")
	}
}

func invalidValue(raw any, want string) error {
	return fmt.Errorf("%w: got %T, want %s", ErrInvalidValue, raw, want)
}
