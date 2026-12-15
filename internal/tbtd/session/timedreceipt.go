// Copyright (C) 2026 crawter
// All rights reserved.

package session

import (
	"context"
	"strconv"
	"strings"

	"too-broke-to-die/internal/tbtd/content"
)

// timedReceiptText resolves measurement fields from acknowledged equipment proof
// only. The authored receipt supplies the result and the limits of its claim;
// neither pending trials nor document observations can supply a measurement.
func (service *Service) timedReceiptText(ctx context.Context, id content.PresentationID, source string) (_ string, err error) {
	defer mon.Task()(&ctx)(&err)

	if !strings.Contains(source, "{") {
		return source, nil
	}
	set, err := service.manifest.LevelData(ctx)
	if err != nil {
		return "", err
	}
	for _, document := range set.Levels {
		for _, task := range document.Tasks {
			if task.Timed == nil || task.ReceiptText != id {
				continue
			}
			for _, receipt := range service.committed.Data(ctx).Receipts {
				if receipt.Certification.Deed != task.ID {
					continue
				}
				return service.levels.text.Render(ctx, string(id), map[string]string{
					"measured_ticks":  strconv.Itoa(receipt.Certification.MeasuredTicks),
					"stamped_ticks":   strconv.Itoa(task.Timed.StampedTicks),
					"tolerance_ticks": strconv.Itoa(task.Timed.ToleranceTicks),
				})
			}
		}
	}
	return source, nil
}
