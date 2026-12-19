# 一覧フィルタのステータス名の折り返し修正

1. frontend/scripts/check-dialog-modal-open-css.mjs の ruleDeclares で list-filter-bar.css のチェックボックス幅・縮小防止・長い名前の幅制限と折り返しを検査。npm run test:css-contract の失敗を確認する。
2. frontend/src/app/list-filter-bar.css の .list-filter-status input で幅をauto、flexをnone、余白を0にする。親ラベルを縮小せず最大幅を100%とし、span の長い語は欄内で折り返す（L-1614）。既存のfieldsetの折り返しを維持する。
3. frontend で npm test -- --watch=false、npm run build。Chromiumでボードとバックログを幅1280、375、320pxで表示。受付が1行か、チェック欄は操作できるか、長い名前で欄が横にはみ出さないか確認する。
