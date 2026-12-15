# Noto Sans distribution

The English UI uses the **unmodified static Noto Sans Regular and Bold TTFs**.
`OFL.txt` is the primary distribution's complete copyright and SIL Open Font
License 1.1 notice. Keep it with the font in every package. The fonts are not
sold on their own. No substitute or system font is a production deliverable.

Primary distribution: `notofonts/noto-fonts`, revision
`ffebf8c1ee449e544955a7e813c54f9b73848eac`.
The Noto usage page links this distribution and explains native-app bundling:
`https://notofonts.github.io/noto-docs/website/use/`.
The primary repository is pinned for reproducibility, not described as latest.

| Local file | Primary path | Upstream Git blob id | Bytes |
| --- | --- | --- | ---: |
| NotoSans-Regular.ttf | hinted/ttf/NotoSans/NotoSans-Regular.ttf | d55220958aa51eeeb85048d746eabe43d2cd9f14 | 569208 |
| NotoSans-Bold.ttf | hinted/ttf/NotoSans/NotoSans-Bold.ttf | 27131f8f479947ef1b6c1d0bc9ad5ab3d30bd831 | 575740 |
| OFL.txt | LICENSE | c82d72e422e2d08c5ab439b6bac7c2177ea0c565 | 4377 |

## Acquisition and read-only verification

```
go run ./cmd/tbtdaudio fonts
go run ./cmd/tbtdaudio verify-fonts
```

Only the explicit `fonts` production command makes HTTPS requests. It receives a
bounded HTTP client at the command boundary, downloads from the pinned primary
revision, checks size and Git blob identity before installing any download,
and writes a measured SHA-256 provenance file. It changes no catalogue or
manifest. `verify-fonts` is offline, read-only and fails on an absent, altered or
substitute file, missing notice, or inconsistent provenance. Neither the game
nor tests automatically download fonts. A failed download ships no substitute.

Run acquisition and commit its verified TTFs and generated provenance before
integration. `TestBundledNotoSans` verifies the checkout's bundle, including its
notice and provenance, before exercising the real raylib font decoder. Missing
files fail the test and the verification command; no system font or skipped
check stands in for bundled-font acceptance.
Human readability at the minimum window and actual rendered typography need
separate qualification; neither is established by integrity or decode checks.
