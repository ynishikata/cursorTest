package main

import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"golang.org/x/crypto/ocsp"
)

var (
	broker     = flag.String("broker", "tcp://localhost:1883", "MQTT broker URL")
	clientID   = flag.String("client-id", "mqtt-client", "Client ID")
	username   = flag.String("username", "", "Username")
	password   = flag.String("password", "", "Password")
	topic      = flag.String("topic", "test/topic", "MQTT topic")
	action     = flag.String("action", "subscribe", "Action: publish, subscribe, or both")
	message    = flag.String("message", "Hello MQTT", "Message to publish")
	qos        = flag.Int("qos", 0, "Quality of Service (0, 1, or 2)")
	caCert     = flag.String("ca-cert", "", "CA certificate file path (PEM format). If not specified, will try to find mqtt-broker/certs/ca-cert.pem automatically")
	clientCert = flag.String("client-cert", "", "Client certificate file path (PEM format)")
	clientKey  = flag.String("client-key", "", "Client private key file path (PEM format)")
	skipVerify = flag.Bool("skip-verify", false, "Skip certificate verification (not recommended)")
	checkOCSP  = flag.Bool("check-ocsp", true, "Enable OCSP certificate revocation check")
)

var messagePubHandler mqtt.MessageHandler = func(client mqtt.Client, msg mqtt.Message) {
	fmt.Printf("[%s] Received message: %s\n", msg.Topic(), string(msg.Payload()))
	os.Stdout.Sync()
}

var connectHandler mqtt.OnConnectHandler = func(client mqtt.Client) {
	fmt.Println("Connected to MQTT broker")
}

var connectLostHandler mqtt.ConnectionLostHandler = func(client mqtt.Client, err error) {
	fmt.Printf("Connection lost: %v\n", err)
}

func findDefaultCACert() string {
	// Try to find the default CA certificate in the project
	possiblePaths := []string{
		"mqtt-broker/certs/ca-cert.pem",
		"../mqtt-broker/certs/ca-cert.pem",
		"./mqtt-broker/certs/ca-cert.pem",
	}

	for _, path := range possiblePaths {
		if absPath, err := filepath.Abs(path); err == nil {
			if _, err := os.Stat(absPath); err == nil {
				return absPath
			}
		}
	}
	return ""
}

func createTLSConfig() (*tls.Config, error) {
	tlsConfig := &tls.Config{
		InsecureSkipVerify: *skipVerify,
	}

	// Determine CA certificate path
	caCertPath := *caCert
	if caCertPath == "" {
		// Try to find default CA certificate
		if defaultPath := findDefaultCACert(); defaultPath != "" {
			caCertPath = defaultPath
			fmt.Printf("Using default CA certificate: %s\n", caCertPath)
		}
	}

	// Load CA certificate if provided or found
	if caCertPath != "" {
		caCertPEM, err := ioutil.ReadFile(caCertPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read CA certificate: %v", err)
		}

		caCertPool := x509.NewCertPool()
		if !caCertPool.AppendCertsFromPEM(caCertPEM) {
			return nil, fmt.Errorf("failed to parse CA certificate")
		}
		tlsConfig.RootCAs = caCertPool
		fmt.Printf("Loaded CA certificate from: %s\n", caCertPath)
	} else if !*skipVerify {
		// Warn if no CA cert and verification is enabled
		fmt.Println("Warning: No CA certificate specified and certificate verification is enabled. Connection may fail.")
	}

	// Load client certificate and key if provided
	if *clientCert != "" && *clientKey != "" {
		cert, err := tls.LoadX509KeyPair(*clientCert, *clientKey)
		if err != nil {
			return nil, fmt.Errorf("failed to load client certificate: %v", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}

	// OCSP verification
	if *checkOCSP && !*skipVerify {
		tlsConfig.VerifyPeerCertificate = func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
			if len(verifiedChains) == 0 || len(verifiedChains[0]) == 0 {
				return fmt.Errorf("no verified certificate chain")
			}

			serverCert := verifiedChains[0][0]

			// Check if OCSP is available
			if len(serverCert.OCSPServer) > 0 {
				ocspReq, err := ocsp.CreateRequest(serverCert, verifiedChains[0][1], nil)
				if err != nil {
					return fmt.Errorf("failed to create OCSP request: %v", err)
				}

				resp, err := ocsp.ParseResponse(ocspReq, nil)
				if err != nil {
					// If OCSP request fails, log warning but don't fail connection
					fmt.Printf("Warning: OCSP check failed: %v\n", err)
					return nil
				}

				if resp.Status != ocsp.Good {
					return fmt.Errorf("certificate revoked or invalid (OCSP status: %d)", resp.Status)
				}

				fmt.Println("OCSP check passed: certificate is valid")
			}

			return nil
		}
	}

	return tlsConfig, nil
}

func main() {
	flag.Parse()

	opts := mqtt.NewClientOptions()

	// Configure TLS if using TLS/SSL (must be done before AddBroker)
	isTLS := strings.HasPrefix(*broker, "tls://") || strings.HasPrefix(*broker, "ssl://")
	if isTLS {
		tlsConfig, err := createTLSConfig()
		if err != nil {
			log.Fatalf("Failed to create TLS config: %v", err)
		}
		opts.SetTLSConfig(tlsConfig)
	}

	opts.AddBroker(*broker)
	opts.SetClientID(*clientID)
	// Set default message handler (used when no specific handler is provided in Subscribe)
	opts.SetDefaultPublishHandler(messagePubHandler)
	opts.OnConnect = connectHandler
	opts.OnConnectionLost = connectLostHandler
	// Keep connection alive
	opts.SetKeepAlive(60 * time.Second)
	opts.SetPingTimeout(10 * time.Second)

	if *username != "" {
		opts.SetUsername(*username)
	}
	if *password != "" {
		opts.SetPassword(*password)
	}

	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		log.Fatalf("Failed to connect to broker: %v", token.Error())
	}

	// Handle subscribe action
	if *action == "subscribe" || *action == "both" {
		// Use explicit message handler for subscribe
		messageHandler := func(client mqtt.Client, msg mqtt.Message) {
			fmt.Printf("[%s] Received message: %s\n", msg.Topic(), string(msg.Payload()))
			// Flush output to ensure message is displayed immediately
			os.Stdout.Sync()
		}

		if token := client.Subscribe(*topic, byte(*qos), messageHandler); token.Wait() && token.Error() != nil {
			log.Fatalf("Failed to subscribe: %v", token.Error())
		}
		fmt.Printf("Subscribed to topic: %s (waiting for messages...)\n", *topic)
		os.Stdout.Sync()
	}

	// Handle publish action
	if *action == "publish" || *action == "both" {
		token := client.Publish(*topic, byte(*qos), false, *message)
		token.Wait()
		if token.Error() != nil {
			log.Fatalf("Failed to publish: %v", token.Error())
		}
		fmt.Printf("Published message to topic %s: %s\n", *topic, *message)
	}

	// Wait for interrupt signal
	if *action == "subscribe" || *action == "both" {
		// Keep the connection alive and wait for messages
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		fmt.Println("\nDisconnecting...")
		client.Disconnect(250)
	} else {
		// For publish-only, wait a bit then disconnect
		time.Sleep(1 * time.Second)
		client.Disconnect(250)
	}
}
