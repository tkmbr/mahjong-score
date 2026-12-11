# Mahjong Score

麻雀の半荘結果を表形式で入力・集計する、小さなWebアプリです。

## 技術構成

- Go 1.26.11
- SQLite
- HTML / CSS / Vanilla JavaScript
- Docker Compose

フロントエンドにビルド工程はなく、静的ファイルはGoの実行ファイルに埋め込みます。

開発環境、Tailscaleでの通信経路、データの保存先を図で確認できます。[Mahjong Score v2 構成図](docs/architecture.md)

## WSLで開発する

1. WSL 2のLinux側（`~/dev` など）にリポジトリを置きます。以下のコマンドはすべてWSLのシェルで、リポジトリのルートから実行します。
2. WSL内に [Go 1.26.11](https://go.dev/dl/) を入れます。コンテナで確認するときは、WSLからDocker EngineとComposeプラグインを使えることを `docker compose version` と `docker compose ps` で確認します。
3. テストを実行してから、開発サーバーを起動します。

```bash
go test ./...
go run ./cmd/server
```

ブラウザで <http://localhost:8080> を開きます。開発用DBは `data/mahjong-score-schema3.db` に作成されます。Go、HTML、CSS、JavaScriptを編集したらサーバーを再起動します。

### 配布用コンテナをローカルで確認する

```bash
docker compose up --build -d
```

先に開発サーバーを停止して8080番を空けます。ブラウザで <http://localhost:8080> を開くか、WSLから `curl --fail http://127.0.0.1:8080/api/health` で確認します。`docker compose down` で停止しても、`mahjong-score-local` プロジェクトのSQLiteボリュームは次回の確認にも使えます。

### 日付・タイムゾーン

- Goにタイムゾーンデータを組み込みます。サーバーログの既定は日本時間です。
- 画面の記録時刻と対局日の初期値は、端末の設定に関係なく日本時間です。
- バックアップに含まれる記録日時はオフセットを含めて解釈します。半荘の記録日時はUTCで保存し、実際の時刻順に表示します。

## WindowsのTailscaleで共有する

参加者に渡す資料は[スマホで対局に参加する](docs/participants.md)です。参加者はTailscaleに接続し、ブラウザでローカル版と同じ対局データを開きます。Windowsファイアウォールにアプリ用の受信規則を追加する必要はありません。

### 初回の準備

1. ホストのWindowsにTailscaleをインストールし、自分のアカウントで接続します。移行前のCaddyを手動で起動している場合は、そのウィンドウで `Ctrl+C` を押して旧経路を終了します。
2. ホストが参加しているTailscaleネットワーク（tailnet）のアクセスルールを確認します。対局には参加者からホストのTCP 8443への接続が必要です。他の端末やサービスへの接続にも、このtailnetのルールが適用されます。[アクセス制御](https://tailscale.com/kb/1018/acls)
3. WindowsのPowerShellで `tailscale serve status` を実行し、このアプリに使うHTTPSの8443番が空いていることを確認します。

### 参加者を招待する

ホストと同じtailnetの管理画面で **Users → Invite external users** を開きます。招待を送れるのはOwner、Admin、IT adminです。[Usersを開く](https://login.tailscale.com/admin/users)

- **メールで送る場合** — 参加者のメールアドレスを入力し、ロールに **Member** を選んで **Invite** を押します。複数人のアドレスをまとめて入力できます。
- **LINEなどで送る場合** — **Copy invite link** タブで **Member → Generate & copy invite link** を選び、本人に個別に送ります。リンクは1回限りなので、1人につき1本発行します。未使用の招待は30日で失効します。[Tailscale公式の招待手順](https://tailscale.com/docs/features/sharing/how-to/invite-any-user)

招待と一緒に[参加者向けガイド](docs/participants.md)を渡します。対局時には、次の起動手順で表示される麻雀スコアのURLも参加者に送ります。

### 対局時の起動と停止

1. WSLのリポジトリで `docker compose up -d` を実行します。コード変更を取り込んだときは `docker compose up --build -d` を使います。
2. **WindowsのPowerShell** でリポジトリのフォルダーを開き、次を実行します。スクリプトはアプリの応答を確かめてから、Tailscale内にHTTPSの入口を作ります。

   ```powershell
   .\scripts\serve.ps1
   ```

   直接実行する場合は `tailscale serve --https=8443 http://127.0.0.1:8080` です。初回にHTTPSの有効化を求められたら、表示された設定リンクを開きます。[Tailscale Serve](https://tailscale.com/docs/reference/tailscale-cli/serve)
3. 出力にある **`https://…ts.net:8443`** を末尾のポート番号まで参加者に伝えます。参加者のスマホでURLを開き、テスト用の半荘を保存し、別の端末で同じ対局日の履歴に約5秒で反映されることを確認します。接続できる参加者は記録の編集・削除もできます。
4. 共有中はPCを起動したままにします。共有の終了はPowerShellで `Ctrl+C`、アプリの停止はWSLで `docker compose down` です。次回も同じSQLiteボリュームを使います。

## v2のDBとバックアップ

- v2は新規DBで始めます。現行のスキーマは `3` です。新しいファイル名で起動するため、以前のDBファイルはそのまま残ります。Composeのボリューム名にはプロジェクト名と `mahjong-data-v2` が入ります。
- JSON出力は一つの読み取りトランザクションで形式番号 `3` のバックアップを作ります。インポートは形式2・3に対応します。形式2の名前は同じ対局日内でのみ同一人物とみなし、別の日や登録済みの同名プレイヤーとは自動統合しません。同じJSONを複数回取り込むと、記録もその回数分追加されます。
- 起動中のComposeからSQLiteのスナップショットを取れます。保存先には公開ホストと別のストレージを指定し、常時運用では同じコマンドを定期実行します。通常は保存先だけを指定します。`docker compose -p` で別名を付けて起動した場合は、そのプロジェクト名を第2引数に指定します。

  ```bash
  bash scripts/backup.sh /path/to/backup-storage
  ```

  常時稼働するホストで毎日4時に取る `crontab` の例です。絶対パスとプロジェクト名を実環境に合わせます。

  ```cron
  0 4 * * * /usr/bin/bash /path/to/mahjong-score/scripts/backup.sh /path/to/backup-storage
  ```

  復元を確認するには、スナップショットのコピーを開発側で開きます。

  ```bash
  snapshot=/path/to/backup-storage/mahjong-score-YYYYMMDDTHHMMSSZ-XXXXXX.db
  mkdir -p data
  cp -- "$snapshot" data/restore-test.db
  ADDR=127.0.0.1:8081 DATABASE_PATH=data/restore-test.db go run ./cmd/server
  ```

  <http://localhost:8081> で記録を確認できます。

## 機能

- 対局日の作成
- 対局日の編集・削除
- 3人または4人の名前とスコアの入力
- 半荘結果の一覧表示
- 半荘結果の編集・削除
- 全データのJSONエクスポート
- JSONバックアップのインポート（既存データへ追加）
- SQLiteへの永続化

スコアは1000点単位の整数で入力します。たとえば40,000点は`40`です。
ウマ・オカなどのルール計算は行わず、入力値をそのまま保存します。
入力したスコアの合計は`0`にします。

## 保存・削除が遅いとき

1. ブラウザの開発者ツールのNetworkで、保存・削除（`POST` / `PUT` / `DELETE`）と、その後の一覧取得（`GET`）の所要時間を個別に見ます。
2. 対応するGoログの `duration=` と比べます。Go側も遅い場合は、処理やSQLiteの待ち時間を調べます。同じデータでローカル接続とTailscale経由のURLを比べ、Tailscale経由のURLでだけ遅ければ経路やプロキシを調べます。
3. 通信が完了した後に画面の反映が遅ければ、ブラウザの描画時間を調べます。

## 今後の開発候補

- 名前・スコア・インポート件数に実用的な上限を設ける
- Content Security Policyなどのセキュリティヘッダーを追加する
