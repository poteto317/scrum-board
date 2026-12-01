# #239 coverage — 実装プラン

## Tasks
### Task 1: security audit（フィルタ API は無い→limit 境界のみ。新フィルタ非ゴール）
- [ ] 401、空一覧、limit 省略 default、limit 不正 400、limit 過大 clamp、list fail
- [ ] memoryRepo list fail フック

### Task 2: roadmap-embed
- [ ] projectId 欠落・不正・404
- [ ] members anon 401 は既存確認のうえ未カバー時のみ
- [ ] GetProject / GetEmbedURL 非 NotFound fail

### Task 3: orphan purge（任意）
- [ ] nil/empty keys、empty key skip、Exists err、exists skip、delete（揃えて書く）

### Task 4: cover
- [ ] `listSecurityAudit` / `getRoadmapEmbed`（任意 `purgeOrphanAttachmentBlobs`）の % 前後を PR に記載
