package kanban

import (
	"context"
	"fmt"
	"time"
)

// The sample a trial starts with. Days count from the day it starts. It names no real person, service or URL.

const trialProjectName = "お試し: レシピ共有アプリ"

var trialLabels = []LabelInput{
	{Name: "機能", Color: "#3b82f6"},
	{Name: "不具合", Color: "#ef4444"},
	{Name: "デザイン", Color: "#a855f7"},
	{Name: "調査", Color: "#f59e0b"},
}

type trialItem struct {
	column      string
	title       string
	description string
	labels      []string
	dueInDays   *int
	favorite    bool
	mine        bool // assigned to the person who tries the app
	inSprint    bool
	comments    []string
}

func inDays(n int) *int { return &n }

var trialItems = []trialItem{
	{
		column: todoColumnName, title: "はじめに: このボードの使い方", favorite: true, mine: true,
		description: `## ようこそ

これは、架空の「レシピ共有アプリ」を作るチームのボードです。あなた専用なので、自由に変えてください。

## 試せること

- [ ] このアイテムを、ドラッグして「Doing」へ動かす
- [ ] 新しいアイテムを追加する
- [ ] ラベルや期限を付ける
- [ ] 「スプリント」の画面で、今の進み具合を見る
- [ ] 「AIに聞く」で、このプロジェクトについて質問する（3回まで）

## 知っておいてほしいこと

- データは、始めてから24時間で消えます。
- ファイルの添付と、ほかの人の招待は使えません。
- 「繰り返し」と毎週のスプリントは設定できますが、お試しの間は自動で作られません。`,
	},
	{
		column: todoColumnName, title: "材料名でレシピを検索できるようにする", labels: []string{"機能"}, dueInDays: inDays(5), inSprint: true,
		description: `## 背景

冷蔵庫にある材料から、作れる料理を探したいという声が多い。

## やること

- [ ] 材料名の入力欄を置く
- [ ] 複数の材料をすべて含むレシピを出す
- [ ] 見つからないときの文を出す

## 完了の条件

- ひらがなと漢字の違いがあっても見つかる`,
	},
	{
		column: todoColumnName, title: "人数を変えると分量が計算し直されるようにする", labels: []string{"機能"},
		description: `## やること

- [ ] 人数を1から10まで選べるようにする
- [ ] 分量を掛け算して出す
- [ ] 「少々」「適量」はそのまま残す`,
	},
	{
		column: todoColumnName, title: "写真が無いレシピの見た目を決める", labels: []string{"デザイン"},
		description: `## 考えること

- 灰色の四角のままだと、さびしく見える
- 料理の種類ごとに絵を変えるか、1つにそろえるか`,
	},
	{
		column: "Doing", title: "レシピの保存に時間がかかる原因を調べる", labels: []string{"調査", "不具合"}, dueInDays: inDays(1), mine: true, inSprint: true,
		description: `## 起きていること

写真を3枚以上付けると、保存に10秒ほどかかる。

## 調べること

- [x] 写真の大きさと時間の関係を測る
- [ ] 送る前に小さくした場合の時間を測る
- [ ] 直し方を2つ以上比べる`,
		comments: []string{
			"写真1枚で約3秒でした。枚数に比例して延びています。",
			"送る前に小さくすると、3枚でも2秒ほどに収まりそうです。",
		},
	},
	{
		column: "Doing", title: "お気に入りの一覧画面を作る", labels: []string{"機能"}, dueInDays: inDays(3), inSprint: true,
		description: `## やること

- [x] 一覧の並び順を決める
- [ ] 一覧を表示する
- [ ] 一覧から外せるようにする`,
	},
	{
		column: "Review", title: "調理時間の入力欄を追加する", labels: []string{"機能"}, inSprint: true,
		description: `## 変えたこと

- 分の単位で入力できるようにした
- 空のときは、レシピに時間を出さない

## 確かめてほしいこと

- [ ] 0や負の数を入れたときの文`,
		comments: []string{"表示の文を「約30分」の形にそろえました。確認をお願いします。"},
	},
	{
		column: "Review", title: "作り方の文字を大きくする", labels: []string{"デザイン"},
		description: `## 理由

調理中は、画面から離れて読むことが多いため。

- 本文を16から20に変えた
- 手順の番号を太字にした`,
	},
	{
		column: doneColumnName, title: "レシピの下書きを保存できるようにする", labels: []string{"機能"}, inSprint: true, favorite: true,
		description: `## できるようになったこと

- 書きかけのレシピを、公開せずに残せる
- 下書きの一覧から、続きを書ける`,
	},
	{
		column: doneColumnName, title: "同じ材料が2回表示される不具合を直す", labels: []string{"不具合"}, inSprint: true,
		description: `## 原因

材料を編集したとき、前の行を消さずに足していた。

## 直したこと

- 保存の前に、前の行を消す
- 同じことが起きないように、テストを足した`,
	},
	{
		column: doneColumnName, title: "トップ画面の構成を決める", labels: []string{"デザイン"},
		description: `## 決めたこと

- 上から、検索、今週の人気、新しいレシピの順に置く
- 広告の場所は、今は作らない`,
	},
	{
		column: closeColumnName, title: "動画の投稿に対応する", labels: []string{"機能", "調査"},
		description: `## やらないことにした理由

- 保存の費用が、今の見込みの5倍になる
- 写真だけで足りるという声が多い

必要になったら、もう一度考える。`,
	},
}

const (
	trialSprintName   = "スプリント1: 探しやすく、保存しやすく"
	trialSprintGoal   = "材料からレシピを探せて、写真を付けても待たずに保存できる。"
	trialSprintDays   = 14
	trialSprintBefore = 3 // it started this many days before the trial
)

// createTrialSample fills the account of user through the same methods as any other work, so the data
// follows the same rules and has its history.
func createTrialSample(ctx context.Context, repo Repository, user User, now time.Time) error {
	project, err := repo.CreateProject(withUser(ctx, user), trialProjectName)
	if err != nil {
		return fmt.Errorf("trial project: %w", err)
	}
	user.memberOf = someProjects([]int64{project.ID})
	ctx = withUser(ctx, user)
	labels := map[string]int64{}
	for _, in := range trialLabels {
		label, err := repo.CreateLabel(ctx, project.ID, in)
		if err != nil {
			return fmt.Errorf("trial label %s: %w", in.Name, err)
		}
		labels[in.Name] = label.ID
	}
	today := now.In(tokyo)
	var inSprint []int64
	for _, sample := range trialItems {
		id, err := createTrialItem(ctx, repo, user, project.ID, labels, sample, today)
		if err != nil {
			return fmt.Errorf("trial item %s: %w", sample.title, err)
		}
		if sample.inSprint {
			inSprint = append(inSprint, id)
		}
	}
	if err := createTrialSprint(ctx, repo, project.ID, inSprint, today); err != nil {
		return fmt.Errorf("trial sprint: %w", err)
	}
	if err := createTrialRule(ctx, repo, project.ID); err != nil {
		return fmt.Errorf("trial recurring rule: %w", err)
	}
	return nil
}

func createTrialItem(ctx context.Context, repo Repository, user User, projectID int64, labels map[string]int64, sample trialItem, today time.Time) (int64, error) {
	column, err := repo.GetColumnByName(ctx, projectID, sample.column)
	if err != nil {
		return 0, err
	}
	in := ItemInput{
		ColumnID: column.ID, ProjectID: &projectID, Title: sample.title, Description: sample.description,
		Favorite: sample.favorite, CreatedByUserID: &user.ID,
	}
	if sample.mine {
		in.Assignee = user.DisplayName
	}
	for _, name := range sample.labels {
		in.LabelIDs = append(in.LabelIDs, labels[name])
	}
	item, err := repo.CreateItem(ctx, in)
	if err != nil {
		return 0, err
	}
	if sample.dueInDays != nil {
		due := time.Date(today.Year(), today.Month(), today.Day()+*sample.dueInDays, 18, 0, 0, 0, tokyo).UTC()
		if _, err := repo.UpdateItem(ctx, item.ID, ItemPatch{DueAt: &due}); err != nil {
			return 0, err
		}
	}
	for _, body := range sample.comments {
		if _, err := repo.CreateComment(ctx, item.ID, user.DisplayName, body, user.ID); err != nil {
			return 0, err
		}
	}
	return item.ID, nil
}

func createTrialSprint(ctx context.Context, repo Repository, projectID int64, itemIDs []int64, today time.Time) error {
	start := today.AddDate(0, 0, -trialSprintBefore)
	sprint, err := repo.CreateSprint(ctx, SprintCreateInput{
		ProjectID: projectID, Name: trialSprintName, Goal: trialSprintGoal,
		StartDate: start.Format(time.DateOnly), EndDate: start.AddDate(0, 0, trialSprintDays-1).Format(time.DateOnly),
	})
	if err != nil {
		return err
	}
	if _, err := repo.ReplaceSprintItems(ctx, sprint.ID, itemIDs, nil); err != nil {
		return err
	}
	_, err = repo.ActivateSprint(ctx, sprint.ID)
	return err
}

// createTrialRule makes a rule that is off: a rule that is on would add items while nobody looks.
func createTrialRule(ctx context.Context, repo Repository, projectID int64) error {
	todo, err := repo.GetColumnByName(ctx, projectID, todoColumnName)
	if err != nil {
		return err
	}
	off := false
	_, err = repo.CreateRecurringRule(ctx, projectID, RecurringRuleInput{
		Name: "毎週のふりかえり", Title: "ふりかえりをする", Description: "- よかったこと\n- 困ったこと\n- 来週試すこと",
		Cron: "0 10 * * 5", Timezone: "Asia/Tokyo", ColumnID: todo.ID, Enabled: &off,
	})
	return err
}
