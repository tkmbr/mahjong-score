# Mahjong Score v2 構成図

WSL 2で開発し、LAN共有では同じGoアプリをDocker Composeで動かします。Goの実行ファイルにHTML・CSS・JavaScriptを埋め込み、画面とAPIの両方を配信します。対局データはSQLiteに保存します。

## LAN共有の通信経路

```mermaid
flowchart LR
    browser["参加者のブラウザ"] -->|LAN内のHTTP・8081番| caddy["WindowsのCaddy"]
    caddy -->|127.0.0.1:8080| app["WSL 2のCompose・app"]
    app <-->|読み書き| db[("SQLite・/data/mahjong-score.db")]
```

CaddyはWindowsのLANアドレスで待ち受けます。アプリはループバックにポートを公開し、画面とAPIの両方を配信します。[LAN共有の手順](../README.md#windowsのcaddyでlan共有する) · [Caddyfile](../Caddyfile)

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
| Dockerでローカル確認・LAN共有 | `mahjong-score-local_mahjong-data-v2` ボリューム |

```mermaid
flowchart LR
    db[("稼働中のSQLite")]
    snapshot["SQLiteスナップショット"]
    backup["ホスト側のバックアップ先"]

    db -->|VACUUM INTO| snapshot
    snapshot -->|scripts/backup.sh が保存| backup
```

SQLiteスナップショットはDBの復元用です。画面のインポート・エクスポートではJSON形式番号 `2` を使います。インポートした記録は既存データに追加されます。[バックアップと復元手順](../README.md#v2のdbとバックアップ) · [バックアップスクリプト](../scripts/backup.sh)
