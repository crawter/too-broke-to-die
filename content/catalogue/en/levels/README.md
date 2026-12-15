# English level text

English is the source and shipped language. There is no voiceover. Shared interface, gameplay, tutorial, caption and semantic-state documents live one directory above this one. Level authors place their text in `<level-id>.json` here; no placeholder player dialogue or evidence is supplied by the shared catalogue.

`content.LoadEnglish(ctx, filesystem)` takes a filesystem rooted at the repository layout. It reads `content/catalogue/en/*.json` first, then discovers `content/catalogue/en/levels/*.json`, in filename order within each group. Entries retain their order inside each document. It neither reads nor generates the asset manifest.

Each document has the same strict shape:

```json
{
  "schema_version": 1,
  "entries": [
    {"id": "TXT-VAULT-NAME", "text": "Vault", "ref": "vault"}
  ]
}
```

- Use uppercase presentation IDs accepted by the content prefix validator. Prefer the uppercased level identity in the key, for example `DLG-LANTERN-QUAY-WORKER-01` or `TXT-LANTERN-QUAY-RECEIPT`.
- The filename must name a registered level. Every entry in that file must have `ref` equal to that level ID. Missing later level data is not required to load its registered text.
- `speaker` is optional; when supplied it must be an uppercase `CHR-` ID. The scene's speaker, or its caption perceiver, must agree with the text binding. Dialogue, document cards, evidence cards and captions all use `TextEntry`; scene units supply their kind, ordering and evidence IDs.
- Shared entries may omit `ref`. A supplied shared reference must be a canonical level, task, boss, observation, checkpoint, evidence or ending ID. Old narrative references are not valid English references.
- IDs must be unique across all documents. Unknown or duplicate JSON fields, malformed Unicode, empty text, unsupported schemas and malformed substitutions fail loading.
- Named substitutions use `{field_name}` with lowercase ASCII letters and underscores. `Render` requires exactly those fields, with nonblank UTF-8 values containing no braces. It does not recursively substitute values. Retained interface templates have fixed field sets.

`Text.Entry(id)` returns a value copy and satisfies the independent level-loader lookup contract `Entry(string) (TextEntry, bool)`. `ForReference` returns source-ordered copies. Consumers validate their required keys explicitly:

- `ValidateSharedKeys(ctx)` requires the shared interface and every built-in objective, rejection and state key.
- `ValidateKeys(ctx, objectives, rejections, states)` requires every supplied typed key, including custom authored keys. Omit unpublished optional keys rather than supplying empty strings.
- `ValidateLevelKeys(ctx, levelSet)` checks every supplied level/boss text field and scene binding. Missing keys wrap `ErrMissingReference`; incorrect ownership or speaker bindings also fail. This is a locale check, not geometry, prerequisite or complete-campaign validation. The level loader independently validates through its `TextResolver` boundary.

The retained load-menu templates use `{level}`, `{anchor}` and `{count}`. Receipt summaries use `{service}`, `{evidence}` and `{count}`, without an institution field. Checkpoint death destinations use `{anchor}` and `{count}`, without a monetary field. Shared text has seven ordinary tickets, not an old receipt total; health still uses its unchanged 100-point maximum. Keys retaining internal resource names such as `TXT-HUD-FECES` present tally weights to the player.

Keep `TXT-REASON-REGEN-EVIDENCE` exactly **Save the proof before regenerating.** The loader rejects changed wording. Ready evidence, a pending save and a failed save must not be described as a saved receipt.

Level authors own the actual screenplay, receipt cards and ordered evidence. Captions of subjective knocks name Sol as perceiver, never an objective source. Do not add explanations of regeneration or ignition cause. Evidence remains readable without sound and is presented outside hazard timing by the scene/session system; a text file alone does not establish that behavior or human readability approval.

The isolated tests in `englishtext_test.go` use this filesystem layout without depending on other fixture packages. `localekeys_test.go` covers missing typed and authored keys and scene bindings. These tests do not depend on a current committed manifest. Russian content remains on its separate loading path until the assigned retirement step; it is not the English campaign's narrative.
