package kanban

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
)

// doubledTextFoldLimit is the fold cap used by the repair API.
const doubledTextFoldLimit = 8

// doubledTextPageSize is how many items one repository read returns.
const doubledTextPageSize = 200

func foldLimitWarning(itemID int64, field string) string {
	return fmt.Sprintf("item %s %s: fold limit reached", strconv.FormatInt(itemID, 10), field)
}

type doubledRepairEntry struct {
	ItemID int64  `json:"itemId"`
	Field  string `json:"field"`
}

type doubledRepairResponse struct {
	DryRun              bool                 `json:"dryRun"`
	Scanned             int                  `json:"scanned"`
	DescriptionRepaired int                  `json:"descriptionRepaired"`
	SolutionRepaired    int                  `json:"solutionRepaired"`
	ItemIDs             []int64              `json:"itemIds"`
	Repairs             []doubledRepairEntry `json:"repairs"`
	Warnings            []string             `json:"warnings"`
	FailedItemIDs       []int64              `json:"failedItemIds"`
}

func parseRepairDoubledDryRun(w http.ResponseWriter, r *http.Request) (dryRun bool, ok bool) {
	var body struct {
		DryRun json.RawMessage `json:"dryRun"`
	}
	if !decode(w, r, &body) {
		return false, false
	}
	if len(body.DryRun) == 0 {
		return false, true
	}
	if string(body.DryRun) == "null" {
		invalid(w, "dryRun は true または false で指定してください。")
		return false, false
	}
	if err := json.Unmarshal(body.DryRun, &dryRun); err != nil {
		invalid(w, "dryRun は true または false で指定してください。")
		return false, false
	}
	return dryRun, true
}

func (h handler) repairDoubledText(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	dryRun, ok := parseRepairDoubledDryRun(w, r)
	if !ok {
		return
	}

	resp, err := h.repairAllDoubled(r.Context(), dryRun)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, resp)
}

// repairAllDoubled walks the living items one page at a time, by id, so only one page of item text is held at
// once (the repair lists in the response still grow with the number of repairs).
// A page read that fails stops the run with an error, but the pages before it are already repaired (nothing is
// rolled back). The repair is a fixed point for text that folds completely, so running it again finishes the
// rest; text that hit the fold limit is folded further on the next run. The caller's 5xx carries no partial
// result, so the log records how much was written and failed (with the first ids of each).
func (h handler) repairAllDoubled(ctx context.Context, dryRun bool) (doubledRepairResponse, error) {
	resp := doubledRepairResponse{
		DryRun:        dryRun,
		ItemIDs:       []int64{},
		Repairs:       []doubledRepairEntry{},
		Warnings:      []string{},
		FailedItemIDs: []int64{},
	}
	var afterID int64
	for {
		items, err := h.repo.ListLivingItemsAfter(ctx, afterID, doubledTextPageSize)
		if err == nil {
			err = validateLivingPage(items, afterID)
		}
		if err != nil {
			if !dryRun {
				logStoppedRepair(repairedItemIDs(resp.Repairs), resp.FailedItemIDs, afterID, err)
			}
			return doubledRepairResponse{}, err
		}
		for _, it := range items {
			h.repairDoubledItem(ctx, it, dryRun, &resp)
		}
		resp.Scanned += len(items)
		if len(items) < doubledTextPageSize {
			break
		}
		afterID = items[len(items)-1].ID
	}
	resp.ItemIDs = repairedItemIDs(resp.Repairs)
	slices.Sort(resp.FailedItemIDs)
	return resp, nil
}

// doubledRepairPlan is what folding one item's text would change.
type doubledRepairPlan struct {
	patch       ItemPatch
	descChanged bool
	solChanged  bool
	warnings    []string
}

// planDoubledRepair folds one item's description and solution (nothing is written).
func planDoubledRepair(it Item) doubledRepairPlan {
	var plan doubledRepairPlan
	descOut, _, descHit := collapseExactDoubledText(it.Description, doubledTextFoldLimit)
	solOut, _, solHit := collapseExactDoubledText(it.Solution, doubledTextFoldLimit)
	if descHit {
		plan.warnings = append(plan.warnings, foldLimitWarning(it.ID, "description"))
	}
	if solHit {
		plan.warnings = append(plan.warnings, foldLimitWarning(it.ID, "solution"))
	}
	if plan.descChanged = descOut != it.Description; plan.descChanged {
		plan.patch.Description = &descOut
	}
	if plan.solChanged = solOut != it.Solution; plan.solChanged {
		plan.patch.Solution = &solOut
	}
	return plan
}

// repairDoubledItem applies planDoubledRepair to one item and writes the change (unless dryRun). It keeps only
// counts and ids in resp, never the item, so a page is not retained after it is handled.
func (h handler) repairDoubledItem(ctx context.Context, it Item, dryRun bool, resp *doubledRepairResponse) {
	plan := planDoubledRepair(it)
	resp.Warnings = append(resp.Warnings, plan.warnings...)
	if !plan.descChanged && !plan.solChanged {
		return
	}
	if !dryRun {
		if _, err := h.repo.UpdateItem(ctx, it.ID, plan.patch); err != nil {
			resp.FailedItemIDs = append(resp.FailedItemIDs, it.ID)
			return
		}
	}
	if plan.descChanged {
		resp.Repairs = append(resp.Repairs, doubledRepairEntry{ItemID: it.ID, Field: "description"})
		resp.DescriptionRepaired++
	}
	if plan.solChanged {
		resp.Repairs = append(resp.Repairs, doubledRepairEntry{ItemID: it.ID, Field: "solution"})
		resp.SolutionRepaired++
	}
}

// validateLivingPage rejects a page that breaks the read contract (ids above afterID, ascending). A repository that
// returned the same rows again would otherwise make the loop read, and write, forever.
func validateLivingPage(items []Item, afterID int64) error {
	prev := afterID
	for _, it := range items {
		if it.ID <= prev {
			return fmt.Errorf("list living items: id %d does not follow %d", it.ID, prev)
		}
		prev = it.ID
	}
	return nil
}

// repairedItemIDs lists the ids in repairs once each, ascending.
func repairedItemIDs(repairs []doubledRepairEntry) []int64 {
	ids := []int64{}
	seen := map[int64]struct{}{}
	for _, e := range repairs {
		if _, ok := seen[e.ItemID]; ok {
			continue
		}
		seen[e.ItemID] = struct{}{}
		ids = append(ids, e.ItemID)
	}
	slices.Sort(ids)
	return ids
}

// doubledLogIDLimit caps the ids in the log line of a stopped run.
const doubledLogIDLimit = 50

// logStoppedRepair records what a run wrote (applied) and failed to write before it stopped, since its response
// cannot carry it. Nothing is logged when there is nothing to record.
func logStoppedRepair(applied, failed []int64, afterID int64, cause error) {
	if len(applied) == 0 && len(failed) == 0 {
		return
	}
	failed = slices.Sorted(slices.Values(failed))
	slog.Error("repair-doubled-text: stopped after a failed page read",
		"applied", len(applied), "failed", len(failed),
		"appliedIds", applied[:min(len(applied), doubledLogIDLimit)],
		"failedIds", failed[:min(len(failed), doubledLogIDLimit)],
		"afterId", afterID, "error", cause)
}
