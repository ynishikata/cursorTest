# MQTT Client for Go

Go言語でMQTTのpublish（送信）とsubscribe（購読）ができるプログラムです。

## 機能

- **Publish**: MQTTブローカーにメッセージを送信
- **Subscribe**: MQTTトピックを購読してメッセージを受信
- **Both**: 購読と送信の両方を実行
- **TLS/SSL対応**: セキュアな接続をサポート
- **証明書失効確認**: OCSP（Online Certificate Status Protocol）によるサーバ証明書の失効確認

## インストール

```bash
go mod download
```

## 使用方法

### Subscribe（購読）

```bash
go run mqtt-client/main.go -action subscribe -topic test/topic
```

### Publish（送信）

```bash
go run mqtt-client/main.go -action publish -topic test/topic -message "Hello MQTT"
```

### 両方実行

```bash
go run mqtt-client/main.go -action both -topic test/topic -message "Hello MQTT"
```

## オプション

- `-broker`: MQTTブローカーURL（デフォルト: `tcp://localhost:1883`）
- `-client-id`: クライアントID（デフォルト: `mqtt-client`）
- `-username`: ユーザー名（オプション）
- `-password`: パスワード（オプション）
- `-topic`: MQTTトピック（デフォルト: `test/topic`）
- `-action`: 実行するアクション（`publish`, `subscribe`, `both`）（デフォルト: `subscribe`）
- `-message`: 送信するメッセージ（デフォルト: `Hello MQTT`）
- `-qos`: Quality of Service（0, 1, または 2）（デフォルト: 0）
- `-ca-cert`: CA証明書ファイルのパス（PEM形式）。指定しない場合、`mqtt-broker/certs/ca-cert.pem`を自動的に検索します
- `-client-cert`: クライアント証明書ファイルのパス（PEM形式）
- `-client-key`: クライアント秘密鍵ファイルのパス（PEM形式）
- `-skip-verify`: 証明書検証をスキップ（非推奨）
- `-check-ocsp`: OCSPによる証明書失効確認を有効化（デフォルト: `true`）

## 例

### リモートブローカーに接続

```bash
go run mqtt-client/main.go -broker tcp://broker.example.com:1883 -action subscribe -topic sensors/temperature
```

### 認証付きブローカーに接続

```bash
go run mqtt-client/main.go -broker tcp://broker.example.com:1883 -username user -password pass -action publish -topic alerts -message "Alert message"
```

### QoS 1でメッセージを送信

```bash
go run mqtt-client/main.go -action publish -topic important/messages -message "Important message" -qos 1
```

### TLS/SSL接続（証明書失効確認付き）

明示的にCA証明書を指定する場合:

```bash
go run mqtt-client/main.go -broker tls://localhost:8883 -ca-cert mqtt-broker/certs/ca-cert.pem -action subscribe -topic secure/topic
```

デフォルトのCA証明書を使用する場合（自動検出）:

```bash
go run mqtt-client/main.go -broker tls://localhost:8883 -action subscribe -topic secure/topic
```

クライアントは自動的に`mqtt-broker/certs/ca-cert.pem`を探して使用します。

### クライアント証明書認証付きTLS接続

```bash
go run mqtt-client/main.go -broker tls://broker.example.com:8883 \
  -ca-cert ca-cert.pem \
  -client-cert client-cert.pem \
  -client-key client-key.pem \
  -action publish \
  -topic secure/messages \
  -message "Secure message"
```

### OCSP失効確認を無効化（非推奨）

```bash
go run mqtt-client/main.go -broker tls://broker.example.com:8883 -ca-cert ca-cert.pem -check-ocsp=false -action subscribe -topic test/topic
```

## TLS設定と証明書失効確認

このプログラムは、TLS接続時にサーバ証明書の失効確認を自動的に実行します。

### OCSP（Online Certificate Status Protocol）

- デフォルトで有効（`-check-ocsp=true`）
- サーバ証明書にOCSPサーバー情報が含まれている場合、自動的に失効確認を実行
- 証明書が失効している場合、接続を拒否します

### 証明書ファイル

- **CA証明書**: 信頼するルートCA証明書（PEM形式）
  - `-ca-cert`で明示的に指定可能
  - 指定しない場合、`mqtt-broker/certs/ca-cert.pem`を自動的に検索
- **クライアント証明書**: クライアント認証用の証明書（PEM形式）
- **クライアント秘密鍵**: クライアント証明書に対応する秘密鍵（PEM形式）

### デフォルトCA証明書の自動検出

クライアントは、`-ca-cert`が指定されていない場合、以下のパスからCA証明書を自動的に検索します:

1. `mqtt-broker/certs/ca-cert.pem`
2. `../mqtt-broker/certs/ca-cert.pem`
3. `./mqtt-broker/certs/ca-cert.pem`

見つかった場合は自動的に使用され、メッセージが表示されます。

### セキュリティのベストプラクティス

1. **証明書検証をスキップしない**: `-skip-verify`フラグは開発・テスト環境でのみ使用
2. **OCSP確認を有効化**: デフォルトで有効になっていますが、明示的に`-check-ocsp=true`を指定することを推奨
3. **適切なCA証明書を使用**: 信頼できるCA証明書を`-ca-cert`で指定

