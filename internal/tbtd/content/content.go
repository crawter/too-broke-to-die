// Copyright (C) 2026 crawter
// All rights reserved.

// Package content loads and validates authored, adapter-independent definitions.
package content

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"reflect"
	"strings"
	"unicode/utf8"

	monkit "github.com/spacemonkeygo/monkit/v3"
	"github.com/zeebo/errs"
)

var mon = monkit.Package()

var (
	// Error identifies unexpected content I/O failures.
	Error = errs.Class("content")
	// ErrInvalid identifies invalid authored data, including missing references.
	ErrInvalid = errs.Class("content invalid")
	// ErrMissingReference identifies an unresolved authored content identity.
	ErrMissingReference = errors.New("missing content reference")
	// ErrSourceOmitted identifies an absent editable visual canvas. Source-tree
	// generation and verification still require that canvas.
	ErrSourceOmitted = errors.New("editable visual source is omitted")
)

const maxDocumentBytes = 8 << 20

type jsonNullPolicy uint8

const (
	rejectJSONNull jsonNullPolicy = iota
	allowJSONNil
)

// LoadCompleteCampaign loads the shipped campaign and English catalogue. Partial
// installations remain available through LoadLevels for isolated authoring, but
// cannot pass this startup and packaging boundary.
func LoadCompleteCampaign(ctx context.Context, filesystem fs.FS) (_ *Campaign, _ *Text, err error) {
	defer mon.Task()(&ctx)(&err)

	set, err := LoadLevels(ctx, filesystem)
	if err != nil {
		return nil, nil, err
	}
	text, err := LoadEnglish(ctx, filesystem)
	if err != nil {
		return nil, nil, err
	}
	if err = set.Validate(Complete, text); err != nil {
		return nil, nil, err
	}
	if err = text.ValidateSharedKeys(ctx); err != nil {
		return nil, nil, err
	}
	if err = text.ValidateLevelKeys(ctx, set); err != nil {
		return nil, nil, err
	}
	definitions, err := NewLevelCampaign(ctx, set)
	if err != nil {
		return nil, nil, err
	}
	return definitions, text, nil
}

// readCampaignDocument checks exact spelling and duplicate fields while allowing
// omitted delivery metadata. Required level fields use readLevelDocument.
func readCampaignDocument(ctx context.Context, filesystem fs.FS, name string, target any) (err error) {
	defer mon.Task()(&ctx)(&err)

	if filesystem == nil || !fs.ValidPath(name) {
		return ErrInvalid.New("invalid content filesystem or path %q", name)
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	file, err := filesystem.Open(name)
	if err != nil {
		return Error.Wrap(fmt.Errorf("open %q: %w", name, err))
	}
	data, readErr := io.ReadAll(io.LimitReader(file, maxDocumentBytes+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		return Error.Wrap(fmt.Errorf("read or close %q: %w", name, errors.Join(readErr, closeErr)))
	}

	return decodeDocument(ctx, data, name, target, rejectJSONNull)
}

func decodeDocument(ctx context.Context, data []byte, name string, target any, nullPolicy jsonNullPolicy) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = ctx.Err(); err != nil {
		return err
	}
	if len(data) > maxDocumentBytes || !utf8.Valid(data) {
		return ErrInvalid.New("%s: invalid UTF-8 or oversized document", name)
	}
	if err = checkSurrogates(data); err != nil {
		return ErrInvalid.Wrap(fmt.Errorf("%s: %w", name, err))
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err = checkJSONValue(decoder, reflect.TypeOf(target).Elem(), "$", 0, nullPolicy); err != nil {
		return ErrInvalid.Wrap(fmt.Errorf("%s: %w", name, err))
	}
	if _, err = decoder.Token(); err != io.EOF {
		return ErrInvalid.New("%s: trailing or malformed JSON", name)
	}
	decoder = json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(target); err != nil {
		return ErrInvalid.Wrap(fmt.Errorf("%s: %w", name, err))
	}
	return nil
}

// checkSurrogates prevents encoding/json from silently replacing malformed
// UTF-16 escape sequences with U+FFFD. The decoder checks other syntax.
func checkSurrogates(data []byte) error {
	inString := false
	for i := 0; i < len(data); i++ {
		if !inString {
			if data[i] == '"' {
				inString = true
			}
			continue
		}
		if data[i] == '"' {
			inString = false
			continue
		}
		if data[i] != '\\' || i+1 >= len(data) {
			continue
		}
		i++
		if data[i] != 'u' {
			continue
		}
		value, ok := hexCodeUnit(data[i+1:])
		if !ok {
			return fmt.Errorf("invalid Unicode escape")
		}
		i += 4
		if value >= 0xdc00 && value <= 0xdfff {
			return fmt.Errorf("unpaired low surrogate")
		}
		if value >= 0xd800 && value <= 0xdbff {
			if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
				return fmt.Errorf("unpaired high surrogate")
			}
			low, ok := hexCodeUnit(data[i+3:])
			if !ok || low < 0xdc00 || low > 0xdfff {
				return fmt.Errorf("unpaired high surrogate")
			}
			i += 6
		}
	}
	return nil
}

func hexCodeUnit(data []byte) (uint16, bool) {
	if len(data) < 4 {
		return 0, false
	}
	var value uint16
	for _, digit := range data[:4] {
		value <<= 4
		switch {
		case digit >= '0' && digit <= '9':
			value += uint16(digit - '0')
		case digit >= 'a' && digit <= 'f':
			value += uint16(digit-'a') + 10
		case digit >= 'A' && digit <= 'F':
			value += uint16(digit-'A') + 10
		default:
			return 0, false
		}
	}
	return value, true
}

// checkJSONValue walks exact field names and collection lengths. The enclosing
// reader measures this per-token helper; the typed decoder checks scalars.
func checkJSONValue(decoder *json.Decoder, schema reflect.Type, path string, depth int, nullPolicy jsonNullPolicy) error {
	if depth > 64 {
		return fmt.Errorf("%s: nesting too deep", path)
	}
	nilCapable := schema.Kind() == reflect.Pointer || schema.Kind() == reflect.Slice
	for schema.Kind() == reflect.Pointer {
		schema = schema.Elem()
	}
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if token == nil {
		if nullPolicy == allowJSONNil && nilCapable {
			return nil
		}
		return fmt.Errorf("%s: null is not an authored value", path)
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		if schema.Kind() == reflect.Struct || schema.Kind() == reflect.Slice || schema.Kind() == reflect.Array {
			return fmt.Errorf("%s: expected structured value", path)
		}
		return nil
	}
	switch delimiter {
	case '{':
		if schema.Kind() != reflect.Struct {
			return fmt.Errorf("%s: unexpected object", path)
		}
		fields := make(map[string]reflect.Type, schema.NumField())
		for i := 0; i < schema.NumField(); i++ {
			field := schema.Field(i)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if !field.IsExported() || name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
			fields[name] = field.Type
		}
		seen := make(map[string]bool)
		for decoder.More() {
			keyToken, keyErr := decoder.Token()
			if keyErr != nil {
				return fmt.Errorf("%s: %w", path, keyErr)
			}
			key, ok := keyToken.(string)
			if !ok {
				return fmt.Errorf("%s: expected object key", path)
			}
			if seen[key] {
				return fmt.Errorf("%s: duplicate key %q", path, key)
			}
			seen[key] = true
			fieldType, exists := fields[key]
			if !exists {
				return fmt.Errorf("%s: unknown field %q", path, key)
			}
			if err := checkJSONValue(decoder, fieldType, path+"."+key, depth+1, nullPolicy); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
		return err
	case '[':
		if schema.Kind() != reflect.Slice && schema.Kind() != reflect.Array {
			return fmt.Errorf("%s: unexpected array", path)
		}
		count := 0
		for decoder.More() {
			if err := checkJSONValue(decoder, schema.Elem(), fmt.Sprintf("%s[%d]", path, count), depth+1, nullPolicy); err != nil {
				return err
			}
			count++
		}
		if schema.Kind() == reflect.Array && count != schema.Len() {
			return fmt.Errorf("%s: expected %d elements, got %d", path, schema.Len(), count)
		}
		_, err = decoder.Token()
		return err
	default:
		return fmt.Errorf("%s: unexpected delimiter %q", path, delimiter)
	}
}
