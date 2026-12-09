# Mahjong Score v2 構成図

WSL 2で開発し、公開試験では同じGoアプリをDocker Composeで動かします。Goの実行ファイルにHTML・CSS・JavaScriptを埋め込み、画面とAPIの両方を配信します。対局データはSQLiteに保存します。

## 公開試験の通信経路

```mermaid
flowchart TB
    browser["利用者のブラウザ"]

    subgraph edge["Cloudflare"]
        access["Cloudflare Access<br/>許可済みメールアドレスとワンタイムコード"]
        tunnel["Cloudflare Tunnel"]
        access -->|認証済みリクエスト| tunnel
    end

    subgraph wsl["WSL 2"]
        subgraph trial["Docker Compose · mahjong-score-trial"]
            connector["cloudflared<br/>Accessトークンを検証"]
            app["app · Go HTTPサーバー<br/>埋め込み画面とAPI"]
            db[("SQLite · /data/mahjong-score.db<br/>名前付きボリューム")]
            connector -->|HTTP app:8080| app
            app <-->|読み書き| db
        end
    end

    browser -->|公開HTTPS URL| access
    tunnel -->|確立済みのトンネル| connector
```

ブラウザからのリクエストは図の上から下へ流れます。トンネルの接続はWSL側の `cloudflared` が外向きに開始します。公開試験用のComposeでは、アプリのポートをホストに公開しません。

Accessは公開ホスト名全体を保護します。利用を許可された人は閲覧、編集、削除、インポート、エクスポートを行えます。公開試験を始めるには、Cloudflare側でホスト名とAccessポリシーを登録し、Tunnelで `Protect with Access` を有効にします。コネクタのトークンはWSL上のファイルからComposeのシークレットとして渡します。[公開試験手順](../README.md#wsl上でcloudflare-access付きの公開試験をする) · [公開試験用Compose](../compose.tunnel.yaml)

## WSLでのローカル開発

```mermaid
flowchart LR
    browser["開発者のブラウザ<br/>http://localhost:8080"]

    subgraph wsl["WSL 2"]
        app["go run ./cmd/server<br/>Go HTTPサーバー"]
        db[("開発用SQLite<br/>data/mahjong-score-v2.db")]
        app <-->|読み書き| db

        subgraph local["Docker Compose · mahjong-score-local"]
            container["app コンテナ"]
            volume[("ローカル確認用SQLite<br/>名前付きボリューム")]
            container <-->|読み書き| volume
        end
    end

    browser -->|通常の開発| app
    browser -->|コンテナの確認| container
```

配布用イメージを確認するときは `docker compose up --build -d` でアプリを起動します。ローカル用の [compose.override.yaml](../compose.override.yaml) が `127.0.0.1:8080` にだけポートを割り当てます。このときは `mahjong-score-local` プロジェクトのSQLiteボリュームを使います。ビルドで作った実行ファイルは、Distrolessイメージ上で非rootユーザーとして動きます。[ローカル確認手順](../README.md#配布用コンテナをローカルで確認する) · [Dockerfile](../Dockerfile)

## データの保存先とバックアップ

| 動かし方 | SQLiteの保存先 |
| --- | --- |
| `go run` で開発 | `data/mahjong-score-v2.db` |
| Dockerでローカル確認 | `mahjong-score-local_mahjong-data-v2` ボリューム |
| WSLで公開試験 | `mahjong-score-trial_mahjong-data-v2` ボリューム |

```mermaid
flowchart LR
    db[("稼働中のSQLite")]
    snapshot["SQLiteスナップショット"]
    backup["ホスト側のバックアップ先"]

    db -->|VACUUM INTO| snapshot
    snapshot -->|scripts/backup.sh が保存| backup
```

SQLiteスナップショットはDBの復元用です。画面のインポート・エクスポートではJSON形式番号 `2` を使います。インポートした記録は既存データに追加されます。[バックアップと復元手順](../README.md#v2のdbとバックアップ) · [バックアップスクリプト](../scripts/backup.sh)
