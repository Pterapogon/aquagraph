# aquagraph

aquagraph は、水槽の変化を記録し、振り返り、共有するための Web サービスです。淡水・海水の水槽を対象に、機材や生体などの構成と、写真・コメントによる成長記録を残します。同じ水槽の写真を2枚並べて、立ち上げからの変化や、トラブルから改善するまでの過程を振り返れます。水槽の公開範囲は所有者が設定します。

## 開発環境の構築

Docker と Docker Compose v2 を使用します。

### Go バックエンド

リポジトリのルートで、以下のコマンドを実行します。

#### 起動と確認

```sh
docker compose -p aquagraph up --build -d backend
```

起動確認には、以下のコマンドで Compose のネットワーク内から疎通を確認します。HTTP ポートはホストに公開しません。

```sh
docker run --rm --network aquagraph_default alpine:3.23 wget -qO- http://backend:8080/healthz
```

成功時は `ok` が表示されます。

#### テスト

```sh
docker build --target test -t aquagraph-backend-test ./backend
docker run --rm aquagraph-backend-test
```

#### 停止

```sh
docker compose -p aquagraph down
```

### TypeScript フロントエンド

リポジトリのルートで実行します。Node.js 24 はコンテナに含まれます。

#### 起動と確認

```sh
docker compose -p aquagraph up --build -d frontend
docker compose -p aquagraph exec -T frontend node -e 'fetch("http://127.0.0.1:3000/healthz").then(async r => { if (!r.ok) throw new Error("HTTP " + r.status); process.stdout.write(await r.text()); })'
```

成功時は `ok` が表示されます。この確認はコンテナ内で実行します。

#### テスト

```sh
docker build --target test -t aquagraph-frontend-test ./frontend
docker run --rm aquagraph-frontend-test
```

#### 停止

Go バックエンドも起動している場合は、以下のコマンドでフロントエンドだけを停止できます。

```sh
docker compose -p aquagraph stop frontend
```

### MySQL とマイグレーション

`.env.example` を `.env` にコピーし、`MYSQL_PASSWORD` と `MYSQL_ROOT_PASSWORD` にそれぞれ異なるランダムな英数字を設定します。`.env` はGit管理外です。

```sh
cp .env.example .env
# .env の空欄のパスワードを設定してから起動する
docker compose -p aquagraph up -d --wait mysql
docker compose -p aquagraph run --rm migrate up
docker compose -p aquagraph run --rm migrate version
```

マイグレーション適用後はバージョン `10` を表示します。マイグレーションファイルは `migrations/` に連番の `.up.sql` と `.down.sql` の組で追加します。MySQLには、同じComposeネットワーク内からサービス名 `mysql` で接続します。

停止してもDBの名前付きボリュームは残ります。

```sh
docker compose -p aquagraph stop mysql
```

#### テスト

`sh scripts/test-mysql.sh` で、別のComposeプロジェクトにDBを作り、マイグレーションの適用・巻き戻しと、コンテナ再作成後のバージョン保持を確認できます。検証用コンテナとボリュームは終了時に削除されます。

### ローカル HTTPS

hosts ファイルに以下を追加します。

```text
127.0.0.1 aquagraph.jp
```

Nginx を起動します。Go と TypeScript も起動し、初回は自己署名証明書を名前付きボリュームに生成します。

```sh
docker compose -p aquagraph up --build -d nginx
docker compose -p aquagraph cp nginx:/etc/nginx/certs/aquagraph.crt ./aquagraph.crt
curl --noproxy aquagraph.jp --cacert ./aquagraph.crt https://aquagraph.jp/healthz
```

成功時は `ok` が表示されます。ブラウザで確認する場合は、書き出した証明書を開発マシンで信頼してから `https://aquagraph.jp/healthz` を開きます。秘密鍵はDockerボリューム内に保存されます。

停止は `docker compose -p aquagraph stop nginx`、Dockerでの検証は `sh scripts/test-https.sh` です。

### CI

GitHub Actionsの「Docker tests」が、PRの更新時と `main` への反映時に実行されます。Compose設定、Go・TypeScriptのテスト、MySQLのマイグレーションと永続化、ローカルHTTPSを確認します。各テストのローカル実行手順は上記のとおりです。

### 利用者登録

MySQLを起動し、マイグレーションを適用してからNginxを起動します。`https://aquagraph.jp/register` から、メールアドレスと12文字以上のパスワードで利用者を登録できます。メールアドレスは前後の空白と大文字・小文字の差をそろえ、同じアドレスでの重複登録を拒否します。MySQLに保存するパスワード情報は、ランダムなソルトを含むハッシュのみです。

`sh scripts/test-mysql.sh` では、登録APIからMySQLに保存されることと重複登録の拒否も検証します。

### ログイン

マイグレーションを適用し、`https://aquagraph.jp/login` で登録済みのメールアドレスとパスワードを入力します。ログインできると、有効期間24時間のセッションCookieを発行します。MySQLにはセッショントークンのダイジェストと有効期限を保存します。

`sh scripts/test-mysql.sh` はログイン成功時のCookie、誤ったパスワードの拒否、MySQLへのセッション保存も確認します。

### ログアウト

ログイン画面の「ログアウトする」で、現在のセッションをMySQLから削除し、ブラウザのCookieを失効させます。別のブラウザで発行したセッションは引き続き使えます。`sh scripts/test-mysql.sh` で、現在のセッションだけが削除されることと、ログアウトを繰り返しても成功することを確認できます。

### 表示名の編集

ログイン後、`https://aquagraph.jp/profile` で表示名を編集できます。既存アカウントに表示名がない場合は空欄です。保存時は前後の空白を除き、1〜50文字を受け付けます。表示名はMySQLに保存されます。プロフィール画像は任意です。本人の編集画面でJPEG・PNG・WebP（10 MB以下）を登録・変更できます。EXIFを除去し、長辺512px以内に縮小してMySQLに保存します。

### 水槽の登録

マイグレーションを適用してログインし、`https://aquagraph.jp/tanks/new` から水槽を登録します。水槽名、淡水・海水の区分、立ち上げ日は必須です。説明とサイズは任意で、サイズを記録する場合は幅・奥行き・高さを cm（小数第2位まで）で入力します。水槽はログイン中の利用者に紐づき、非公開としてMySQLに保存されます。

`sh scripts/test-mysql.sh` で、登録データの保存と未ログイン時の拒否を確認できます。

### 自分の水槽一覧

ログイン後、`https://aquagraph.jp/tanks` で自分が登録した水槽を新しい順に確認できます。水槽名、淡水・海水区分、公開状態を表示します。

### 水槽詳細

自分の水槽一覧から、立ち上げ日、経過日数、サイズと説明を確認できます。経過日数は日本時間の暦日で計算し、立ち上げ当日は0日です。未来の立ち上げ日は、当日までの日数を表示します。

### 水槽の基本情報編集

水槽詳細の「基本情報を編集する」から、水槽名、淡水・海水の区分、説明、サイズを変更できます。入力ミスがあれば立ち上げ日も訂正できます。同じ水槽でレイアウトを変えた場合は、立ち上げ日を維持します。

### 水槽の公開設定

所有者は水槽詳細から公開・非公開を切り替えられます。公開する前に、これまでの写真とコメントも公開対象になることを確認します。公開水槽を他の利用者が閲覧する画面は、公開閲覧の機能で追加します。

### 水槽の削除

所有者は水槽詳細から削除を選び、確認後に自分の水槽一覧へ戻ります。MySQLに削除日時を記録し、削除済みの水槽は一覧や詳細から見えなくなります。

### 水槽の構成項目を追加する

所有者は水槽詳細から、機材・生体・水草・サンゴ・レイアウト素材の項目を追加できます。カテゴリと名称は必須で、メモは任意です。項目と追加履歴は同時にMySQLへ保存します。

### 現在の構成を見る

所有者は水槽詳細の「現在の構成」で、登録した項目をカテゴリ別に確認できます。各項目には名称と、入力した場合はメモが表示されます。

### 構成項目を編集する

水槽詳細の構成一覧から項目を編集できます。カテゴリ、名称、メモを保存すると、変更前後の内容が同時にMySQLの履歴に残ります。同じ内容を保存した場合は履歴が増えません。

### 構成項目を削除する

構成項目の編集画面から削除できます。削除した項目は現在の構成から消え、削除直前の内容が変更履歴に残ります。

### 構成変更履歴を見る

所有者は水槽詳細から、構成項目の追加・編集・削除の履歴を新しい順に確認できます。追加後・編集前後・削除前の内容が表示されます。

### 成長記録の画像チェック

画像処理は JPEG・PNG・WebP を受け付け、元のファイルは最大10 MB（10,000,000バイト）、展開後は最大2,400万画素です。JPEGはJPEGに、PNGとWebPはPNGに再エンコードし、EXIFの向きを画素に反映してから、元のメタデータを除去します。写真の投稿・保存は後続の作業で、この処理を利用します。

### 成長記録を投稿する

マイグレーションを適用し、水槽詳細の「成長記録を投稿する」から、写真1枚と撮影日を指定します。コメントは任意です。撮影日・コメント・水槽ID・画像参照はMySQLに、再エンコードした画像はバックエンド専用の `growth-photos` ボリュームに保存されます。データを保持する場合はボリュームを削除せず、DBと写真ボリュームを合わせて管理します。

### 成長記録の画像を取得する

画像は `GET /api/tanks/{tankId}/records/{recordId}/photo` で取得できます。公開水槽の画像はログイン済みの利用者、非公開水槽の画像は所有者が閲覧できます。画像URLを知っていても、非公開への変更や水槽の削除は以降のリクエストに反映されます。

### 成長記録を見る

所有者は水槽詳細の「成長記録」で、写真・撮影日・コメントを確認できます。撮影日が新しいものから表示し、同じ日では新しく投稿したものが先になります。

### 成長記録を削除する

所有者はタイムラインから個別の成長記録を確認して削除できます。削除日時をMySQLに記録し、対象の記録と画像は以降のリクエストで取得できなくなります。

### 公開水槽を探す

ログイン後、`https://aquagraph.jp/tanks/public` で公開中の水槽の名称と区分を確認できます。非公開化や削除は以降の一覧取得に反映されます。

公開水槽一覧から、公開中の水槽の基本情報と現在の構成を確認できます。

公開水槽の詳細では、撮影日順の成長記録と権限付きの写真を見られます。

### 成長記録の写真を比較する

水槽詳細の成長記録から異なる写真を2枚選ぶと、撮影日の古い順に表示します。双方の撮影日と日数差を確認でき、同日撮影の日数差は0日です。

### 比較リンクを共有する

公開水槽で写真を比較したあと、共有リンクをコピーできます。ログイン済みの利用者がリンクを開くと、公開中の水槽に指定された写真2枚が残っている場合に比較が表示されます。

比較リンクを未ログインで開いた場合は、画面のログインリンクからログインすると元の比較に戻ります。戻った時点の水槽の公開状態と写真の有無を確認します。
