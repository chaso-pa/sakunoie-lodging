# image-post-gateway — 作成指示書

> Status: 仕様ベースライン(2026-12-19、deep interview 10 ラウンド、最終曖昧さ 18%)。
> 2026-12-20: gateway は別リポジトリ `image-post-gateway` で実装済み。sakunoie 側(§4)も実装済みで、実装上の決定と仕様からの差分は `CLAUDE.md` §13「Passport photo upload through image-post-gateway」に記録した。
>
> **改訂(2026-12-21、オーナー決定): R1 を「sakunoie API が画像を中継する」に変更。** 外部の人が gateway の存在を知ることができないようにするため、ブラウザは sakunoie API(`POST …/manage/guests/{guest_public_id}/passport-images`、本文は画像そのもの)にだけ送る。API がチケットを発行して gateway に転送し、受領証を検証して記録する。gateway は内部ネットワークだけに置き、公開ホスト名・CORS・フロントの CSP 追加・`NEXT_PUBLIC_IMAGE_GATEWAY_URL` は使わない。以下の §2・§3.9(CORS)・§3.12(Tunnel での公開)・§4.2〜§4.4 のうち、ブラウザが gateway を直接呼ぶ前提の記述は置き換えられている(チケット・受領証・パス・保存の仕様はそのまま)。gateway の per-IP レート制限は API の IP だけを見るので、API の上限に合わせて引き上げる。その他の差分: 写真はウィザード内ではなく登録完了ページと編集リンクで選ぶ。
> 対象: 新規プロジェクト `image-post-gateway`(このリポジトリの外の独立した subproject)と、それを使う sakunoie-lodging 側の連携変更。
> sakunoie 側の制約は `CLAUDE.md`(§2, §3.3, §4.7, §4.9, §8, §11)が優先する。**VERIFY** は運用者・法務の確認が必要な項目。

## 0. 目的

招待リンクから登録したゲストが、ブラウザからパスポート写真を送れるようにする。写真はホストの NAS(SMB 共有)に保存し、ホストは PC から SMB 共有を開いて直接見る。

そのために、**SMB サーバーへ画像を保存するエンドポイントだけを持つ汎用サーバー `image-post-gateway`** を作る。gateway はパスポートも宿泊も知らない。「登録済みクライアントが署名したチケットを持つリクエストの画像を、チケットが指定するパスに保存し、署名付き受領証を返す」だけのサービスである。

## 1. 確定した要件(インタビュー結果)

| # | 論点 | 決定 |
|---|---|---|
| R1 | データ経路 | **ブラウザ → gateway 直接**。ブラウザは先に sakunoie backend から短命の署名付きアップロードチケットを受け取り、画像とチケットを gateway に POST する。gateway は公開ホスト名(Cloudflare Tunnel 経由)を持ち、CORS を返す。 |
| R2 | gateway の性格 | **汎用・複数クライアント**。クライアント(例: `sakunoie`)ごとにチケット検証鍵、保存先ルート(namespace)、許可オリジン、上限を設定で登録する。ドメイン知識を持たない。 |
| R3 | 読み出し | **書き込み専用**。gateway に読み出し・一覧・削除 API は作らない。ホストは NAS を直接見る。管理画面に画像は表示しない。 |
| R4 | 保存パス | `<share root>/<client namespace>/<facility code>/<YYYYMMDD(check-in)>_<registration public_id>/<氏名>_<guest public_id 先頭8文字>_<連番>.jpg`。パスは **sakunoie backend が決めてチケットに入れる**。内部の連番 ID は使わない(チケットはブラウザから読めるため、CLAUDE.md §2)。 |
| R5 | 送るタイミング | **登録完了の直後と、編集リンク(manage)から**。ウィザードで選んだ画像を、create 成功後にその edit token でチケットを取って送る。失敗した場合や後から送る場合は manage 画面から送る。登録前(招待トークン)では送らない。 |
| R6 | 対象と必須性 | **`has_japan_address = false` のゲストだけ・任意**。送らなくても登録は完了する。管理画面に「写真あり/なし」を表示する。本人確認は従来どおり対面で行う(CLAUDE.md §4.5)。 |
| R7 | SMB 接続 | gateway(Go)が **SMB2/3 クライアントで直接書く**。OS のマウントは使わない。Docker(linux/arm64)で backend と同じく Cloudflare Tunnel の後ろに置く。 |
| R8 | 画像処理 | **gateway で再エンコードする**。JPEG/PNG/WebP をデコードし、EXIF の向きを適用してから JPEG で保存する。EXIF などのメタデータは出力に残らない。 |
| R9 | 完了の記録 | **署名付き受領証**。gateway は保存後にチケット ID・パス・サイズ・SHA-256 を含む受領証へ自分の鍵で署名して返す。ブラウザがそれを sakunoie backend に渡し、backend が検証して DB に記録する。gateway は backend の URL を知らない。 |

## 2. 全体像

```text
Browser (sakunoie frontend)
  │ (1) POST /api/v1/guest-registrations/manage/guests/{guest_public_id}/passport-image-tickets
  │     Authorization: Bearer <edit token>
  ▼
sakunoie backend ── チケットに Ed25519 で署名(path, jti, exp, max_bytes …)──▶ Browser
  │
Browser
  │ (2) POST https://<gateway host>/v1/uploads   (multipart: file)
  │     Authorization: Bearer <upload ticket>
  ▼
image-post-gateway ── 検証・デコード・再エンコード ──(SMB2/3)──▶ NAS share
  │ (3) 201 { receipt: <gateway が署名した JWS>, … }
  ▼
Browser
  │ (4) POST /api/v1/guest-registrations/manage/passport-image-receipts
  │     Authorization: Bearer <edit token>, body { receipt }
  ▼
sakunoie backend ── 受領証を検証し passport_image_uploads を完了にする
```

信頼境界:
- ブラウザはチケットも受領証も改ざんできない(署名検証で拒否)。ただし中身は読める(JWS は暗号化しない)。そのためチケットに入れる値はゲスト本人に見えてもよいものだけにする(R4)。
- gateway は sakunoie backend を呼ばない。backend も gateway を呼ばない。両者は公開鍵だけを共有する。
- (4) が届かなくても(タブを閉じた等)ファイルは NAS に残る。backend の記録は「発行済み・未完了」のままになり、管理画面では「写真なし(送信途中の可能性)」と出す。ホストは NAS を見て判断する。

## 3. image-post-gateway(新規プロジェクト)

### 3.1 リポジトリと構成

- 置き場所: `boss-room/image-post-gateway/`(boss-room ルート `CLAUDE.md` の subproject 規約。`README.md` と `CLAUDE.md` を作る)。
- 技術: sakunoie `backend/` と同じ **Go + Gin + Huma v2(humagin)**。Go のバージョンとツールチェーン固定、Huma の code-first OpenAPI 3.1 を `api/openapi.yaml` にコミットしてドリフトテストする方式、エラーエンベロープ、request ID、recovery、security headers、CORS、rate limit、client IP の扱いは `sakunoie-lodging/backend/internal/{middlewares,models}` を移植する(コピーしてよい。共有ライブラリ化は不要)。
- DB は持たない。状態はメモリ上の使用済み `jti` キャッシュだけ(§3.5)。

```text
image-post-gateway/
  cmd/server/main.go
  internal/
    config/        # env + クライアント設定ファイルの読み込みと起動時拒否
    clients/       # クライアントレジストリ(id → 検証鍵, namespace, origins, 上限)
    ticket/        # チケット JWS 検証・クレーム検証・jti リプレイ防止
    receipt/       # 受領証 JWS 署名
    imageproc/     # デコード・向き補正・リサイズ・JPEG エンコード
    storage/       # Storage インターフェース + smb 実装 + テスト用 memory 実装
    handlers/ middlewares/ models/ routes/
  api/openapi.yaml
  compose.test.yaml  # Samba コンテナ(統合テスト用)
  Dockerfile
  README.md
  CLAUDE.md
```

### 3.2 API(v1)

#### `POST /v1/uploads`
- 認証: `Authorization: Bearer <upload ticket>`(security scheme `uploadTicket`)。チケットはクエリ文字列・フォームフィールドでは受け付けない。
- リクエスト: `multipart/form-data`、パート `file` が 1 つだけ。他のパートや 2 つ目のファイルは 400。
- 本文の上限: Gin レベルで `min(チケットの max_bytes, クライアント上限, GATEWAY_MAX_UPLOAD_BYTES)` + マルチパートのオーバーヘッドを超えたら読み込みを打ち切って 413。既定 `GATEWAY_MAX_UPLOAD_BYTES = 15 MiB`。
- 成功: `201 Created`、`Cache-Control: no-store`

```json
{
  "upload_id": "<ticket jti>",
  "receipt": "<compact JWS, §3.4>",
  "byte_size": 812345,
  "sha256": "<hex, 保存した JPEG の>",
  "width": 2400,
  "height": 1700
}
```

`path` はレスポンス本文に出さない。受領証の中には含まれる。

#### `GET /healthz`
`200 {"status":"ok"}`。SMB への到達性は確認しない(liveness のみ)。`GET /readyz` は SMB セッションを張って共有のルートを stat し、失敗なら 503(詳細はログにだけ出し、本文には出さない)。

#### ドキュメント
`/docs`, `/openapi.*` は `APP_ENV` が `development`/`test` のときだけ提供する(backend と同じ)。

#### エラー(エンベロープ `{code,message,details,request_id}`)

| status | code | 条件 |
|---|---|---|
| 400 | `bad_request` | multipart 不正、`file` パートがない・複数ある |
| 401 | `ticket_invalid` | チケットがない・形式不正・署名不正・未知の `iss`・`aud` 不一致・`nbf` 前・クレーム不正 |
| 401 | `ticket_expired` | `exp` 超過(時計ずれ許容 30 秒) |
| 409 | `ticket_used` | 同じ `jti` が使用済み |
| 409 | `object_exists` | 保存先に同名ファイルが既にある(上書きしない) |
| 413 | `payload_too_large` | サイズ上限超過 |
| 415 | `unsupported_media_type` | マジックバイトが JPEG/PNG/WebP でない(`Content-Type` ヘッダは信用しない) |
| 422 | `image_invalid` | デコード失敗、画素数上限超過、最小サイズ未満 |
| 429 | `rate_limited` | レート制限 |
| 502 | `storage_unavailable` | SMB 接続・書き込み失敗(パスや SMB のエラー文は出さない) |
| 500 | `internal_error` | その他 |

`details` に入力値(パス、ファイル名、チケットの中身)を出さない。

### 3.3 アップロードチケット(クライアントが発行し、gateway が検証)

- 形式: compact JWS、`alg = EdDSA`(Ed25519)のみ。`alg` が `none`/HS*/RS* のものは拒否する。`kid` ヘッダでクライアントの鍵を選ぶ(鍵ローテーション用に 1 クライアントあたり複数の公開鍵を持てる)。
- クレーム:

| claim | 必須 | 内容 |
|---|---|---|
| `iss` | ✓ | クライアント ID(例 `sakunoie`)。gateway の設定に存在すること |
| `aud` | ✓ | `image-post-gateway`(`GATEWAY_AUDIENCE` で変更可) |
| `jti` | ✓ | 一意 ID(UUID)。1 回だけ使える |
| `iat` / `nbf` / `exp` | ✓ | `exp - iat <= 15 分`(超えるチケットは拒否) |
| `path` | ✓ | namespace からの相対パス。拡張子は `.jpg` |
| `max_bytes` | ✓ | アップロード本文の上限(クライアント上限以下) |
| `img` | – | `{ "max_long_edge": 3000, "jpeg_quality": 90 }`。省略時は gateway 既定値 |

- **パス検証**(gateway が必ず行い、違反は 401 `ticket_invalid`):
  - `/` 区切りで 1〜6 セグメント、UTF-8 の NFC 正規化済みであること(正規化して一致しなければ拒否)。
  - 各セグメント: 1〜120 バイト、`.`/`..` ではない、先頭・末尾が空白や `.` ではない、制御文字(U+0000–U+001F, U+007F)と `\ / : * ? " < > |` を含まない、Windows の予約名(`CON`, `PRN`, `AUX`, `NUL`, `COM1`–`COM9`, `LPT1`–`LPT9`、拡張子付きも)ではない。
  - 最後のセグメントは `.jpg` で終わる。
  - 実際の保存先は `SMB share` + `client.namespace_root` + `path`。結合後に namespace の外へ出ないことを再確認する。

### 3.4 受領証(gateway が発行し、クライアントが検証)

- compact JWS、`alg = EdDSA`、`kid` = gateway の鍵 ID。gateway の署名鍵は 1 本(`GATEWAY_RECEIPT_SIGNING_KEY`、Ed25519 秘密鍵)。公開鍵は README と設定ドキュメントに載せ、クライアントの設定に入れる。
- クレーム: `iss = image-post-gateway`、`aud = <client id>`、`jti`(= チケットの `jti`)、`path`、`byte_size`、`sha256`、`width`、`height`、`stored_at`(UTC RFC 3339)、`iat`。
- 受領証は「この jti のチケットでこのファイルを保存した」ことの証明だけで、認可は持たない。

### 3.5 リプレイ防止と上書き防止

- 使用済み `jti` はメモリ上の `map[jti]exp` に、チケットの `exp` + 1 分まで保持する。上限は 100,000 件で、満杯になったら期限切れを掃除する(backend の rate limiter と同じ方針)。**gateway は単一インスタンスで動かす前提**。複数インスタンスにする場合は共有ストアが必要(将来課題)。
- `jti` は処理開始時に予約し、保存に失敗したら予約を外す。こうして同じチケットでの再試行(ネットワーク失敗の後など)を許し、成功後の再使用は 409 `ticket_used` にする。
- SMB 側でも上書きしない: 一時名 `<dir>/.<jti>.part` に書いてから最終名へ rename する。最終名が既にあれば `.part` を消して 409 `object_exists` を返す。ディレクトリは無ければ作る(`MkdirAll` 相当)。
- プロセス再起動で `jti` キャッシュが消えても、パスに連番が入っていて `object_exists` で弾かれるので二重保存にはならない。

### 3.6 画像処理

1. 本文の先頭バイトで形式を判定する(JPEG `FF D8 FF`、PNG `89 50 4E 47`、WebP `RIFF....WEBP`)。それ以外は 415。
2. `image.DecodeConfig` で寸法を先に読み、`width * height > GATEWAY_MAX_PIXELS`(既定 40,000,000)なら 422(デコード爆弾対策)。短辺 < 400px も 422(読めない画像)。
3. デコードする: 標準の `image/jpeg`, `image/png`、`golang.org/x/image/webp`。**cgo は使わない**(arm64 クロスビルドを backend と同じ方式に保つ)。HEIC は対象外。フロントの `accept="image/jpeg,image/png,image/webp"` により iOS Safari が JPEG に変換して渡す。
4. JPEG の場合は EXIF の Orientation(1〜8)を読んで回転・反転する。EXIF を読むライブラリは pure Go のものにする(Orientation しか使わない)。
5. 長辺が `max_long_edge`(既定 3000)を超えたら、高品質フィルタ(`golang.org/x/image/draw` の CatmullRom)で縮小する。
6. `image/jpeg` で品質 `jpeg_quality`(既定 90)でエンコードする。出力にはメタデータが入らない(EXIF・GPS・ICC は残らない)。
7. 出力の SHA-256 とサイズを計算してから SMB に書く。

### 3.7 ストレージ(SMB2/3)

- `storage.Storage` インターフェース: `Put(ctx, relPath string, r io.Reader) (Stored, error)`(排他作成 + rename)と `Ping(ctx) error`。実装は `smb`(本番)と `memory`(ユニットテスト)。設定で local ディレクトリに切り替える実装は作らない(R7)。
- `smb` 実装: pure Go の SMB2/3 クライアント(候補 `github.com/hirochachacha/go-smb2`。採用前にメンテナンス状況と SMB3 暗号化への対応を確認し、README に記録する)。
- 設定: `SMB_ADDR`(`host:445`)、`SMB_USER`、`SMB_PASSWORD`、`SMB_DOMAIN`(任意)、`SMB_SHARE`、`SMB_REQUIRE_SIGNING`(既定 true)、`SMB_REQUIRE_ENCRYPTION`(既定 true。NAS が対応していなければ false にして README に理由を書く)。
- SMB ユーザーは書き込み専用の権限にする。最低でも、その共有の外は見えないこと。ホストが閲覧に使うアカウントとは分ける。
- セッションはリクエストごとに張るか、ヘルスチェック付きで再利用する(実装者が決める)。タイムアウトは接続 5 秒・書き込み 30 秒。

### 3.8 クライアント設定

`GATEWAY_CLIENTS_FILE`(YAML。秘密を含まないので Git 管理してよい)。

```yaml
clients:
  - id: sakunoie
    namespace_root: sakunoie          # SMB_SHARE 直下
    allowed_origins: ["https://sakunoie.example"]
    max_upload_bytes: 15728640
    ticket_keys:
      - kid: sakunoie-2026-12
        public_key: "<base64 Ed25519 public key>"
```

起動時に拒否する設定:
- `id` の重複、`namespace_root` の重複・入れ子・不正セグメント(§3.3 と同じ規則)。
- `allowed_origins` に `*`/`null`/正規化されていないオリジンがある(backend の `CORS_ALLOWED_ORIGINS` と同じ規則)。
- 公開鍵の長さ不正、`kid` の重複。
- `APP_ENV=production` で `GATEWAY_RECEIPT_SIGNING_KEY` が未設定、または SMB 設定が欠けている。

### 3.9 HTTP とセキュリティ

- CORS: 許可オリジン = 全クライアントの `allowed_origins` の和集合。Origin が許可されていても、チケットの `iss` のクライアントの `allowed_origins` に含まれなければ 401 `ticket_invalid`(他クライアントのページから使わせない)。`Access-Control-Allow-Credentials` は付けない(Bearer のみ)。preflight は `POST, OPTIONS`、ヘッダは `Authorization, Content-Type, X-Request-ID`、`Max-Age: 600`。許可されていないオリジンにはヘッダなしの 204(backend と同じ)。Expose するのは `X-Request-ID, Retry-After`。
- Client IP: `CLIENT_IP_HEADER`(本番 `CF-Connecting-IP`)+ `TRUSTED_PROXIES`。`X-Forwarded-For` は読まない(backend の HIGH-1 と同じ)。
- Rate limit: IP ごとに `RATE_LIMIT_UPLOAD_PER_MIN`(既定 10)。上限を超えたら 429 + `Retry-After`。
- `BIND_ADDR`: 本番の既定は `127.0.0.1`。コンテナイメージでは `0.0.0.0`(backend の Release images と同じ注意事項。cloudflared だけが届くこと)。
- 全レスポンスに `X-Content-Type-Options: nosniff`、`Cache-Control: no-store`。
- **ログ**: パス・ファイル名(氏名を含む)・チケット・受領証・リクエスト本文・クエリ文字列を出さない。出してよいのは `request_id`、`client_id`、`jti`、status、byte_size、処理時間、エラー種別(`smb_<status>` / `decode` / `other`)。SMB エラーのメッセージ文字列もログに出さない(パスを含むため)。
- panic recovery はリクエスト行を出さない(backend の recovery と同じ)。

### 3.10 設定一覧(env)

| 変数 | 既定 | 説明 |
|---|---|---|
| `APP_ENV` | `development` | `production`/`test`/`development` |
| `BIND_ADDR` / `PORT` | `127.0.0.1`(prod)/ `8090` | |
| `GATEWAY_AUDIENCE` | `image-post-gateway` | チケットの `aud` |
| `GATEWAY_RECEIPT_SIGNING_KEY` | – | Ed25519 秘密鍵(base64)。prod で必須 |
| `GATEWAY_RECEIPT_KEY_ID` | – | 受領証の `kid` |
| `GATEWAY_CLIENTS_FILE` | `./clients.yaml` | |
| `GATEWAY_MAX_UPLOAD_BYTES` | 15 MiB | 全体の上限 |
| `GATEWAY_MAX_PIXELS` | 40,000,000 | |
| `SMB_*` | – | §3.7 |
| `CLIENT_IP_HEADER` / `TRUSTED_PROXIES` | `X-Real-IP` / – | |
| `RATE_LIMIT_UPLOAD_PER_MIN` | 10 | |
| `SKIP_DOTENV` | – | `.env` の読み込みを止める(backend と同じ) |

### 3.11 テスト(受け入れ条件)

ユニットテスト(memory ストレージ):
- [ ] 正しいチケットと JPEG で 201。受領証の署名が gateway の公開鍵で検証でき、`jti`/`path`/`sha256`/`byte_size` が保存したバイト列と一致する。
- [ ] `alg` が none/HS256/RS256、署名改ざん、未知の `iss`/`kid`、`aud` 不一致、`exp` 超過(30 秒の許容を含む境界)、`exp - iat > 15 分` → 401。
- [ ] 同じ `jti` で成功後にもう一度送ると 409 `ticket_used`。保存に失敗した後の再試行は成功する。
- [ ] パス検証: `..`、絶対パス、`\`、制御文字、NFD、予約名、`.jpg` 以外、7 セグメント以上 → 401。氏名に日本語・中国語・韓国語(NFC)を含むパスは通る。
- [ ] 他クライアントの allowed origin からのリクエスト → 401。許可されていないオリジンの preflight → CORS ヘッダなしの 204。
- [ ] 本文サイズ超過 → 413(本文全体を読み込まずに打ち切る)。PDF や HEIC のマジックバイト → 415。`Content-Type: image/jpeg` を名乗る PNG は PNG として処理される。
- [ ] 画素数爆弾(DecodeConfig で巨大な寸法)→ デコードせずに 422。
- [ ] EXIF Orientation 6 の JPEG が正しく回転し、出力に EXIF/GPS が残らない(出力から APP1 マーカーを探して検査)。
- [ ] 長辺 6000px → 3000px に縮小される。PNG/WebP → JPEG で保存される。
- [ ] エラー本文・ログにパスや氏名が出ない(ログ出力をキャプチャして検査)。
- [ ] OpenAPI ドリフトテスト、設定の起動時拒否のテスト。

統合テスト(`compose.test.yaml` の Samba コンテナ):
- [ ] SMB2/3 で実際に書き込まれ、ディレクトリが作られ、`.part` が残らない。
- [ ] 最終名が既にある → 409 `object_exists`、既存ファイルは変更されない。
- [ ] SMB 停止中 → 502 `storage_unavailable`、`/readyz` → 503。
- [ ] 同じパスへの同時 2 リクエストで、成功は 1 件だけ。

CI: `go test ./...`(Samba を使う統合テスト含む)、`govulncheck`、OpenAPI lint、Docker の arm64 ビルド。

### 3.12 デプロイ

- イメージ: `dockerhub.chaso-pa.com/image-post-gateway`(linux/arm64、非 root、alpine。cgo なし)。リリース方式は sakunoie の `bump-tag.yml` / `*-cd.yml` に合わせる。
- Cloudflare Tunnel に `upload.<domain>` → `http://127.0.0.1:<port>` を追加する。HSTS と Always Use HTTPS は Cloudflare 側で設定する。Cloudflare のアップロード上限(Free プランは 100MB)には収まる。
- gateway から NAS(LAN)への 445 番ポートだけを開ける。NAS をインターネットに公開しない。

## 4. sakunoie-lodging 側の連携(別 PR で実装)

gateway を作った後に、この節を sakunoie 側の実装指示として使う。CLAUDE.md §12 のとおり、着手前にマイグレーション(Prisma)と OpenAPI から作る。

### 4.1 DB: `passport_image_uploads`

| 列 | 型 | 説明 |
|---|---|---|
| `id` | BIGINT UNSIGNED PK | |
| `public_id` | CHAR(36) UNIQUE | = チケットの `jti` |
| `guest_id` | FK `guests` | |
| `sequence` | INT UNSIGNED | ゲストごとの連番(1 から)。`UNIQUE(guest_id, sequence)` |
| `storage_path` | VARCHAR(1024) | namespace からの相対パス(**氏名を含む PII**。管理画面の API では返さない) |
| `ticket_expires_at` | DATETIME(6) | |
| `completed_at` | DATETIME(6) NULL | 受領証の検証成功時 |
| `byte_size` | BIGINT UNSIGNED NULL | 受領証から |
| `sha256` | CHAR(64) NULL | 受領証から |
| `created_at`, `updated_at` | DATETIME(6) | |

- 登録の論理削除・保持期間(§4.10)の対象に含める。NAS 上のファイルの削除は別途手作業になる(gateway に削除 API はない)。この点を運用手順に書く。

### 4.2 API(すべて edit token、`Cache-Control: no-store`、manage レート制限クラス)

- `POST /api/v1/guest-registrations/manage/guests/{guest_public_id}/passport-image-tickets`
  - 対象ゲストがこの登録に属し、`has_japan_address = false` であること(それ以外は 403 `field_not_editable`)。代表者・同行者どちらでもよい。
  - ゲストあたりの未完了チケットは 3 件まで、完了済みの画像は 5 枚まで(超えたら 409 `upload_limit_reached`)。
  - 登録を `FOR UPDATE` でロックし(ロック順: registration → tokens → uploads)、`sequence` を採番してパスを組み立てる。行を作り、チケット(`exp` = 10 分)に署名する。
  - パス: `<facility code>/<check-in YYYYMMDD>_<registration public_id>/<氏名>_<guest public_id 先頭8文字>_<sequence>.jpg`。
    - 氏名は `full_name` を NFC 正規化し、空白の連続を `_` に置き換える。§3.3 の禁止文字は除去し、40 文字(rune)で切る。空になったら `guest`。
  - レスポンス: `{ ticket, upload_url, expires_at, max_bytes }`(`upload_url` = `IMAGE_GATEWAY_URL` + `/v1/uploads`)。
  - 監査: `passport_image.ticket_issued`(`{guest_public_id, upload_public_id}` のみ)。
- `POST /api/v1/guest-registrations/manage/passport-image-receipts`
  - body `{ receipt }`。gateway の公開鍵(`IMAGE_GATEWAY_RECEIPT_PUBLIC_KEYS`、`kid` → key)で検証する。`aud = sakunoie`、`jti` がこの登録のゲストの未完了行であることを確認する。`path` が行の `storage_path` と一致しなければ 422。
  - 冪等: すでに完了していて同じ `sha256` なら 200、違えば 409。
  - 監査: `passport_image.uploaded`。
- 管理: `GET /admin/guest-registrations/{id}` の各ゲストに `passport_image: { uploaded_count, last_uploaded_at, pending_count }` を追加する。パスは返さない。ホストは NAS でフォルダ `YYYYMMDD_<registration public_id>` を探す(管理画面に registration public_id を表示するか、コピー用ボタンを出す)。一覧には「写真なし(国外住所)」の件数を出す。CSV には `passport_image_count` 列を追加する。

### 4.3 設定

`IMAGE_GATEWAY_URL`(origin のみ)、`IMAGE_GATEWAY_CLIENT_ID=sakunoie`、`IMAGE_GATEWAY_TICKET_SIGNING_KEY`(Ed25519 秘密鍵)+ `IMAGE_GATEWAY_TICKET_KEY_ID`、`IMAGE_GATEWAY_RECEIPT_PUBLIC_KEYS`。どれかが未設定なら機能を無効にする(チケット API は 404、UI に項目を出さない)。`APP_ENV=production` で一部だけ設定されている場合は起動を拒否する。

### 4.4 フロントエンド

- ウィザード: `has_japan_address = false` のゲストの入力欄に「パスポート写真(任意)」を追加する(`<input type="file" accept="image/jpeg,image/png,image/webp" capture="environment">`、プレビュー、削除)。選んだ `File` は zustand のメモリだけに置く(persist なし)。create 成功時に下書きと一緒に消すが、送信キューに渡してから消す。
- create 成功後の完了ページ: 受け取った edit token で、選択済みの画像を 1 枚ずつ ticket → gateway → receipt の順で送る。進捗を表示し、失敗したら「編集リンクから再送できます」と案内する。
- manage 画面: 国外住所のゲストごとに「パスポート写真を送る」と、送信済み枚数(サーバーの値)を出す。画像そのものは表示しない(サーバーから取得できない)。
- CSP: `connect-src` に gateway の origin を加える(登録・完了・manage ページのみ)。チケットは `Authorization` ヘッダで送り、URL に入れない。`no-referrer` は既存のまま。
- `messages/{ja,en,zh-CN,ko}.json` に文言を追加する(パリティテスト)。「写真は本人確認の補助です。チェックイン時に原本を確認します」を明記する。
- プライバシーポリシー: 取得項目にパスポート写真(任意、国外住所のゲストのみ)と、保存場所(運用者が管理する NAS)、保持期間を追記し、`privacy_version` を上げる(**VERIFY** 法務)。

### 4.5 sakunoie 側の受け入れ条件

- [ ] 国内住所のゲスト・他の登録のゲスト・期限切れや失効した edit token → チケットが発行されない(403/401/410)。
- [ ] 同時に 2 回チケットを要求しても `sequence` が重複しない(統合テスト)。
- [ ] 改ざんした受領証、別の `aud`、他の登録の `jti`、`path` の不一致 → 拒否され、行は未完了のまま。
- [ ] 管理画面の詳細に枚数が出て、パスや氏名入りのファイル名は API レスポンスに出ない。
- [ ] E2E: テスト用 gateway(memory ストレージで起動)を E2E スタックに追加し、ウィザード → 完了ページで 1 枚送って管理画面の枚数が 1 になる。gateway の URL とトークンがリクエスト URL に出ない。CSP 違反が 0 件。
- [ ] ログ・監査ログに氏名・パス・チケット・受領証が出ない。

## 5. 対象外(Non-goals)

- gateway の読み出し・一覧・削除・サムネイル API、管理画面での画像表示。
- HEIC/HEIF のデコード、PDF、動画。
- 登録前(招待トークン)でのアップロード。
- OCR やパスポート番号の自動読み取り、真贋判定。オンライン提出は本人確認済みを意味しない(CLAUDE.md §4.5)。
- gateway 側での保存時暗号化(R3 で NAS から直接見るため。NAS のアクセス制御とディスク暗号化で守る)。
- 複数インスタンスでの `jti` 共有、webhook 通知。

## 6. 未決事項(VERIFY)

1. **法令**: パスポートの写しの取得・保存が、この施設の許可種別(旅館業法)で必要または許されるか、その保持期間(CLAUDE.md §4.9, §11)。必要でない場合でも任意で取得してよいか、その場合の同意文言。
2. **NAS**: 機種、SMB3 暗号化・署名への対応、書き込み専用ユーザーを作れるか、NAS のディスク暗号化とバックアップ、閲覧できるアカウント。
3. **保持と削除**: NAS 上の画像を誰が、いつ、どう消すか(gateway に削除 API はない)。登録の保持ルールと合わせる。
4. **フォルダの探しやすさ**: ホストが `YYYYMMDD_<UUID>` で探して困らないか。困るなら予約コード(`booking_reference`)をフォルダ名に足す案(ゲストに見えるのは自分の予約コードだけなので可)。
5. **gateway のドメイン**(`upload.<domain>`)と Cloudflare Tunnel の設定。
6. SMB クライアントライブラリの最終選定(§3.7)。

## 7. 実装順

1. gateway: 設定・クライアントレジストリ・チケット検証・パス検証(ユニットテスト先行)。
2. gateway: 画像処理、memory ストレージ、`POST /v1/uploads`、受領証、OpenAPI。
3. gateway: SMB ストレージと Samba を使う統合テスト、`/readyz`、Docker、CI。
4. sakunoie: マイグレーションと OpenAPI → チケット・受領証 API → 管理画面の表示 → フロント → E2E。
5. VERIFY 項目(§6)を解決し、プライバシーポリシーを更新してから本番で有効にする。

## 付録: インタビュー記録(要約)

| Round | 対象 | 質問 | 回答 | 曖昧さ |
|---|---|---|---|---|
| 1 | Goal | 画像の経路 | ブラウザ → gateway 直接(短命チケット) | 69% |
| 2 | Goal | gateway の性格 | 汎用・複数クライアント | 61% |
| 3 | Goal | 読み出し | NAS で直接見る(書き込み専用) | 52% |
| 4 | Constraints | フォルダ構成 | 氏名を含める。メモ: `YYYYMMDD_<registration id>` | 48% |
| 5 | Constraints | パスの確定 | public_id 版(フォルダ名に UUID、ファイル名に氏名) | 46% |
| 6 | Context | 送るタイミング | 登録完了の直後 + 編集リンク | 40% |
| 7 | Constraints | 対象と必須性 | 国外住所のゲストのみ・任意 | 34% |
| 8 | Constraints | 配置と SMB | Go から直接 SMB2/3、Docker + Tunnel | 29% |
| 9 | Criteria | 画像の扱い | gateway で再エンコード | 24% |
| 10 | Criteria | 完了の記録 | 署名付き受領証 | 18% |
