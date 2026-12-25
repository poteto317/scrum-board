package kanban

// hideWorkspaceUsage hides what the whole workspace used, except that nothing is left. Only admins see it.
func hideWorkspaceUsage(v AICreditsView) AICreditsView {
	exhausted := v.RemainingTokens != nil && *v.RemainingTokens == 0
	v.LimitTokens, v.RemainingTokens, v.UsedTokens, v.Unlimited = nil, nil, 0, !exhausted
	if exhausted {
		v.RemainingTokens = new(int64)
	}
	return v
}
