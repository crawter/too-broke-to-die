// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"fmt"
	"slices"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/simulation"
)

// levelRereadControls publishes only replay choices that cannot replace pending prose.
func (service *Service) levelRereadControls(ctx context.Context, data *FrameViewData) (err error) {
	defer mon.Task()(&ctx)(&err)

	if service.pending != nil || service.confirmation != "" || service.levels.current != nil || len(service.levels.queue) != 0 || (data.State != StateActive && data.State != StatePause && data.State != StateEnd) || service.world.PlayerStatus().Dead {
		return nil
	}
	set, err := service.manifest.LevelData(ctx)
	if err != nil {
		return err
	}
	for _, document := range set.Levels {
		for _, observation := range document.Observations {
			if !service.observationRecorded(ctx, observation.ID) {
				continue
			}
			entry, exists := service.levels.text.Entry(string(observation.Title))
			if !exists {
				return fmt.Errorf("%w: observation title %s", content.ErrMissingReference, observation.Title)
			}
			data.Menu = append(data.Menu, MenuItem{ID: observation.Title, Label: entry.Text, Action: RereadObservation, Target: string(observation.ID)})
		}
	}
	return nil
}

// levelControls publishes contextual choices without performing their transitions.
// The world rechecks physical eligibility when the player selects a choice.
func (service *Service) levelControls(ctx context.Context, data *FrameViewData, document content.LevelDocument, view simulation.LevelView) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = service.levelRereadControls(ctx, data); err != nil {
		return err
	}
	if service.pending != nil || service.confirmation != "" || service.committed.Data(ctx).SealedEnding != "" || view.Exit.Exited || (data.State != StateActive && data.State != StatePause) {
		return nil
	}
	add := func(id content.PresentationID, action MenuAction, target string) error {
		entry, exists := service.levels.text.Entry(string(id))
		if !exists {
			return fmt.Errorf("%w: action text %s", content.ErrMissingReference, id)
		}
		data.Menu = append(data.Menu, MenuItem{ID: id, Label: entry.Text, Action: action, Target: target})
		return nil
	}
	status := service.world.PlayerStatus()
	if status.Dead {
		return nil
	}
	for _, observation := range document.Observations {
		if observation.Section != view.Section || service.observationRecorded(ctx, observation.ID) {
			continue
		}
		inspected := true
		for _, scene := range observation.Scenes {
			if !service.levels.inspected[scene] {
				inspected = false
				break
			}
		}
		if !inspected {
			continue
		}
		met, checkErr := service.campaign.RequirementsMet(ctx, service.committed, observation.Prerequisites)
		if checkErr != nil {
			return checkErr
		}
		if met {
			if err = add(observation.Title, RecordObservation, string(observation.ID)); err != nil {
				return err
			}
		}
	}
	if service.committed.Data(ctx).Active == "" && len(view.Evidence) == 0 && status.Action == simulation.FreeAction {
		_, state := service.world.Snapshot(ctx).Data(ctx)
		body := state.Player.Bounds
		for _, link := range document.Level.Links {
			region := link.Region
			if link.From != view.Section || body.X >= region.X+region.Width || region.X >= body.X+body.Width || body.Y >= region.Y+region.Height || region.Y >= body.Y+body.Height {
				continue
			}
			met, checkErr := service.campaign.RequirementsMet(ctx, service.committed, link.Prerequisites)
			if checkErr != nil {
				return checkErr
			}
			if !met {
				continue
			}
			for _, section := range document.Level.Sections {
				if section.ID == link.To {
					if err = add(section.Name, EnterLevelSection, string(link.To)); err != nil {
						return err
					}
				}
			}
		}
	}
	limbs := service.world.LimbView(ctx)
	for _, recovery := range view.Recovery {
		if !recovery.Available || status.Action != simulation.FreeAction {
			continue
		}
		if !recovery.Protected && len(limbs.Objects) > 0 && slices.Contains(recovery.Methods, content.RecoveryRetrieve) {
			if err = add("TXT-CTRL-INTERACT", RecoverLimbs, string(recovery.Anchor)); err != nil {
				return err
			}
		}
		if service.committed.Data(ctx).Active != "" && slices.Contains(recovery.Methods, content.RecoveryReset) {
			if err = add("TXT-LED-RESET", RecoveryReset, string(recovery.Anchor)); err != nil {
				return err
			}
		}
	}
	if data.State != StatePause {
		return nil
	}
	interaction := service.world.InteractionView(ctx)
	for _, task := range document.Tasks {
		if task.Section != view.Section || task.Kind == content.TaskClosing {
			continue
		}
		var held bool
		for _, binding := range task.Bindings {
			if binding.Role == content.RoleTerminal {
				held = slices.ContainsFunc(interaction.Events, func(event simulation.InteractionEvent) bool {
					return event.Kind == "completed" && event.Target == string(binding.Object)
				})
			}
		}
		if !held {
			continue
		}
		ticket, ticketErr := service.world.ServiceTicket(ctx, service.campaign, service.manifest, service.committed, task.ID)
		if ticketErr != nil {
			return ticketErr
		}
		switch ticket.Service.Status {
		case simulation.ServiceAvailable:
			if err = add(task.Title, "accept_request", string(task.ID)); err != nil {
				return err
			}
		case simulation.ServiceEvidenceReady:
			if err = add(task.Title, CertifyRequest, string(task.ID)); err != nil {
				return err
			}
			fallthrough
		case simulation.ServiceActive, simulation.ServiceFailed:
			if err = add(task.Title, "reset_request", string(task.ID)); err != nil {
				return err
			}
			if err = add(task.Title, "abandon_request", string(task.ID)); err != nil {
				return err
			}
		case simulation.ServiceBlocked, simulation.ServiceCertified, simulation.ServicePending:
		}
	}
	return nil
}
