package kanban

// projectChatModelCallBudget returns how many model calls a chat accepted with usage u may make,
// given an estimate of one call's tokens. It is between 1 and maxProjectChatModelCalls: an
// accepted chat is always answered once, even when less than one call is left.
//
// The estimate is a lower bound (see projectChatCallEstimate), so the budget may still let the
// chat use somewhat more than what is left. It only computes; it has no side effects.
func projectChatModelCallBudget(u AIUsage, perCallTokens int64) int {
	if u.LimitTokens == nil {
		return maxProjectChatModelCalls
	}
	remaining := *u.LimitTokens - u.UsedTokens()
	if perCallTokens <= 0 || remaining < perCallTokens {
		return 1
	}
	if calls := remaining / perCallTokens; calls < maxProjectChatModelCalls {
		return int(calls)
	}
	return maxProjectChatModelCalls
}

// projectChatCallEstimate is a lower bound of one model call's tokens: the estimated input plus
// the most output one call may produce. It does not count images, tool definitions or what later
// calls add (the model's answers and the tool results).
func projectChatCallEstimate(system string, turns []ChatTurn, maxOutputTokens int64) int64 {
	in, _ := EstimateAIUsageTokens(AIChatEstimateInput(system, turns))
	return in + maxOutputTokens
}
