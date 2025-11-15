# MQTT Broker for Go

Go言語で実装されたシンプルなMQTTブローカーです。

## 機能

- **基本的なMQTTプロトコルサポート**: CONNECT, PUBLISH, SUBSCRIBE, UNSUBSCRIBE, PINGREQ, DISCONNECT
- **トピックベースのメッセージング**: トピックへの購読と配信
- **QoSサポート**: QoS 0, 1をサポート
- **複数クライアント対応**: 同時に複数のクライアント接続を処理

## インストール

```bash
go mod download
```

## 使用方法

### ブローカーの起動

デフォルト設定（ポート1883、ホスト0.0.0.0）で起動:

```bash
go run mqtt-broker/main.go
```

### カスタムポートとホストで起動

```bash
go run mqtt-broker/main.go -port 1883 -host 0.0.0.0
```

### TLS対応で起動

TCPとTLSの両方のポートでリッスンする場合:

```bash
go run mqtt-broker/main.go \
  -tls-port 8883 \
  -cert mqtt-broker/certs/server-cert.pem \
  -key mqtt-broker/certs/server-key.pem
```

TLSのみで起動する場合（TCPポートを無効化）:

```bash
go run mqtt-broker/main.go \
  -port 0 \
  -tls-port 8883 \
  -cert mqtt-broker/certs/server-cert.pem \
  -key mqtt-broker/certs/server-key.pem
```

## オプション

- `-port`: TCPリスニングポート（デフォルト: `1883`）
- `-host`: バインドするホスト（デフォルト: `0.0.0.0`）
- `-tls-port`: TLSリスニングポート（デフォルト: `8883`、`0`で無効化）
- `-cert`: TLS証明書ファイルのパス（PEM形式）
- `-key`: TLS秘密鍵ファイルのパス（PEM形式）

## 使用例

### 1. ブローカーを起動

```bash
go run mqtt-broker/main.go
```

### 2. 別のターミナルでクライアントを購読

```bash
go run mqtt-client/main.go -action subscribe -topic test/topic
```

### 3. 別のターミナルでメッセージを送信

```bash
go run mqtt-client/main.go -action publish -topic test/topic -message "Hello from MQTT"
```

## TLS接続の使用例

### 1. TLS対応ブローカーを起動

```bash
go run mqtt-broker/main.go \
  -tls-port 8883 \
  -cert mqtt-broker/certs/server-cert.pem \
  -key mqtt-broker/certs/server-key.pem
```

### 2. クライアントでTLS接続して購読

CA証明書を自動検出する場合:

```bash
go run mqtt-client/main.go \
  -action subscribe \
  -topic test/topic \
  -broker tls://localhost:8883
```

明示的にCA証明書を指定する場合:

```bash
go run mqtt-client/main.go \
  -action subscribe \
  -topic test/topic \
  -broker tls://localhost:8883 \
  -ca-cert mqtt-broker/certs/ca-cert.pem
```

### 3. クライアントでTLS接続してメッセージを送信

```bash
go run mqtt-client/main.go \
  -action publish \
  -topic test/topic \
  -message "Hello from TLS MQTT" \
  -broker tls://localhost:8883
```

### 4. 両方のアクションを実行（購読と送信）

```bash
go run mqtt-client/main.go \
  -action both \
  -topic test/topic \
  -message "Test message via TLS" \
  -broker tls://localhost:8883
```

## 証明書

`certs/`ディレクトリに以下の証明書ファイルが含まれています:

- `server-cert.pem`: サーバ証明書（自己署名）
- `server-key.pem`: サーバ秘密鍵
- `ca-cert.pem`: CA証明書（テスト用）
- `ca-key.pem`: CA秘密鍵（テスト用）

これらの証明書はテスト・開発環境用の自己署名証明書です。証明書の詳細:

- **有効期限**: 365日
- **CN**: localhost
- **Subject Alternative Names**: localhost, *.localhost, 127.0.0.1, ::1

### 証明書の再生成

証明書を再生成する場合:

```bash
cd mqtt-broker/certs
# サーバ証明書の生成
openssl req -x509 -newkey rsa:2048 -keyout server-key.pem -out server-cert.pem \
  -days 365 -nodes \
  -subj "/C=JP/ST=Tokyo/L=Tokyo/O=MQTT Broker/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,DNS:*.localhost,IP:127.0.0.1,IP:::1"

# CA証明書の生成
openssl req -x509 -newkey rsa:2048 -keyout ca-key.pem -out ca-cert.pem \
  -days 365 -nodes \
  -subj "/C=JP/ST=Tokyo/L=Tokyo/O=MQTT CA/CN=MQTT Test CA"
```

## 注意事項

このブローカーは教育目的とシンプルな使用ケース向けに設計されています。本番環境で使用する場合は、以下の機能が不足していることに注意してください:

- 永続化（メッセージの保存）
- 認証・認可
- QoS 2の完全サポート
- セッション保持
- Willメッセージの配信
- リテンションメッセージ

本番環境では、MosquittoやEclipse Honoなどの本格的なMQTTブローカーの使用を推奨します。

