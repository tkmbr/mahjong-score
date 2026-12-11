# Mahjong Score v2 構成図

WSL 2で開発し、Tailscale共有では同じGoアプリをDocker Composeで動かします。Goの実行ファイルにHTML・CSS・JavaScriptを埋め込み、画面とAPIの両方を配信します。対局データはSQLiteに保存します。

## Tailscale共有の通信経路

```mermaid
flowchart LR
    browser["参加者のブラウザ"] -->|Tailscale内のHTTPS・8443番| serve["WindowsのTailscale Serve"]
    serve -->|127.0.0.1:8080| app["WSL 2のCompose・app"]
    app <-->|読み書き| db[("SQLite・/data/mahjong-score-schema3.db")]
```

WindowsのTailscale Serveが参加者からのHTTPSリクエストを受け、画面とAPIを同じGoアプリへ転送します。[起動手順](../README.md#windowsのtailscaleで共有する)

## WSLでのローカル開発

```mermaid
flowchart LR
    browser["開発者のブラウザ<br/>http://localhost:8080"]

    subgraph wsl["WSL 2"]
        app["go run ./cmd/server<br/>Go HTTPサーバー"]
        db[("開発用SQLite<br/>data/mahjong-score-schema3.db")]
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

配布用イメージを確認するときは `docker compose up --build -d` でアプリを起動します。[compose.yaml](../compose.yaml) が `127.0.0.1:8080` にだけポートを割り当てます。このときは `mahjong-score-local` プロジェクトのSQLiteボリュームを使います。ビルドで作った実行ファイルは、Distrolessイメージ上で非rootユーザーとして動きます。[ローカル確認手順](../README.md#配布用コンテナをローカルで確認する) · [Dockerfile](../Dockerfile)

## データの保存先とバックアップ

| 動かし方 | SQLiteの保存先 |
| --- | --- |
| `go run` で開発 | `data/mahjong-score-schema3.db` |
| Dockerでローカル確認・Tailscale共有 | `mahjong-score-local_mahjong-data-v2` ボリューム |

```mermaid
flowchart LR
    db[("稼働中のSQLite")]
    snapshot["SQLiteスナップショット"]
    backup["ホスト側のバックアップ先"]

    db -->|VACUUM INTO| snapshot
    snapshot -->|scripts/backup.sh が保存| backup
```

SQLiteスナップショットはDBの復元用です。画面のインポート・エクスポートではJSON形式番号 `3` で出力し、形式番号 `2` と `3` を読み込みます。インポートした記録は既存データに追加されます。[バックアップと復元手順](../README.md#v2のdbとバックアップ) · [バックアップスクリプト](../scripts/backup.sh)
