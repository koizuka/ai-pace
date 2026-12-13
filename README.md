# ai-pace

CodexBar CLI の有効なサービスを1枠1行で表示します。Go と codexbar が必要です。

    go build -o ai-pace .
    ./ai-pace
    ./ai-pace -cached
    ./ai-pace -refresh
    ./ai-pace -width 16 -plain

█ が消費量、┃ が期間の経過率です。赤は経過率を超過、緑はその範囲内。右端はリセットまでの時間です。期間やリセット時刻が不明な枠では線を省略します。

Copilot の旧リクエスト課金は gh api で取得した超過件数 × $0.04 で計算します。gh と CodexBar は同じ GitHub アカウントで使用してください。非公開仕様の copilot_internal/user が使えない場合、使用件数が一致しない場合、トークン課金の場合は手入力に戻ります。予算は -budget で設定します。自動取得値が手入力の消費額より優先されます。例えば当月の累計が40ドルで月予算が80ドルの場合、次のように設定し、後から予算だけ変更できます。

    ai-pace -spent 40 -budget 80
    ai-pace -budget 100

GitHub 上の設定は変更しません。月初の UTC 0時に消費額を未入力に戻し、予算を引き継ぎます。予算ゼロでは割合を表示しません。Extra の線は当月最初の有料明細の記録日時から翌月初までを示します。集計明細のため起点は概算です。明細を取得できない場合は線を省略し、消費額がゼロなら行を省略します。

~/.config/ai-pace/ に手入力値と表示用データを保存します。通常は5分後に再取得します。-cached は前回値を即時表示し、線は実行時刻で再計算します。-refresh は強制更新、-input FILE は codexbar usage --json のファイルを読みます。生のJSONには個人情報が含まれるため共有しないでください。

## 設定

初回に ~/.config/ai-pace/config.toml を作成します。旧 copilot.json は初回だけ読み込み、元のファイルを残します。次は設定例です。

```toml
[display]
width = 22
providers = []

[copilot]
monthly_budget_usd = 10
```

providers は空なら全件、例えば ["codex", "copilot"] なら指定したサービスだけ表示します。width は5〜80で、-width がその回だけ優先されます。-budget は設定ファイルを書き直すためコメントは残りません。manual.json は手入力した月別消費額、usage.json は自動取得した使用量と起点のキャッシュです。課金履歴の取得には gh の user スコープが必要です。

通常は保存後5分以内のキャッシュを即座に表示します。期限切れで前回値があれば更新を最大3秒待ち、間に合わない場合は前回値を表示して更新を裏で続けます。更新中の再実行は前回値を即座に返します。初回と -refresh は取得完了まで待ちます。-cached は通信しません。

見出しの fresh は今回取得、cache は保存値、updating は裏で更新中、refresh failed は更新失敗です。oldest は表示対象で最も古い取得日時からの経過時間です。
