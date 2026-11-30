package kanban

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

func itemVisibleToUser(st ItemACLState, user *User) bool {
	return CanView(st, user)
}

func (r MySQLRepository) UserCanResolvePRURL(ctx context.Context, user *User, prURL string) (bool, error) {
	u := strings.TrimSpace(prURL)
	out, err := r.UserCanResolvePRURLs(ctx, user, []string{u})
	if err != nil {
		return false, err
	}
	return out[u], nil
}

func (r MySQLRepository) UserCanResolvePRURLs(ctx context.Context, user *User, urls []string) (map[string]bool, error) {
	out := make(map[string]bool)
	if user == nil || user.Disabled {
		return out, nil
	}
	unique := make([]string, 0, len(urls))
	seen := make(map[string]struct{}, len(urls))
	for _, raw := range urls {
		u := strings.TrimSpace(raw)
		if u == "" || !validPRURL(u) {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		unique = append(unique, u)
		out[u] = false
	}
	if len(unique) == 0 {
		return out, nil
	}
	if len(unique) > maxPRTitleBatch {
		return nil, fmt.Errorf("pr title access batch exceeds %d URLs", maxPRTitleBatch)
	}

	urlToIDs, err := r.prURLLinkedItemIDs(ctx, unique)
	if err != nil {
		return nil, err
	}
	idSet := make(map[int64]struct{})
	for _, ids := range urlToIDs {
		for _, id := range ids {
			idSet[id] = struct{}{}
		}
	}
	if len(idSet) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	itemsByID := make(map[int64]Item, len(ids))
	acls := make(map[int64]ItemACL, len(ids))
	for start := 0; start < len(ids); start += relatedPeerBatchSize {
		end := start + relatedPeerBatchSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		chunkItems, err := r.listItemACLByIDs(ctx, chunk)
		if err != nil {
			return nil, err
		}
		for id, it := range chunkItems {
			itemsByID[id] = it
		}
		chunkACL, err := r.ListACLEntriesForItems(ctx, chunk)
		if err != nil {
			return nil, err
		}
		for id, acl := range chunkACL {
			acls[id] = acl
		}
	}

	for u, linked := range urlToIDs {
		for _, id := range linked {
			it, ok := itemsByID[id]
			if !ok {
				continue
			}
			st := aclStateFromItem(it)
			if acl, ok := acls[id]; ok {
				st.ViewUserIDs = acl.ViewUserIDs
				st.EditUserIDs = acl.EditUserIDs
			}
			if itemVisibleToUser(st, user) {
				out[u] = true
				break
			}
		}
	}
	return out, nil
}

func (r MySQLRepository) prURLLinkedItemIDs(ctx context.Context, urls []string) (map[string][]int64, error) {
	placeholders := make([]string, len(urls))
	argsLinks := make([]any, len(urls))
	argsHist := make([]any, len(urls))
	for i, u := range urls {
		placeholders[i] = "?"
		argsLinks[i] = u
		argsHist[i] = u
	}
	inList := strings.Join(placeholders, ",")
	q := `
SELECT u, item_id FROM (
  SELECT l.pr_url AS u, l.item_id AS item_id
  FROM item_pr_links l
  INNER JOIN items i ON i.id = l.item_id AND i.deleted_at IS NULL
  WHERE l.pr_url IN (` + inList + `)
  UNION ALL
  SELECT h.evidence_url AS u, h.item_id AS item_id
  FROM item_history h
  INNER JOIN items i ON i.id = h.item_id AND i.deleted_at IS NULL
  WHERE h.evidence_url IN (` + inList + `)
) t`
	args := append(argsLinks, argsHist...)
	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]int64)
	seenPair := make(map[string]map[int64]struct{})
	for rows.Next() {
		var u string
		var id int64
		if err := rows.Scan(&u, &id); err != nil {
			return nil, err
		}
		if seenPair[u] == nil {
			seenPair[u] = make(map[int64]struct{})
		}
		if _, ok := seenPair[u][id]; ok {
			continue
		}
		seenPair[u][id] = struct{}{}
		out[u] = append(out[u], id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
