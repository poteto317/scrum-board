package kanban

// projectChatImageHistoryTurns is how many past user turns keep image blocks for the model.
const projectChatImageHistoryTurns = 1

// stripOlderUserImages clears Images on all but the last keepCount user turns (from the end).
func stripOlderUserImages(turns []ChatTurn, keepCount int) {
	if keepCount < 0 {
		keepCount = 0
	}
	kept := 0
	for i := len(turns) - 1; i >= 0; i-- {
		if turns[i].Role != AIRoleUser || len(turns[i].Images) == 0 {
			continue
		}
		kept++
		if kept > keepCount {
			turns[i].Images = nil
		}
	}
}
