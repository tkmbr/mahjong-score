# Mahjong Score

麻雀の半荘結果を表形式で入力・集計する、小さなWebアプリです。

## 技術構成

- Go 1.26.11
- SQLite
- HTML / CSS / Vanilla JavaScript
- Docker Compose

フロントエンドにビルド工程はなく、静的ファイルはGoの実行ファイルに埋め込みます。

開発環境、LAN共有の通信経路、データの保存先を図で確認できます。[Mahjong Score v2 構成図](docs/architecture.md)

## WSLで開発する

1. WSL 2のLinux側（`~/dev` など）にリポジトリを置きます。以下のコマンドはすべてWSLのシェルで、リポジトリのルートから実行します。
2. WSL内に [Go 1.26.11](https://go.dev/dl/) を入れます。コンテナで確認するときは、WSLからDocker EngineとComposeプラグインを使えることを `docker compose version` と `docker compose ps` で確認します。
3. テストを実行してから、開発サーバーを起動します。

```bash
go test ./...
go run ./cmd/server
```

ブラウザで <http://localhost:8080> を開きます。開発用DBは `data/mahjong-score-v2.db` に作成されます。Go、HTML、CSS、JavaScriptを編集したらサーバーを再起動します。

### 配布用コンテナをローカルで確認する

```bash
docker compose up --build -d
```

先に開発サーバーを停止して8080番を空けます。Composeはローカル用の `compose.override.yaml` を自動で読み込みます。ブラウザで <http://localhost:8080> を開くか、WSLから `curl --fail http://127.0.0.1:8080/api/health` で確認します。`docker compose down` で停止しても、`mahjong-score-local` プロジェクトのSQLiteボリュームは次回の確認にも使えます。

### 日付・タイムゾーン

- Goにタイムゾーンデータを組み込みます。サーバーログの既定は日本時間です。
- 画面の記録時刻と対局日の初期値は、端末の設定に関係なく日本時間です。
- バックアップに含まれる記録日時はオフセットを含めて解釈します。半荘の記録日時はUTCで保存し、実際の時刻順に表示します。

## WindowsのCaddyでLAN共有する

信頼できる自宅LANで、同じWi-Fiの参加者がブラウザから対局を記録できます。HTTPで接続し、接続できる端末はログインなしで閲覧・編集・削除できます。ローカル確認と同じ対局データを使います。

1. WSLで上記の `docker compose up --build -d` を実行します。Windowsのブラウザで <http://127.0.0.1:8080/api/health> を開き、アプリの応答を確認します。
2. Windowsに [Caddy](https://caddyserver.com/docs/install#windows) を用意します。PowerShellで `ipconfig` を実行し、利用するLANアダプターのIPv4アドレスを確認します。
3. Windowsのネットワークを信頼できるプライベートネットワークに設定し、管理者PowerShellで次の受信ルールを一度だけ追加します。ルーター側のポート転送は不要です。

   ```powershell
   New-NetFirewallRule -DisplayName "Mahjong Score LAN" -Direction Inbound -Action Allow -Protocol TCP -LocalPort 8081 -Profile Private -RemoteAddress LocalSubnet
   ```

4. 通常のPowerShellで、リポジトリの [Caddyfile](Caddyfile) があるフォルダー（WSLのリポジトリはエクスプローラーの「Linux」から開けます）へ移動します。次のIPを手順2の値に置き換えて起動します。

   ```powershell
   $env:MAHJONG_LAN_IP = "192.168.1.20"
   caddy run --config Caddyfile
   ```

5. PCを起動したまま、同じWi-Fiのスマホで `http://192.168.1.20:8081`（上と同じIP）を開きます。半荘を入力し、ページを再読み込みして記録を確認します。
6. LAN共有を終えるにはCaddyのPowerShellで `Ctrl+C` を押します。アプリも停止する場合はWSLで `docker compose down` を実行します。

## v2のDBとバックアップ

- v2は新規DBで始めます。Goは初回にスキーマバージョン `2` を記録し、バージョンなしの既存DBにテーブルがある場合は起動時にエラーを出します。Composeのボリューム名にはプロジェクト名と `mahjong-data-v2` が入ります。
- JSONインポートは形式番号 `2` のバックアップを受け付けます。同じJSONを複数回取り込むと、記録もその回数分追加されます。
- 起動中のComposeからSQLiteのスナップショットを取れます。保存先には公開ホストと別のストレージを指定し、常時運用では同じコマンドを定期実行します。第2引数が対象のComposeプロジェクト名です。

  ```bash
  bash scripts/backup.sh /path/to/backup-storage mahjong-score-local
  ```

  常時稼働するホストで毎日4時に取る `crontab` の例です。絶対パスとプロジェクト名を実環境に合わせます。

  ```cron
  0 4 * * * /usr/bin/bash /path/to/mahjong-score/scripts/backup.sh /path/to/backup-storage mahjong-score-local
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
2. 対応するGoログの `duration=` と比べます。Go側も遅い場合は、処理やSQLiteの待ち時間を調べます。同じデータでローカル接続とLAN経由のURLを比べ、LAN経由のURLでだけ遅ければ経路やプロキシを調べます。
3. 通信が完了した後に画面の反映が遅ければ、ブラウザの描画時間を調べます。

## 今後の開発候補

- 名前・スコア・インポート件数に実用的な上限を設ける
- Content Security Policyなどのセキュリティヘッダーを追加する
