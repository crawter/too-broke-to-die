// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"testing"
)

func TestTitleInspectsSavedMetadataBeforeContinue(t *testing.T) {
	service, store := sessionFixture(t)
	_, snapshot := preparedCertification(t)

	initial := frame(t, service, FrameInput{})

	if initial.State != StateTitle || !initial.TitleLoading || store.last().Kind != InspectActive || initial.Progress.Campaign != "" {
		t.Fatal("title did not inspect without publishing")
	}
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Campaign: testID, Status: StorageSucceeded, Revision: 7, RevisionKnown: true, PayloadDigest: oldDigest, Snapshot: snapshot})
	view := frame(t, service, FrameInput{})
	if view.State != StateTitle || view.TitleLoading || view.TitleUnavailable || view.Progress.Campaign != testID || view.Progress.Anchor == "" || view.Progress.Credits != 1 || service.world != nil || len(store.requests) != 1 {
		t.Fatal("title inspection restored a world, wrote progress or lost metadata")
	}
}

func TestEmptyTitleHasNoUnavailableSaveInformation(t *testing.T) {
	service, store := sessionFixture(t)
	frame(t, service, FrameInput{})
	store.reply(ProgressResultData{ID: store.last().ID, Status: StorageEmpty})

	view := frame(t, service, FrameInput{})

	if view.State != StateTitle || !view.TitleEmpty || view.TitleLoading || view.TitleUnavailable || view.Progress.Campaign != "" || view.Save != SaveNone || view.Error != "" {
		t.Fatalf("empty title: %+v", view)
	}
}

func TestContinueOnEmptyProfileReturnsToTitle(t *testing.T) {
	service, store := sessionFixture(t)
	choose(t, service, "continue", "")
	store.reply(ProgressResultData{ID: store.last().ID, Status: StorageEmpty})

	view := frame(t, service, FrameInput{})

	if view.State != StateTitle || !view.TitleEmpty || view.TitleLoading || view.TitleUnavailable || view.Progress.Campaign != "" || view.Save != SaveNone || view.Error != "" {
		t.Fatalf("empty continue: %+v", view)
	}
}

func TestUnavailableTitleKeepsRecoveryExplicit(t *testing.T) {
	service, store := sessionFixture(t)
	frame(t, service, FrameInput{})
	request := store.last()
	store.reply(ProgressResultData{ID: request.ID, Status: StorageCorrupt})

	view := frame(t, service, FrameInput{})

	if !view.TitleUnavailable || view.TitleLoading || view.Progress.Campaign != "" || view.Progress.Credits != 0 {
		t.Fatal("unavailable title invented progress")
	}
	view = choose(t, service, "continue", "")
	if view.State != StateRestoring || store.last().Kind != LoadActive {
		t.Fatal("inspection prevented explicit recovery")
	}
}
