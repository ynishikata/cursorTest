package main

import (
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

var (
	port      = flag.Int("port", 1883, "Port to listen on")
	host      = flag.String("host", "0.0.0.0", "Host to bind to")
	tlsPort   = flag.Int("tls-port", 8883, "TLS port to listen on (0 to disable)")
	certFile  = flag.String("cert", "", "TLS certificate file (PEM format)")
	keyFile   = flag.String("key", "", "TLS private key file (PEM format)")
)

// Message represents an MQTT message
type Message struct {
	Topic   string
	Payload []byte
	QoS     byte
}

// Client represents an MQTT client connection
type Client struct {
	ID       string
	Conn     net.Conn
	Subs     map[string]byte // topic -> QoS
	WillMsg  *Message
	KeepAlive time.Duration
	LastPing  time.Time
	mu       sync.RWMutex
}

// Broker represents the MQTT broker
type Broker struct {
	clients    map[string]*Client
	topics     map[string]map[string]*Client // topic -> clientID -> client
	mu         sync.RWMutex
	msgChan    chan *Message
}

func NewBroker() *Broker {
	return &Broker{
		clients: make(map[string]*Client),
		topics:  make(map[string]map[string]*Client),
		msgChan: make(chan *Message, 100),
	}
}

func (b *Broker) addClient(client *Client) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.clients[client.ID] = client
	fmt.Printf("Client connected: %s\n", client.ID)
}

func (b *Broker) removeClient(clientID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	
	client, exists := b.clients[clientID]
	if !exists {
		return
	}

	// Remove client from all topics
	for topic := range client.Subs {
		if topicClients, ok := b.topics[topic]; ok {
			delete(topicClients, clientID)
			if len(topicClients) == 0 {
				delete(b.topics, topic)
			}
		}
	}

	delete(b.clients, clientID)
	client.Conn.Close()
	fmt.Printf("Client disconnected: %s\n", clientID)
}

func (b *Broker) subscribe(clientID, topic string, qos byte) {
	b.mu.Lock()
	defer b.mu.Unlock()

	client, exists := b.clients[clientID]
	if !exists {
		return
	}

	client.mu.Lock()
	client.Subs[topic] = qos
	client.mu.Unlock()

	if b.topics[topic] == nil {
		b.topics[topic] = make(map[string]*Client)
	}
	b.topics[topic][clientID] = client
	fmt.Printf("Client %s subscribed to topic: %s (QoS: %d)\n", clientID, topic, qos)
}

func (b *Broker) unsubscribe(clientID, topic string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	client, exists := b.clients[clientID]
	if !exists {
		return
	}

	client.mu.Lock()
	delete(client.Subs, topic)
	client.mu.Unlock()

	if topicClients, ok := b.topics[topic]; ok {
		delete(topicClients, clientID)
		if len(topicClients) == 0 {
			delete(b.topics, topic)
		}
	}
	fmt.Printf("Client %s unsubscribed from topic: %s\n", clientID, topic)
}

func (b *Broker) publish(msg *Message) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	topicClients, exists := b.topics[msg.Topic]
	if !exists {
		return
	}

	// Also check wildcard subscriptions
	for topic, clients := range b.topics {
		if matchTopic(topic, msg.Topic) {
			for _, client := range clients {
				if _, ok := topicClients[client.ID]; !ok {
					topicClients[client.ID] = client
				}
			}
		}
	}

	// Send message to all subscribers
	for _, client := range topicClients {
		go b.sendMessage(client, msg)
	}
}

func matchTopic(subTopic, pubTopic string) bool {
	// Simple wildcard matching: + matches single level, # matches multiple levels
	if subTopic == pubTopic {
		return true
	}
	
	subParts := splitTopic(subTopic)
	pubParts := splitTopic(pubTopic)
	
	if len(subParts) == 0 || len(pubParts) == 0 {
		return false
	}

	// Check for # wildcard
	if subParts[0] == "#" {
		return true
	}

	// Check for + wildcard
	if len(subParts) == len(pubParts) {
		for i := range subParts {
			if subParts[i] != "+" && subParts[i] != pubParts[i] {
				return false
			}
		}
		return true
	}

	return false
}

func splitTopic(topic string) []string {
	var parts []string
	part := ""
	for _, c := range topic {
		if c == '/' {
			if part != "" {
				parts = append(parts, part)
				part = ""
			}
		} else {
			part += string(c)
		}
	}
	if part != "" {
		parts = append(parts, part)
	}
	return parts
}

func (b *Broker) sendMessage(client *Client, msg *Message) {
	client.mu.RLock()
	qos, subscribed := client.Subs[msg.Topic]
	client.mu.RUnlock()

	if !subscribed {
		return
	}

	// Simple MQTT PUBLISH packet (simplified implementation)
	packet := buildPublishPacket(msg.Topic, msg.Payload, qos)
	_, err := client.Conn.Write(packet)
	if err != nil {
		fmt.Printf("Error sending message to client %s: %v\n", client.ID, err)
	}
}

func buildPublishPacket(topic string, payload []byte, qos byte) []byte {
	topicLen := len(topic)
	payloadLen := len(payload)
	
	// Fixed header: Message type (3 = PUBLISH), DUP=0, QoS, RETAIN=0
	fixedHeader := byte(0x30 | (qos << 1))
	
	// Remaining length
	remainingLen := 2 + topicLen + payloadLen
	if qos > 0 {
		remainingLen += 2 // Message ID for QoS > 0
	}
	
	var remainingLenBytes []byte
	x := remainingLen
	for {
		encoded := byte(x % 128)
		x /= 128
		if x > 0 {
			encoded |= 0x80
		}
		remainingLenBytes = append(remainingLenBytes, encoded)
		if x == 0 {
			break
		}
	}
	
	packet := []byte{fixedHeader}
	packet = append(packet, remainingLenBytes...)
	
	// Topic length (2 bytes, big-endian)
	packet = append(packet, byte(topicLen>>8), byte(topicLen&0xFF))
	packet = append(packet, []byte(topic)...)
	
	// Message ID for QoS > 0 (simplified, using 1)
	if qos > 0 {
		packet = append(packet, 0x00, 0x01)
	}
	
	// Payload
	packet = append(packet, payload...)
	
	return packet
}

func (b *Broker) handleClient(conn net.Conn) {
	defer conn.Close()

	// Read CONNECT packet (simplified)
	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil {
		return
	}

	// Parse CONNECT packet (very simplified)
	if n < 10 || buf[0] != 0x10 {
		return
	}

	// Extract client ID (simplified parsing)
	protocolNameLen := int(buf[2])<<8 | int(buf[3])
	offset := 4 + protocolNameLen + 1 // protocol name + protocol level
	
	// Connect flags (read but not used in this simplified implementation)
	_ = buf[offset] // connectFlags
	offset++
	
	// Keep alive
	keepAlive := time.Duration(int(buf[offset])<<8|int(buf[offset+1])) * time.Second
	offset += 2
	
	// Client ID length
	clientIDLen := int(buf[offset])<<8 | int(buf[offset+1])
	offset += 2
	
	if offset+clientIDLen > n {
		return
	}
	
	clientID := string(buf[offset : offset+clientIDLen])
	
	// Create client
	client := &Client{
		ID:        clientID,
		Conn:      conn,
		Subs:      make(map[string]byte),
		KeepAlive: keepAlive,
		LastPing:  time.Now(),
	}
	
	b.addClient(client)
	defer b.removeClient(clientID)
	
	// Send CONNACK
	connack := []byte{0x20, 0x02, 0x00, 0x00} // CONNACK, remaining length 2, session present 0, return code 0
	conn.Write(connack)
	
	// Handle messages
	for {
		conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		n, err := conn.Read(buf)
		if err != nil {
			return
		}
		
		if n == 0 {
			continue
		}
		
		msgType := (buf[0] >> 4) & 0x0F
		
		switch msgType {
		case 3: // PUBLISH
			b.handlePublish(client, buf[:n])
		case 8: // SUBSCRIBE
			b.handleSubscribe(client, buf[:n])
		case 10: // UNSUBSCRIBE
			b.handleUnsubscribe(client, buf[:n])
		case 12: // PINGREQ
			// Send PINGRESP
			pingresp := []byte{0xD0, 0x00}
			conn.Write(pingresp)
			client.mu.Lock()
			client.LastPing = time.Now()
			client.mu.Unlock()
		case 14: // DISCONNECT
			return
		}
	}
}

func (b *Broker) handlePublish(client *Client, data []byte) {
	if len(data) < 4 {
		return
	}
	
	qos := (data[0] >> 1) & 0x03
	offset := 1
	
	// Parse remaining length
	multiplier := 1
	remainingLen := 0
	for {
		if offset >= len(data) {
			return
		}
		encoded := int(data[offset])
		remainingLen += (encoded & 0x7F) * multiplier
		multiplier *= 128
		offset++
		if (encoded & 0x80) == 0 {
			break
		}
	}
	
	// Topic length
	if offset+2 > len(data) {
		return
	}
	topicLen := int(data[offset])<<8 | int(data[offset+1])
	offset += 2
	
	// Topic
	if offset+topicLen > len(data) {
		return
	}
	topic := string(data[offset : offset+topicLen])
	offset += topicLen
	
	// Message ID for QoS > 0
	if qos > 0 {
		offset += 2
	}
	
	// Payload
	payload := data[offset:]
	
	msg := &Message{
		Topic:   topic,
		Payload: payload,
		QoS:     qos,
	}
	
	fmt.Printf("Received PUBLISH: topic=%s, payload=%s, from client=%s\n", topic, string(payload), client.ID)
	
	// Publish to subscribers
	b.publish(msg)
	
	// Send PUBACK for QoS 1
	if qos == 1 {
		puback := []byte{0x40, 0x02, 0x00, 0x01} // PUBACK, remaining length 2, message ID 1
		client.Conn.Write(puback)
	}
}

func (b *Broker) handleSubscribe(client *Client, data []byte) {
	if len(data) < 8 {
		return
	}
	
	offset := 1
	// Parse remaining length
	multiplier := 1
	remainingLen := 0
	for {
		if offset >= len(data) {
			return
		}
		encoded := int(data[offset])
		remainingLen += (encoded & 0x7F) * multiplier
		multiplier *= 128
		offset++
		if (encoded & 0x80) == 0 {
			break
		}
	}
	
	// Message ID
	if offset+2 > len(data) {
		return
	}
	messageID := data[offset : offset+2]
	offset += 2
	
	// Parse topics
	for offset < len(data) {
		if offset+2 > len(data) {
			break
		}
		topicLen := int(data[offset])<<8 | int(data[offset+1])
		offset += 2
		
		if offset+topicLen > len(data) {
			break
		}
		topic := string(data[offset : offset+topicLen])
		offset += topicLen
		
		if offset >= len(data) {
			break
		}
		qos := data[offset] & 0x03
		offset++
		
		b.subscribe(client.ID, topic, qos)
	}
	
	// Send SUBACK
	suback := []byte{0x90, 0x03} // SUBACK, remaining length 3
	suback = append(suback, messageID...)
	suback = append(suback, 0x00) // QoS granted
	client.Conn.Write(suback)
}

func (b *Broker) handleUnsubscribe(client *Client, data []byte) {
	// Similar to handleSubscribe but for unsubscribe
	offset := 1
	// Parse remaining length
	multiplier := 1
	for {
		if offset >= len(data) {
			return
		}
		encoded := int(data[offset])
		multiplier *= 128
		offset++
		if (encoded & 0x80) == 0 {
			break
		}
	}
	
	// Message ID
	if offset+2 > len(data) {
		return
	}
	messageID := data[offset : offset+2]
	offset += 2
	
	// Parse topics
	for offset < len(data) {
		if offset+2 > len(data) {
			break
		}
		topicLen := int(data[offset])<<8 | int(data[offset+1])
		offset += 2
		
		if offset+topicLen > len(data) {
			break
		}
		topic := string(data[offset : offset+topicLen])
		offset += topicLen
		
		b.unsubscribe(client.ID, topic)
	}
	
	// Send UNSUBACK
	unsuback := []byte{0xB0, 0x02} // UNSUBACK, remaining length 2
	unsuback = append(unsuback, messageID...)
	client.Conn.Write(unsuback)
}

func startTCPListener(broker *Broker, addr string) {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("Failed to start TCP broker: %v", err)
	}
	defer listener.Close()
	
	fmt.Printf("MQTT Broker (TCP) started on %s\n", addr)
	
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("Error accepting TCP connection: %v", err)
			continue
		}
		
		go broker.handleClient(conn)
	}
}

func startTLSListener(broker *Broker, addr string, certFile, keyFile string) {
	// Load certificate and key
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		log.Fatalf("Failed to load TLS certificate: %v", err)
	}
	
	config := &tls.Config{
		Certificates: []tls.Certificate{cert},
	}
	
	listener, err := tls.Listen("tcp", addr, config)
	if err != nil {
		log.Fatalf("Failed to start TLS broker: %v", err)
	}
	defer listener.Close()
	
	fmt.Printf("MQTT Broker (TLS) started on %s\n", addr)
	
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("Error accepting TLS connection: %v", err)
			continue
		}
		
		go broker.handleClient(conn)
	}
}

func main() {
	flag.Parse()

	broker := NewBroker()
	
	// Start TCP listener
	tcpAddr := fmt.Sprintf("%s:%d", *host, *port)
	go startTCPListener(broker, tcpAddr)
	
	// Start TLS listener if enabled
	if *tlsPort > 0 && *certFile != "" && *keyFile != "" {
		tlsAddr := fmt.Sprintf("%s:%d", *host, *tlsPort)
		go startTLSListener(broker, tlsAddr, *certFile, *keyFile)
	} else if *tlsPort > 0 {
		log.Println("Warning: TLS port specified but certificate/key not provided. TLS listener disabled.")
	}
	
	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	
	<-sigChan
	fmt.Println("\nShutting down broker...")
	os.Exit(0)
}

