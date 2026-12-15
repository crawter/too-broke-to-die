# Lantern Quay route and qualification boundary

The authored route is `content/data/levels/lantern-quay.json`, with English text in `content/catalogue/en/levels/lantern-quay.json`.

## Authored route

- **Dock:** safe worker/crate placement, a thin strap marker from the crate toward Sol's collar, arm removal/replacement scenes, low one-way practice slats over a safe deck, and a retrieval/regeneration anchor. There are no enemies or hazards in the body tutorial. The strap has no image binding: it is a drawn line separate from the crate.
- **Freight:** an ordinary melee guard marks a strike on the approach. The clerk stands on the deck to the left of the terminal, outside its interaction range. The terminal, crate and marked receiving zone are in a protected work area. `t-freight-quay` uses SUP/delivery with TROLLEY, PAD and TERMINAL bindings. Acceptance and certification require terminal holds and exact save acknowledgments. The full-height toll bar and link require the committed receipt, not ready evidence or a pending save.
- **Exit:** Rook is a nonattacking placement on the upper landing. A paused inspection presents the receipt's old-clearance reference (`k01`) before its identification of Sol as witness (`k02`), followed by the clerk's unanswered question and Sol pocketing the paper. Reading and rereading are transient. The normal exit proposes `o-lantern-quay-evidence`, `cp-lantern-quay-exit` and `brass-stairs`/`stairs-start` together.

The practical goal is delivery of one crate. The guard is the readable risk; neither body work nor document inspection runs on a hazard timer. Documents, captions, speaker identities and evidence are runtime text, not sound-only clues or baked-in art.

## Reusable display-free harness

`internal/tbtd/levels` is importable test support. `NewHarness(ctx, testing.TB, fs.FS, *MemoryStore)` loads and validates the supplied repository-layout filesystem only. It constructs the real campaign and `session.NewWithLevels`; there is no simulated session, teleporter, direct world mutation or invented certification. `Frame`, `Step`, `Walk`, `Hold`, `Action`, `ReadScenes`, `Reply` and `Restart` drive public input and immutable publications. Missing entities and bounded route timeouts fail the calling test.

`MemoryStore` controls only the external progress boundary. Requests remain pending until explicitly released; denied and mismatched acknowledgments install nothing. Resolution and retries retain the original proposal. Restart copies installed progress only and clears session-local request IDs. This is not production disk-persistence qualification.

`RunLanternQuay(ctx, testing.TB, fs.FS)` is the reusable authored route for repository and packaged-content qualification. The ordinary `TestLanternQuayRoute` calls it without a display or manifest artifact. It covers the body channels, real jump/drop-through, ordinary telegraph/evade, Freight, exact screenplay text, private/failed/mismatched/retried saves, committed toll gate, ordered paused evidence, receipt-only restart, atomic normal exit, checkpoint restart inspection, and recorded evidence skipping/rereading. An independent restarted profile covers recording evidence without leaving the quay. Focused validation and safe-regeneration tests accompany the route.

## Qualification boundary

A display-free route does not establish human approval of the body rig, scale, interface or first gameplay screen. Native playback, muted/smallest-window readability, final media and dependent art require separate display-capable review. Scripted routes do not constitute a human playthrough or authorize mass art production.
