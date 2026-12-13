# ai-pace

CodexBar CLI の有効なサービスを1枠1行で表示します。Go と codexbar が必要です。

    go build -o ai-pace .
    ./ai-pace
    ./ai-pace -cached
    ./ai-pace -refresh
    ./ai-pace -width 16 -plain

█ が消費量、┃ が期間の経過率です。赤は経過率を超過、緑はその範囲内。右端はリセットまでの時間です。期間やリセット時刻が不明な枠では線を省略します。

Copilot の追加課金は手入力です。例えば当月の累計が40ドルで月予算が80ドルの場合、次のように設定し、後から予算だけ変更できます。

    ai-pace -spent 40 -budget 80
    ai-pace -budget 100

GitHub 上の設定は変更しません。月初の UTC 0時に消費額を未入力に戻し、予算を引き継ぎます。予算ゼロでは割合を表示しません。月間枠と同じ UTC 暦月で線を計算します。

~/.config/ai-pace/ に手入力値と表示用データを保存します。通常は5分後に再取得します。-cached は前回値を即時表示し、線は実行時刻で再計算します。-refresh は強制更新、-input FILE は codexbar usage --json のファイルを読みます。生のJSONには個人情報が含まれるため共有しないでください。
