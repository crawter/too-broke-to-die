// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"
)

// LoadLevels discovers authored level and boss documents in repository layout.
// Missing directories are empty inventories; Validate decides completeness.
// Loading checks encoding and filenames, not references or localized wording.
func LoadLevels(ctx context.Context, filesystem fs.FS) (_ *LevelSet, err error) {
	defer mon.Task()(&ctx)(&err)

	if filesystem == nil {
		return nil, ErrInvalid.New("nil level filesystem")
	}
	set := &LevelSet{ContentVersion: ProductContentVersion}
	for _, directory := range []string{"content/data/levels", "content/data/bosses"} {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		entries, readErr := fs.ReadDir(filesystem, directory)
		if errors.Is(readErr, fs.ErrNotExist) {
			continue
		}
		if readErr != nil {
			return nil, Error.Wrap(readErr)
		}
		for _, entry := range entries {
			if entry.IsDir() || path.Ext(entry.Name()) != ".json" {
				continue
			}
			// These documents belong to the retained ServiceBays loader during
			// coexistence. All other JSON files belong to the level boundary.
			if directory == "content/data/bosses" && legacyBossDocument(entry.Name()) {
				continue
			}
			name := path.Join(directory, entry.Name())
			stem := strings.TrimSuffix(entry.Name(), ".json")
			if directory == "content/data/levels" {
				var document LevelDocument
				if err = readLevelDocument(ctx, filesystem, name, &document); err != nil {
					return nil, err
				}
				if stem != string(document.Level.ID) {
					return nil, ErrInvalid.New("%s: filename differs from level identity", name)
				}
				set.Levels = append(set.Levels, document)
				continue
			}
			var boss BossSpec
			if err = readLevelDocument(ctx, filesystem, name, &boss); err != nil {
				return nil, err
			}
			if stem != string(boss.ID) {
				return nil, ErrInvalid.New("%s: filename differs from boss identity", name)
			}
			set.Bosses = append(set.Bosses, boss)
		}
	}
	sort.Slice(set.Levels, func(i, j int) bool {
		if set.Levels[i].Level.Order != set.Levels[j].Level.Order {
			return set.Levels[i].Level.Order < set.Levels[j].Level.Order
		}
		return set.Levels[i].Level.ID < set.Levels[j].Level.ID
	})
	sort.Slice(set.Bosses, func(i, j int) bool { return set.Bosses[i].ID < set.Bosses[j].ID })

	return set, nil
}

func legacyBossDocument(name string) bool {
	switch name {
	case "church.json", "hospital.json", "institute.json", "ministry.json":
		return true
	default:
		return false
	}
}

func readLevelDocument(ctx context.Context, filesystem fs.FS, name string, target any) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = ctx.Err(); err != nil {
		return err
	}
	file, err := filesystem.Open(name)
	if err != nil {
		return Error.Wrap(fmt.Errorf("open %s: %w", name, err))
	}
	data, readErr := io.ReadAll(io.LimitReader(file, maxDocumentBytes+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		return Error.Wrap(fmt.Errorf("read %s: %w", name, errors.Join(readErr, closeErr)))
	}
	if len(data) > maxDocumentBytes || !utf8.Valid(data) {
		return ErrInvalid.New("%s: invalid UTF-8 or oversized document", name)
	}
	if err = checkSurrogates(data); err != nil {
		return ErrInvalid.Wrap(fmt.Errorf("%s: %w", name, err))
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err = checkLevelValue(decoder, reflect.TypeOf(target).Elem(), "$", 0); err != nil {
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

// checkLevelValue extends the authored-schema walk to optional pointers, fixed
// arrays and inherited structs whose JSON field names are their Go names.
// It is measured by readLevelDocument, not once per JSON token.
func checkLevelValue(decoder *json.Decoder, schema reflect.Type, location string, depth int) error {
	const maxJSONDepth = 64
	if depth > maxJSONDepth {
		return fmt.Errorf("%s: nesting too deep", location)
	}
	for schema.Kind() == reflect.Pointer {
		schema = schema.Elem()
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token == nil {
		return fmt.Errorf("%s: null is not authored content", location)
	}
	delimiter, structured := token.(json.Delim)
	if !structured {
		if schema.Kind() == reflect.Struct || schema.Kind() == reflect.Slice || schema.Kind() == reflect.Array {
			return fmt.Errorf("%s: expected structured value", location)
		}
		return nil // The typed decoder checks scalar types and integer bounds.
	}
	switch delimiter {
	case '{':
		if schema.Kind() != reflect.Struct {
			return fmt.Errorf("%s: unexpected object", location)
		}
		fields := make(map[string]reflect.StructField, schema.NumField())
		for i := 0; i < schema.NumField(); i++ {
			field := schema.Field(i)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name == "" {
				name = field.Name
			}
			fields[name] = field
		}
		seen := make(map[string]bool, len(fields))
		for decoder.More() {
			keyToken, keyErr := decoder.Token()
			if keyErr != nil {
				return keyErr
			}
			key, ok := keyToken.(string)
			if !ok {
				return fmt.Errorf("%s: expected field name", location)
			}
			field, exists := fields[key]
			if !exists || seen[key] {
				return fmt.Errorf("%s: unknown or duplicate field %q", location, key)
			}
			seen[key] = true
			if err := checkLevelValue(decoder, field.Type, location+"."+key, depth+1); err != nil {
				return err
			}
		}
		// Walk declaration order for reproducible missing-field diagnostics.
		for i := 0; i < schema.NumField(); i++ {
			field := schema.Field(i)
			tag := field.Tag.Get("json")
			name := strings.Split(tag, ",")[0]
			if name == "" {
				name = field.Name
			}
			if !strings.Contains(tag, ",omitempty") && !seen[name] {
				return fmt.Errorf("%s: missing field %s", location, name)
			}
		}
	case '[':
		if schema.Kind() != reflect.Slice && schema.Kind() != reflect.Array {
			return fmt.Errorf("%s: unexpected array", location)
		}
		count := 0
		for decoder.More() {
			if err := checkLevelValue(decoder, schema.Elem(), location, depth+1); err != nil {
				return err
			}
			count++
		}
		if schema.Kind() == reflect.Array && count != schema.Len() {
			return fmt.Errorf("%s: expected %d elements, got %d", location, schema.Len(), count)
		}
	default:
		return fmt.Errorf("%s: unexpected delimiter", location)
	}
	_, err = decoder.Token()
	return err
}
