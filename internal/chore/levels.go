package chore

import (
	"errors"
	"fmt"

	chModel "donetick.com/core/internal/chore/model"
)

// ChoreLevelsReq carries a task's periodic task levels in a create or edit
// request (docs/plans/periodic-task-levels.md). Both null turns levels off.
type ChoreLevelsReq struct {
	AcceptableAfterDays   *int `json:"acceptableAfterDays"`
	UnacceptableAfterDays *int `json:"unacceptableAfterDays"`
}

// applyChoreLevels sets the levels on a chore being saved. req nil means the
// client didn't send levels: keep old's, if any. Levels that no longer fit the
// repeat type (e.g. it was changed by a client that doesn't know levels) are
// dropped. A task with levels always repeats from its completion date.
func applyChoreLevels(chore *chModel.Chore, req *ChoreLevelsReq, old *chModel.Chore) {
	chore.AcceptableAfterDays, chore.UnacceptableAfterDays = nil, nil
	switch {
	case req != nil:
		chore.AcceptableAfterDays, chore.UnacceptableAfterDays = req.AcceptableAfterDays, req.UnacceptableAfterDays
	case old != nil:
		chore.AcceptableAfterDays, chore.UnacceptableAfterDays = old.AcceptableAfterDays, old.UnacceptableAfterDays
	}
	if !chore.HasLevels() {
		chore.AcceptableAfterDays, chore.UnacceptableAfterDays = nil, nil
		return
	}
	var unit *string
	if chore.FrequencyMetadataV2 != nil {
		unit = chore.FrequencyMetadataV2.Unit
	}
	if !chModel.ValidLevels(chore.FrequencyType, chore.Frequency, unit, *chore.AcceptableAfterDays, *chore.UnacceptableAfterDays) {
		chore.AcceptableAfterDays, chore.UnacceptableAfterDays = nil, nil
		return
	}
	chore.IsRolling = true
}

// validateLevelsReq rejects levels on an ineligible repeat type and thresholds
// out of order (interval < acceptable < unacceptable, in days). Absent levels
// and both thresholds null are valid; one without the other is not.
func validateLevelsReq(req *ChoreReq) error {
	if req.Levels == nil {
		return nil
	}
	x, y := req.Levels.AcceptableAfterDays, req.Levels.UnacceptableAfterDays
	if x == nil && y == nil {
		return nil
	}
	if x == nil || y == nil {
		return errors.New("levels need both acceptableAfterDays and unacceptableAfterDays")
	}
	var unit *string
	if req.FrequencyMetadata != nil {
		unit = req.FrequencyMetadata.Unit
	}
	if !chModel.LevelsEligible(req.FrequencyType, unit) {
		return errors.New("levels are only available for daily, weekly, monthly, yearly and every-N-days/weeks/months/years tasks")
	}
	frequency := 0
	if req.Frequency != nil {
		frequency = *req.Frequency
	}
	if !chModel.ValidLevels(req.FrequencyType, frequency, unit, *x, *y) {
		return fmt.Errorf("levels must satisfy %d < acceptableAfterDays < unacceptableAfterDays",
			chModel.LevelsMaxIntervalDays(req.FrequencyType, frequency, unit))
	}
	return nil
}
