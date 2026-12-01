# Mahjong Score

麻雀の半荘結果を表形式で入力・集計する、小さなWebアプリです。

## 技術構成

- Go 1.26.11
- SQLite
- HTML / CSS / Vanilla JavaScript
- Docker Compose

フロントエンドにビルド工程はなく、静的ファイルはGoの実行ファイルに埋め込みます。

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
docker compose -f compose.yaml -f compose.local.yaml up --build -d
curl --fail http://127.0.0.1:8080/api/health
docker compose -f compose.yaml -f compose.local.yaml down
```

先に開発サーバーを停止して8080番を空けます。ローカル用Composeはホストの `127.0.0.1` にだけポートを公開し、`mahjong-score-local` プロジェクトのSQLiteボリュームを使います。

### 日付・タイムゾーン

- Composeとイメージは `TZ=Asia/Tokyo` を設定し、Goにタイムゾーンデータを組み込みます。サーバーログは日本時間です。
- 画面の記録時刻と対局日の初期値は、端末の設定に関係なく日本時間です。
- 新規記録・インポート時の記録日時とバックアップ出力日時はUTCを使用します。既存日時はオフセットを含めて解釈し、実際の時刻順に表示します。

## WSL上でCloudflare Access付きの公開試験をする

TailscaleアプリなしでアクセスできるHTTPS URLを用意し、画面と全APIをCloudflare Accessで保護します。許可した利用者は編集・削除・インポート・エクスポートまで行えます。公開試験は `mahjong-score-trial` プロジェクトの新規DBで始めます。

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
- JSONインポートは既存の形式番号1と2に対応します。v1で記録したデータを引き継ぐ場合は、旧アプリからJSONをエクスポートしてv2へ取り込めます。v2で同じJSONを複数回取り込むと、記録もその回数分追加されます。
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

## Tailscale経由で共有する

インターネットへ直接公開せず、招待したTailscaleユーザーだけに共有する場合の手順です。
閲覧者にもTailscaleアカウントとTailscaleクライアントが必要です。

### 1. Tailscale Serveを開始する

上記のローカル用Composeでアプリを `localhost:8080` に起動し、そのポートに到達できるTailscaleノード上で次を実行します。

```bash
tailscale serve --bg 8080
```

設定を確認します。

```bash
tailscale serve status
```

次のように表示されれば、TailscaleがHTTPSの443番ポートで受けた通信を
`127.0.0.1:8080`へ転送しています。

```text
https://<machine-name>.<tailnet-name>.ts.net (tailnet only)
|-- / proxy http://127.0.0.1:8080
```

### 2. 閲覧者を招待する

Tailscale管理画面の **Users > Invite external users** から、閲覧者を`Member`として
招待します。閲覧者が招待を承認してTailscaleクライアントからこのtailnetへ接続した後、
User approvalが有効な場合は管理者側でもユーザーを承認します。

Personalプランの無料ユーザー数には所有者自身と参加済みの招待ユーザーが含まれます。

### 3. WebアクセスだけをGrantで許可する

公開元マシンのTailscale IPv4アドレスを確認します。

```bash
tailscale ip -4
```

管理画面の **Access controls** を開き、既存ポリシーをバックアップしてから編集します。
次は、所有者の端末間通信を維持し、招待ユーザーには公開元マシンのHTTPSだけを許可する
最小構成例です。IPアドレスとメールアドレスは実際の値に置き換えます。

```json
{
  "hosts": {
    "mahjong-score": "100.64.0.10"
  },

  "grants": [
    {
      "src": ["owner@example.com"],
      "dst": ["autogroup:self"],
      "ip": ["*"]
    },
    {
      "src": ["guest@example.com"],
      "dst": ["mahjong-score"],
      "ip": ["tcp:443"]
    }
  ],

  "tests": [
    {
      "src": "guest@example.com",
      "accept": ["mahjong-score:443"],
      "deny": [
        "mahjong-score:22",
        "mahjong-score:8080"
      ]
    }
  ]
}
```

Grantで許可するポートは、バックエンドの8080番ではなくTailscale Serveが待ち受ける
TCP 443番です。

`tests`は実際のアクセス権を追加する設定ではありません。ポリシー保存時に、閲覧者から
443番への接続が許可され、22番と8080番への接続が拒否されることを静的に検証します。
将来のポリシー変更で意図せず権限が広がるのを検出するために残します。

#### allow-allルールに注意する

Grantは加算式であり、狭いGrantを追加しても既存の広い許可を上書きできません。
初期設定などに次のようなallow-allのGrantが残っていると、閲覧者も他の端末やポートへ
アクセスできます。

```json
{
  "src": ["*"],
  "dst": ["*"],
  "ip": ["*"]
}
```

旧形式の`acls`を併用している場合も含め、閲覧者に一致する広い許可がないことを確認します。
一方、既存ポリシーを上記例で単純に置き換えると、SSH、Taildrop、exit nodeなど現在利用中の
通信を止める可能性があります。必要な既存ルールを個別に残したうえでallow-allを整理します。

### 4. 接続を確認する

閲覧者が対象tailnetへ接続した状態で、Serveのステータスに表示されたURLを開きます。

```text
https://<machine-name>.<tailnet-name>.ts.net
```

CLIから確認する場合は次を実行します。

```bash
curl -I https://<machine-name>.<tailnet-name>.ts.net
```

443番への接続が成功し、次のような直接接続が失敗することも確認します。

```bash
curl --connect-timeout 5 http://<machine-name>.<tailnet-name>.ts.net:8080
ssh <machine-name>.<tailnet-name>.ts.net
```

Grantはネットワーク接続を許可します。接続を許可された利用者はアプリの全操作を行えます。

### 5. Serveを停止する

```bash
tailscale serve off
```

## 現在のMVP

- 対局日の作成
- 対局日の編集・削除
- 4人分の名前とスコアの入力
- 半荘結果の一覧表示
- 半荘結果の編集・削除
- 全データのJSONエクスポート
- JSONバックアップのインポート（既存データへ追加）
- SQLiteへの永続化

スコアは1000点単位の整数で入力します。たとえば40,000点は`40`です。
ウマ・オカなどのルール計算は行わず、入力値をそのまま保存します。
4人分のスコアは、合計が`0`になる必要があります。

## 保存・削除が遅いとき

1. ブラウザの開発者ツールのNetworkで、保存・削除（`POST` / `PUT` / `DELETE`）と、その後の一覧取得（`GET`）の所要時間を個別に見ます。
2. 対応するGoログの `duration=` と比べます。Go側も遅い場合は、処理やSQLiteの待ち時間を調べます。同じデータでローカル接続と公開URLを比べ、公開URLでだけ遅ければ経路やプロキシを調べます。
3. Tailscale Serveを利用中なら、遅かった端末で `tailscale status` または `tailscale ping` を実行し、公開元との接続が `direct` かリレー経由か確認します。通信が完了した後に画面の反映が遅ければ、ブラウザの描画時間を調べます。[Tailscaleの接続方式](https://tailscale.com/docs/reference/connection-types)

## 今後の開発候補

- 名前・スコア・インポート件数に実用的な上限を設ける
- Content Security Policyなどのセキュリティヘッダーを追加する
