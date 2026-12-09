# Mahjong Score

麻雀の半荘結果を表形式で入力・集計する、小さなWebアプリです。

## 技術構成

- Go 1.26.11
- SQLite
- HTML / CSS / Vanilla JavaScript
- Docker Compose

フロントエンドにビルド工程はなく、静的ファイルはGoの実行ファイルに埋め込みます。

開発環境、公開試験の通信経路、データの保存先を図で確認できます。[Mahjong Score v2 構成図](docs/architecture.md)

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

## WSL上でCloudflare Access付きの公開試験をする

HTTPSの公開URLを用意し、画面と全APIをCloudflare Accessで保護します。許可した利用者は編集・削除・インポート・エクスポートまで行えます。公開試験は `mahjong-score-trial` プロジェクトの新規DBで始めます。

1. Cloudflareで管理する独自ドメインに `mahjong-trial.example.com` のような試験用ホスト名を決めます。[公開アプリの前提条件](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/self-hosted-public-app/)
2. Zero Trustで **One-time PIN** を有効にし、公開ホスト名全体を対象に **Self-hosted** のAccessアプリを作成します。Allowポリシーには試験参加者のメールアドレスを個別に登録します。[ワンタイムコードの設定](https://developers.cloudflare.com/cloudflare-one/integrations/identity-providers/one-time-pin/)
3. ダッシュボードでリモート管理のTunnelを作成します。公開ホスト名のサービスを `http://app:8080` に設定し、**Protect with Access** を有効にして手順2のアプリを選びます。HTTP Host Headerは既定のままにします。Tunnelのコネクタ用トークンを控えます。[Tunnelとトークン検証の設定](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/self-hosted-public-app/#3-validate-the-access-token)
4. WSLでトークンを権限600のファイルに保存し、Composeを起動します。トークンを入力しても画面には表示されません。

   ```bash
   install -d -m 700 .secrets
   read -rsp 'Cloudflare Tunnel token: ' tunnel_token
   printf '\n'
   (umask 077; printf '%s' "$tunnel_token" > .secrets/cloudflared-token)
   unset tunnel_token
   chmod 600 .secrets/cloudflared-token
   export TUNNEL_UID="$(id -u)" TUNNEL_GID="$(id -g)"
   docker compose -f compose.yaml -f compose.tunnel.yaml up --build -d
   docker compose -f compose.yaml -f compose.tunnel.yaml logs --tail=30 cloudflared
   ```

   `cloudflared` はトークンファイルの所有ユーザーのUID/GIDで実行します。Goと `cloudflared` はCompose内のネットワークで接続し、ホストにアプリのポートを公開しません。

5. 未ログインのブラウザで公開URLと `/api/sessions` を開き、どちらもAccessに誘導されることを確認します。許可済みアドレスでログインし、試験データの作成・削除まで確認します。
6. 試験を終えたら `docker compose -f compose.yaml -f compose.tunnel.yaml down` で停止します。コマンドは手順4でUID/GIDを設定したシェルで実行します。常時公開する場合は、同じ構成を常時稼働のLinuxホストに置けます。[WSLのサービス稼働仕様](https://learn.microsoft.com/en-us/windows/wsl/systemd/)

## v2のDBとバックアップ

- v2は新規DBで始めます。Goは初回にスキーマバージョン `2` を記録し、バージョンなしの既存DBにテーブルがある場合は起動時にエラーを出します。Composeのボリューム名にはプロジェクト名と `mahjong-data-v2` が入ります。
- JSONインポートは形式番号 `2` のバックアップを受け付けます。同じJSONを複数回取り込むと、記録もその回数分追加されます。
- 起動中のComposeからSQLiteのスナップショットを取れます。保存先には公開ホストと別のストレージを指定し、常時運用では同じコマンドを定期実行します。第2引数が対象のComposeプロジェクト名です。

  ```bash
  bash scripts/backup.sh /path/to/backup-storage mahjong-score-trial
  ```

  常時稼働するホストで毎日4時に取る `crontab` の例です。絶対パスとプロジェクト名を実環境に合わせます。

  ```cron
  0 4 * * * /usr/bin/bash /path/to/mahjong-score/scripts/backup.sh /path/to/backup-storage mahjong-score-v2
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
2. 対応するGoログの `duration=` と比べます。Go側も遅い場合は、処理やSQLiteの待ち時間を調べます。同じデータでローカル接続と公開URLを比べ、公開URLでだけ遅ければ経路やプロキシを調べます。
3. 通信が完了した後に画面の反映が遅ければ、ブラウザの描画時間を調べます。

## 今後の開発候補

- 名前・スコア・インポート件数に実用的な上限を設ける
- Content Security Policyなどのセキュリティヘッダーを追加する
