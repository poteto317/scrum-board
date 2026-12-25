package kanban

func unlimitedFetches() (refund func(), ok bool) { return func() {}, true }
