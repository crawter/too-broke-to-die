// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"reflect"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

func TestRookAuthoredRetreatResumesActiveSweep(t *testing.T) {
	ctx := t.Context()
	fixture := newGateFixture(t)
	route := fixture.route(t, fixture.before)
	route.Start(ctx)
	route.ReadScenes(ctx)
	route.Action(ctx, session.RecordObservation, string(content.ObservationCountingHouseGate))
	route.Reply(ctx, SaveExactly)
	route.Walk(ctx, 700)
	route.Action(ctx, session.EnterLevelSection, "gate-arena")
	route.ReadScenes(ctx)
	// The encounter starts outside the recovery area and keeps running while
	// Sol walks back to the authored retreat link, away from the sweep.
	route.Walk(ctx, 300)
	route.Walk(ctx, 80)
	gateUntil(t, route, func(view session.FrameViewData) bool { return !view.Boss.Protected })
	// Recovery lasts 216 ticks, followed by the 144-tick hook warning.
	route.Wait(ctx, 216)
	route.Wait(ctx, 144)
	before := route.view.Boss
	progress, requests := route.store.Snapshot().Data(ctx), route.store.Requests()
	generation := route.view.World.Generation
	if !before.Protected || before.Health != 120 || before.Phase != 1 {
		t.Fatal("authored route did not reach the active first-phase sweep")
	}

	route.Action(ctx, session.EnterLevelSection, "gate-offer")
	route.Walk(ctx, 700)
	returned := route.Action(ctx, session.EnterLevelSection, "gate-arena")

	if !reflect.DeepEqual(returned.Boss, before) || returned.World.Generation <= generation || !reflect.DeepEqual(progress, route.store.Snapshot().Data(ctx)) || route.store.Requests() != requests {
		t.Fatal("authored retreat reset the encounter or changed committed progress")
	}

	route.Wait(ctx, 35)

	if !route.view.Boss.Protected {
		t.Fatal("return exposed Rook before the active sweep ended")
	}

	route.Wait(ctx, 1)

	if route.view.Boss.Protected || route.view.Boss.Health != 120 || route.view.Boss.Phase != 1 {
		t.Fatal("return restarted the warning instead of resuming the retained room's sweep")
	}
}
