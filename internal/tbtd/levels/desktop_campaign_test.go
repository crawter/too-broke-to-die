// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/desktop/replay"
	"too-broke-to-die/internal/tbtd/session"
)

// TestDesktopCampaignReplay drives the real desktop entrypoint and the real
// profile writer. It replaces sampled input, not scenes, physics or saves.
func TestDesktopCampaignReplay(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("the desktop campaign replay requires a display; scripts/start.sh supplies Xvfb")
	}
	const replayBudget = 3 * time.Minute
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	install := t.TempDir()
	executable := filepath.Join(install, "tbtd")
	build := exec.CommandContext(t.Context(), "go", "build", "-tags", "campaign_replay", "-o", executable, "./cmd/tbtd")
	build.Dir = repo
	if output, buildErr := build.CombinedOutput(); buildErr != nil {
		t.Fatalf("build replay executable: %v\n%s", buildErr, output)
	}
	if err = os.CopyFS(filepath.Join(install, "content"), os.DirFS(filepath.Join(repo, "content"))); err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(install, "campaign.jsonl")
	writeDesktopReplay(t, repo, trace)
	stream, err := os.Open(trace)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := stream.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	profile := filepath.Join(install, "data")
	ctx, cancel := context.WithTimeout(t.Context(), replayBudget)
	defer cancel()
	game := exec.CommandContext(ctx, executable, "-windowed")
	game.Env = append(os.Environ(), "XDG_DATA_HOME="+profile)
	game.Stdin = stream

	output, err := game.CombinedOutput()
	if err != nil {
		t.Fatalf("desktop playthrough: %v (deadline: %v)\n%s", err, ctx.Err(), output)
	}

	checkDesktopPresentations(t, string(output))
	checkDesktopEnding(t, profile)
}

func writeDesktopReplay(t *testing.T, repo, path string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	buffer := bufio.NewWriter(file)
	encoder := json.NewEncoder(buffer)
	ctx := t.Context()
	files := os.DirFS(repo)
	definitions, _, err := content.LoadCompleteCampaign(ctx, files)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := campaign.New(ctx, definitions)
	if err != nil {
		t.Fatal(err)
	}
	store := NewMemoryStore(ctx)
	store.snapshot, err = owner.Checkpoint(ctx, campaign.Snapshot{}, "quay-start")
	if err != nil {
		t.Fatal(err)
	}
	store.digest = snapshotDigest(ctx, store.snapshot)
	route := NewHarness(ctx, t, files, store)
	route.Start(ctx)
	route.observe = func(input session.FrameInput, ack bool, view session.FrameViewData) {
		if encodeErr := encoder.Encode(replay.Frame{Input: input, Acknowledge: ack, Want: replay.StateOf(view)}); encodeErr != nil {
			t.Fatal(encodeErr)
		}
	}

	playCampaign(t, route)
	if err = buffer.Flush(); err != nil {
		t.Fatal(err)
	}

	if route.view.State != session.StateEnd || route.view.Progress.SealedEnding != "ending-dispute-registered" {
		t.Fatal("the recording did not reach the sealed ending")
	}
}

func checkDesktopPresentations(t *testing.T, output string) {
	t.Helper()
	var levels []string
	for line := range strings.SplitSeq(output, "\n") {
		_, frame, ok := strings.Cut(line, "event=campaign_replay_level ")
		if ok {
			levels = append(levels, frame)
		}
	}
	want := []string{
		"level=lantern-quay backdrop=bg-quay-back",
		"level=brass-stairs backdrop=bg-stairs-back",
		"level=tally-loft backdrop=bg-loft-back",
		"level=pier-nine backdrop=bg-pier-back",
		"level=counting-house-gate backdrop=bg-counting-house-gate-back",
		"level=suture-annex backdrop=bg-annex-ward-back",
		"level=drowned-pumps backdrop=bg-pumps-back",
		"level=counting-house-hall backdrop=bg-hall-back",
		"level=vault backdrop=bg-vault-back",
		"level=closing-seal backdrop=bg-closing-seal-back",
	}
	if !slices.Equal(levels, want) || !strings.Contains(output, "event=campaign_replay_complete") {
		t.Fatalf("desktop did not present the continuous pictured campaign: %v\n%s", levels, output)
	}
}

func checkDesktopEnding(t *testing.T, profile string) {
	t.Helper()
	slots, err := filepath.Glob(filepath.Join(profile, "hexforge", "the-last-receipt", "campaigns", "*", "progress.*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range slots {
		bytes, readErr := os.ReadFile(slot)
		if readErr != nil {
			t.Fatal(readErr)
		}
		var revision struct {
			Payload struct {
				State campaign.State `json:"state"`
			} `json:"payload"`
		}
		if err = json.Unmarshal(bytes, &revision); err != nil {
			t.Fatal(err)
		}
		state := revision.Payload.State
		if state.Completed && state.SealedEnding == "ending-dispute-registered" && len(state.Receipts) == 8 && len(state.Checkpoints) == 9 && len(state.Defeated) == 2 && slices.Contains(state.Defeated, content.BossRook) && slices.Contains(state.Defeated, content.BossInterlock) {
			return
		}
	}
	t.Fatal("the desktop profile lacks the completed campaign, receipts, victories and exits")
}
