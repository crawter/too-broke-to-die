# The Last Receipt — architecture overview

A map of the playable game. The detailed contracts stay in [`docs/engine/`](engine/README.md),
[`docs/verification.md`](verification.md) and [`docs/release.md`](release.md).
The story, staging and image plan are in [`docs/the-last-receipt/`](the-last-receipt/).

## Packages

Go 1.26, raylib through `gen2brain/raylib-go` (cgo, GLFW), Linux x86-64.
About 41 800 lines of Go plus 51 400 lines of tests.

```mermaid
flowchart TD
    subgraph cmd["Commands"]
        tbtd["cmd/tbtd<br/>the game"]
        tbtdcontent["cmd/tbtdcontent<br/>generate / verify manifest"]
        tbtdpackage["cmd/tbtdpackage<br/>Linux archive"]
        tbtdqualify["cmd/tbtdqualify<br/>evidence runner"]
        tbtdaudio["cmd/tbtdaudio<br/>sound generator"]
    end
    subgraph desktop["internal/tbtd/desktop — native shell"]
        dloop["desktop<br/>frame loop, recovery"]
        input["input"]
        render["render<br/>directed world, HUD, menus"]
        daudio["audio<br/>director, mixer"]
        assets["assets<br/>textures, fonts, load groups"]
    end
    session["session<br/>frame state machine, scenes,<br/>commits, published view"]
    simulation["simulation<br/>level world, services, bosses"]
    campaign["campaign<br/>level progress ledger, snapshots"]
    persistence["persistence<br/>two-revision saves"]
    content["content<br/>levels, bosses, English text,<br/>asset bindings, manifest"]
    levels["levels<br/>scripted end-to-end routes (tests)"]
    packaging["packaging"]
    qualification["qualification"]
    audiogen["audiogen"]
    support["settings · platform · diagnostics"]

    tbtd --> dloop
    tbtd --> session
    tbtdcontent --> content
    tbtdpackage --> packaging
    tbtdqualify --> qualification
    tbtdaudio --> audiogen
    dloop --> input & render & daudio & assets & persistence
    dloop --> session
    render --> session & assets
    daudio --> session & assets
    input --> session
    session --> simulation & campaign
    simulation --> campaign
    persistence --> campaign & session
    levels --> session & campaign
    session & simulation & campaign & persistence & assets & packaging & qualification --> content
    content --> audiogen
    dloop & session --> support
```

| Package | Go lines (no tests) | Role |
| --- | ---: | --- |
| `simulation` | 8 981 | Fixed-tick level world: movement, limbs and regeneration, the four service families, hazards, authored Rook and interlock encounters. |
| `content` | 6 437 | Strict loaders and validation for levels, bosses, English catalogue, visual/audio/font registers, asset bindings and the generated manifest. |
| `desktop/render` | 4 916 | Directed level drawing from the published view with painted pictures, weather, markers, HUD, panels and menus. |
| `session` | 4 847 | Frame command → state machine; scenes, evidence, exits, boss acknowledgement; proposes snapshots and publishes only acknowledged progress. |
| `persistence` | 3 244 | Two independently validated revisions, atomic install, acknowledgement and compensation. |
| `desktop/audio` | 2 329 | Cue director from published state edges, mixer, captions. |
| `campaign` | 1 417 | Level-mode attempts, certification, boss victories, observations, checkpoints, sealed ending. |

## One frame and one save

The session never reports progress it has not had acknowledged: a receipt,
checkpoint or boss victory is proposed as a snapshot, written by a single
serialized writer, and only the exact acknowledgement publishes it.

```mermaid
sequenceDiagram
    participant D as desktop loop
    participant I as input
    participant S as session
    participant W as simulation / campaign
    participant P as persistence (ProgressStore)
    participant R as render + audio
    D->>I: sample keyboard, mouse, pad
    I->>S: HandleFrame(FrameCommand)
    S->>W: step fixed ticks
    W-->>S: transition (ticket certified, exit, boss at zero…)
    S->>P: Submit(proposed snapshot)
    Note over S: save = pending — no receipt shown,<br/>evidence limbs stay protected (RF-12)
    S-->>D: FrameView
    D->>R: draw view, derive cues and captions
    loop following frames
        S->>P: Poll(request)
    end
    P-->>S: acknowledged (or failed → actionable retry)
    S-->>R: receipt / checkpoint / victory published
```

## Campaign route

Ten levels, seven ordinary tickets, two encounters and one closing
certification (data in `content/data/levels`, `content/data/bosses`).

```mermaid
flowchart LR
    subgraph act1["Act I"]
        L1["L1 Lantern Quay<br/>Freight t-freight-quay<br/>K1 K2"] --> L2["L2 Brass Stairs<br/>Deposit t-deposit-stairs<br/>K3 K4"]
        L2 --> L3["L3 Tally Loft<br/>Witnessed Act t-witness-loft<br/>K5 K6"]
        L3 --> L4["L4 Pier Nine<br/>Passage t-passage-pier<br/>K7 K8"]
        L4 --> L5["L5 Counting House Gate<br/>boss b-rook → Passage t-passage-gate<br/>K9"]
    end
    subgraph act2["Act II"]
        L6["L6 Suture Annex<br/>no ticket<br/>K10 K11"] --> L7["L7 Drowned Pumps<br/>Freight t-freight-pumps<br/>K12 K13"]
        L7 --> L8["L8 Counting House Hall<br/>no ticket<br/>K14"]
        L8 --> L9["L9 Vault<br/>Witnessed Act t-witness-vault<br/>K15 K16 K17"]
        L9 --> L10["L10 Closing Seal<br/>boss b-interlock → t-closing-seal"]
    end
    L5 --> L6
    L10 --> END(["ending-dispute-registered<br/>campaign sealed"])
```

`b-rook` requires the four saved L1–L4 receipts; `b-interlock` requires all seven
ordinary receipts and `o-vault-documents`; `t-closing-seal` requires the committed
interlock victory and `o-vault-declaration`.

## Visual assets: from register to screen

```mermaid
flowchart LR
    V["content/catalogue/visuals.json<br/>level and interface bindings"] --> G
    ART["content/art<br/>painted PNGs and sidecars"] --> G
    G["tbtdcontent generate"] --> M["content/manifest.json<br/>(generated; verify never repairs it)"]
    M --> B["AssetBindings<br/>load group and key → picture ID"]
    B --> RN["directed world and interface"]
    RN --> TX["fitted actors and props,<br/>tiled terrain, cropped backdrops"]
```

The [picture schedule](the-last-receipt/asset-schedule.md) is the authored inventory.
Manifest generation checks PNGs against their sidecars, and runtime bindings reuse
those accepted pictures across levels and menus. Reference-only art has no runtime
load group or packaged export. The renderer composes limbs at the joints and
uses a single picture scale on both axes; the 2.25× world camera does not magnify
UI text. The game draws fog, light, rain, markers and labels over the pictures.

## How this merge was assembled

The 44 pull requests were stacked HexForge branches; PR #100's head contains every
other head, including the join merges that resolved sibling branches (merging the
PRs one by one onto `main` conflicts at #73). `main` received one merge of #100, so
GitHub closed all 44 as merged.

```mermaid
flowchart LR
    M0["main c3ecaea<br/>PDD r4, screenplay, direction,<br/>asset schedule, audio generator"] --> MERGE
    subgraph s1["4b723da4 — engine move to level data (#57–#71)"]
        A1["manifest schema 2, content model, English catalogue,<br/>level loader, campaign core, persistence v2, sim levels,<br/>boss engine, session levels, L1 Lantern Quay,<br/>retire the old campaign and catalogue"]
    end
    subgraph s2["df6aaf17 — levels and presentation (#72–#86)"]
        A2["L2–L10, campaign assembly, 59-asset inventory,<br/>directed renderer, desktop recovery, audio integration,<br/>Linux packaging, qualification runner"]
    end
    subgraph s3["11ec97cd — reconcile (#87–#100)"]
        A3["regrown mask, manifest staging, packaging provenance,<br/>content and level fixes, session/render reconcile,<br/>release-verify entrypoint"]
    end
    A1 --> A2 --> A3 --> MERGE["merge d1e3e49<br/>(PR #100 → main)"]
```

## Documents still describing the retired game

`docs/requirements.md`, `docs/phases.md` and `docs/production-dependencies.md` still
describe the retired predecessor game (Russian text, hospital/church/ministry/institute,
100 credits). The current authority is `docs/the-last-receipt-pdd-r4.md` with the
documents in `docs/the-last-receipt/` and `docs/engine/`.
