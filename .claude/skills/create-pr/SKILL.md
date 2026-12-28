---
name: create-pr
description: Runs the same Go prechecks as CI (gofmt/mod verify/vet/test/build), commits the working changes on a fresh branch with an auto-generated message, pushes, and opens a pull request against main. Use when the user is ready to ship the current uncommitted work as a PR.
allowed-tools: Bash(git add:*), Bash(git status:*), Bash(git diff:*), Bash(git branch:*), Bash(git log:*), Bash(git commit:*), Bash(git checkout:*), Bash(git push:*), Bash(git fetch:*), Bash(git rebase:*), Bash(git merge-base:*), Bash(git rev-parse:*), Bash(gh pr create:*), Bash(gofmt:*), Bash(go mod verify), Bash(go vet:*), Bash(go test:*), Bash(go build:*), Bash(GOOS=windows go vet:*)
---

## Context

- Current git status: !`git status`
- Current git diff (staged and unstaged changes): !`git diff HEAD`
- Current branch: !`git branch --show-current`
- Recent commits: !`git log --oneline -10`

## Your Task

以下の作業を自動で実行してください（ユーザーの確認なしで進めてください）:

1. **プリチェック**（CI と同じ内容）:
   - `gofmt -l .`（出力があれば `gofmt -w` で整形）
   - `go mod verify` `go vet ./...` `go test -race ./...` `go build ./...`
   - `GOOS=windows go vet ./...`（Windows 固有コードのコンパイル確認。テストは CI で実行される）
   - 機能追加・仕様変更があるのに `README.md` が更新されていない場合は、ユーザーに確認する

2. **ブランチ作成とコミット**:
   - main にいる場合は、変更内容に基づいたブランチ名で新しいブランチを作成
   - `git status --porcelain` で対象を確認し、パスを明示して `git add <path>...`（`git add .` や `git add -A` は使わない）
   - `.env`、鍵、認証情報、`*.local.json` などが含まれていたら、列挙して警告し中断
   - 変更内容と目的を表すコミットメッセージ（英語）でコミット

3. **最新 main への追従**:
   - `git fetch origin main` の後、`git merge-base --is-ancestor origin/main HEAD` で確認
   - 含んでいなければ `git rebase origin/main` し、手順 1 を再実行
   - push 済みブランチで rebase が必要な場合や、コンフリクトした場合（`git rebase --abort` する）は、状態を報告して中断

4. **PR 作成**:
   - ブランチを push し、main に対する PR を作成（変更の概要とテスト結果を記載）
   - PR URL を報告

**重要**: エラーが発生した場合のみユーザーに報告して中断し、成功時は次のステップに自動進行してください。
