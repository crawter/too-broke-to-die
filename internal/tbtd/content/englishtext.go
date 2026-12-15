// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"
)

var _ json.Unmarshaler = (*englishTextDocument)(nil)

const englishDirectory = "content/catalogue/en"

// englishTextDocument preserves speaker presence at the English decoding
// boundary. The strict document reader checks the textDocument schema before
// calling UnmarshalJSON; omitted speakers and explicitly empty ones differ.
type englishTextDocument textDocument

// UnmarshalJSON decodes the shared text schema and rejects empty authored speakers.
func (document *englishTextDocument) UnmarshalJSON(data []byte) error {
	var decoded textDocument
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var presence struct {
		Entries []struct {
			Speaker *string `json:"speaker"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(data, &presence); err != nil {
		return err
	}
	for index, entry := range presence.Entries {
		if entry.Speaker != nil && *entry.Speaker == "" {
			return ErrInvalid.New("entry %d: speaker must be omitted or an uppercase CHR- identity", index)
		}
	}
	*document = englishTextDocument(decoded)

	return nil
}

// Text is an immutable English catalogue. Level authors own dialogue and evidence;
// shared entries contain interface text, controls and semantic presentation keys.
// Its zero value is an empty catalogue whose lookups fail normally.
type Text struct {
	entries map[string]TextEntry
	ordered []TextEntry
}

// LoadEnglish strictly decodes shared documents in filename order, followed by
// discovered level documents in filename order. Entry order within each file is
// preserved. The filesystem root is the repository layout, not the locale folder.
// Coverage of a consumer's required keys is checked separately by ValidateKeys,
// ValidateLevelKeys or ValidateSharedKeys, allowing isolated fixture catalogues.
func LoadEnglish(ctx context.Context, filesystem fs.FS) (_ *Text, err error) {
	defer mon.Task()(&ctx)(&err)

	if filesystem == nil {
		return nil, ErrInvalid.New("missing English text filesystem")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	shared, err := EnglishCatalogueFiles(ctx, filesystem)
	if err != nil {
		return nil, err
	}
	if len(shared) == 0 {
		return nil, ErrInvalid.New("missing shared English catalogue")
	}
	var levels []string
	var global []string
	for _, name := range shared {
		if path.Dir(name) == englishDirectory+"/levels" {
			levels = append(levels, name)
		} else {
			global = append(global, name)
		}
	}
	shared = global
	if len(shared) == 0 {
		return nil, ErrInvalid.New("missing shared English catalogue")
	}

	catalogue := &Text{entries: make(map[string]TextEntry)}
	references := englishReferences(ctx)
	for _, name := range append(shared, levels...) {
		var level string
		if path.Dir(name) == englishDirectory+"/levels" {
			level = strings.TrimSuffix(path.Base(name), ".json")
			if !registeredEnglishLevel(ctx, level) {
				return nil, ErrInvalid.Wrap(fmt.Errorf("%s: unknown level: %w", name, ErrMissingReference))
			}
		}
		var document englishTextDocument
		if err = readCampaignDocument(ctx, filesystem, name, &document); err != nil {
			return nil, err
		}
		if document.SchemaVersion != 1 || len(document.Entries) == 0 {
			return nil, ErrInvalid.New("%s: invalid schema or empty catalogue", name)
		}
		for _, entry := range document.Entries {
			if err = validateEnglishEntry(ctx, entry, level, references); err != nil {
				return nil, ErrInvalid.Wrap(fmt.Errorf("%s: %s: %w", name, entry.ID, err))
			}
			if _, exists := catalogue.entries[entry.ID]; exists {
				return nil, ErrInvalid.New("%s: duplicate text identity %s", name, entry.ID)
			}
			catalogue.entries[entry.ID] = entry
			catalogue.ordered = append(catalogue.ordered, entry)
		}
	}

	return catalogue, nil
}

// Entry returns a value copy and keeps the text-resolver method contract.
func (catalogue *Text) Entry(id string) (TextEntry, bool) {
	entry, ok := catalogue.entries[id]
	return entry, ok
}

// ForReference returns source-ordered entries in independently owned storage.
func (catalogue *Text) ForReference(ctx context.Context, reference string) []TextEntry {
	defer mon.Task()(&ctx)(nil)

	var result []TextEntry
	for _, entry := range catalogue.ordered {
		if entry.Reference == reference {
			result = append(result, entry)
		}
	}

	return result
}

// Render substitutes complete forms, rejecting missing, extra, empty, invalid
// UTF-8 or unresolved values. Substitutions never recursively interpret braces.
func (catalogue *Text) Render(ctx context.Context, id string, values map[string]string) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	entry, ok := catalogue.Entry(id)
	if !ok {
		return "", ErrInvalid.Wrap(fmt.Errorf("text %s: %w", id, ErrMissingReference))
	}
	fields, err := textFields(entry.Text)
	if err != nil {
		return "", ErrInvalid.Wrap(err)
	}
	if len(values) != len(fields) {
		return "", ErrInvalid.New("%s: incorrect field set", id)
	}
	result := entry.Text
	for _, field := range fields {
		value, exists := values[field]
		if !exists || !allText(value) || !utf8.ValidString(value) || strings.ContainsAny(value, "{}") {
			return "", ErrInvalid.New("%s: missing or unresolved field %s", id, field)
		}
		result = strings.ReplaceAll(result, "{"+field+"}", value)
	}

	return result, nil
}

func validateEnglishEntry(ctx context.Context, entry TextEntry, level string, references map[string]bool) (err error) {
	defer mon.Task()(&ctx)(&err)

	if !validPresentationID(entry.ID) || !allText(entry.Text) || !utf8.ValidString(entry.Text) {
		return ErrInvalid.New("invalid English text entry")
	}
	if entry.Speaker != "" && !validID(entry.Speaker, "CHR") {
		return ErrInvalid.New("invalid speaker %q", entry.Speaker)
	}
	if level != "" && entry.Reference != level {
		return fmt.Errorf("reference %q must equal filename level %s: %w", entry.Reference, level, ErrMissingReference)
	}
	if entry.Reference != "" && !references[entry.Reference] {
		return fmt.Errorf("unknown reference %q: %w", entry.Reference, ErrMissingReference)
	}
	fields, err := textFields(entry.Text)
	if err != nil {
		return ErrInvalid.Wrap(err)
	}
	if expected, fixed := englishTemplateFields(entry.ID); fixed && strings.Join(fields, " ") != expected {
		return ErrInvalid.New("incorrect named fields: got %v, want %s", fields, expected)
	}
	if entry.ID == string(RejectionRegenEvidence) && entry.Text != "Save the proof before regenerating." {
		return ErrInvalid.New("%s: prescribed wording changed", entry.ID)
	}

	return nil
}

func registeredEnglishLevel(ctx context.Context, id string) bool {
	defer mon.Task()(&ctx)(nil)

	for _, level := range CanonicalRegistry(ctx).Levels {
		if string(level.ID) == id {
			return true
		}
	}

	return false
}

func englishReferences(ctx context.Context) map[string]bool {
	defer mon.Task()(&ctx)(nil)

	registry := CanonicalRegistry(ctx)
	result := map[string]bool{string(registry.Ending): true}
	for _, level := range registry.Levels {
		result[string(level.ID)] = true
		if level.Checkpoint != "" {
			result[string(level.Checkpoint)] = true
		}
	}
	for _, task := range registry.Tasks {
		result[string(task.ID)] = true
	}
	for _, boss := range registry.Bosses {
		result[string(boss.ID)] = true
	}
	for _, observation := range registry.Observations {
		result[string(observation.ID)] = true
		for _, evidence := range observation.Evidence {
			result[string(evidence)] = true
		}
	}

	return result
}

// englishTemplateFields returns sorted field names for retained caller contracts.
// Level-authored templates otherwise use the textFields grammar without a fixed
// vocabulary; the caller must supply exactly the fields the authored text uses.
func englishTemplateFields(id string) (string, bool) {
	switch id {
	case "TXT-MENU-NEW-WARN", "TXT-HUD-HEALTH", "TXT-HUD-FECES", "TXT-HUD-CREDIT", "TXT-HUD-PHASE":
		return "count", true
	case "TXT-MENU-SKIP":
		return "scene", true
	case "TXT-MENU-LOAD", "TXT-REC-LOAD":
		return "anchor count level", true
	case "TXT-HUD-PROTECTED", "TXT-HUD-BLOCKED", "TXT-EVD-FAILED", "TXT-GATE-MISSING":
		return "reason", true
	case "TXT-HUD-OBJECTIVE":
		return "action service", true
	case "TXT-LED-RECEIPT":
		return "count evidence service", true
	case "TXT-RECEIPT-DETAIL":
		return "count service", true
	case "TXT-CONSEQUENCE-DETAIL":
		return "consequence service", true
	case "TXT-SAVE-DETAIL":
		return "count event", true
	case "TXT-SAVE-DISCARD":
		return "event", true
	case "TXT-DEATH-DESTINATION":
		return "anchor count", true
	case "TXT-REC-OLDER":
		return "anchor count difference", true
	case "TXT-CHECKPOINT":
		return "anchor", true
	case "CAP-DIRECTION":
		return "direction sound", true
	case "TUT-MOV":
		return "down jump move", true
	case "TUT-INT", "TUT-CRD", "TUT-LIM-PLATE":
		return "interact", true
	case "TUT-LED":
		return "ledger", true
	case "TUT-CBT":
		return "evade melee", true
	case "TUT-LIM":
		return "interact regenerate remove select", true
	case "TUT-UTL":
		return "aim interact throw", true
	case "TUT-FEC":
		return "aim interact select throw", true
	}
	for _, required := range strings.Fields(englishRequiredKeys) {
		if id == required {
			return "", true
		}
	}

	return "", false
}
