package main

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"io"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

type Message struct {
	ID        string                 `json:"id"`
	Topic     string                 `json:"topic"`
	Payload   map[string]interface{} `json:"payload"`
	Timestamp time.Time              `json:"timestamp"`
}

type Subscriber struct {
	ID      string
	Topic   string
	Channel chan Message
}

type MessageBroker struct {
	subscribers map[string][]*Subscriber
	messages    []Message
	mu          sync.RWMutex
}

var broker *MessageBroker

func init() {
	broker = &MessageBroker{
		subscribers: make(map[string][]*Subscriber),
		messages:    make([]Message, 0),
	}
}

func main() {
	router := gin.Default()

	router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	router.Use(func(c *gin.Context) {
		if c.Request.URL.Path != "/health" {
			start := time.Now()
			method := c.Request.Method
			path := c.Request.URL.Path
			clientIP := c.ClientIP()
			
			log.Printf("🔵 [REQUEST] %s %s from %s", method, path, clientIP)
			
			c.Next()
			
			duration := time.Since(start)
			status := c.Writer.Status()
			log.Printf("🟢 [RESPONSE] %s %s → Status: %d | Duration: %v", method, path, status, duration)
		} else {
			c.Next()
		}
	})

	router.GET("/health", healthCheck)
	router.POST("/publish", publishMessage)
	router.POST("/subscribe", subscribeToTopic)
	router.GET("/messages/:topic", getMessages)
	router.GET("/topics", getTopics)

	log.Println("🚀 Message Broker started on :8080")
	log.Println("📡 Endpoints:")
	log.Println("   - POST   /publish         - Publish message to topic")
	log.Println("   - POST   /subscribe       - Subscribe to topic (SSE)")
	log.Println("   - GET    /messages/:topic - Get messages for topic")
	log.Println("   - GET    /topics          - List all topics")
	log.Println("   - GET    /health          - Health check")
	router.Run(":8080")
}

func healthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func publishMessage(c *gin.Context) {
	clientIP := c.ClientIP()
	log.Printf("📨 [PUBLISH] Request from: %s", clientIP)

	var msg Message
	if err := c.BindJSON(&msg); err != nil {
		log.Printf("❌ [PUBLISH] Failed to parse JSON from %s: %v", clientIP, err)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	msg.ID = generateID()
	msg.Timestamp = time.Now()

	broker.mu.Lock()
	broker.messages = append(broker.messages, msg)
	subscribers := broker.subscribers[msg.Topic]
	subscriberCount := len(subscribers)
	totalMessages := len(broker.messages)
	broker.mu.Unlock()

	log.Printf("✅ [PUBLISH] Message ID: %s | Topic: '%s' | From: %s", msg.ID, msg.Topic, clientIP)
	log.Printf("📊 [STATS] Total messages: %d | Subscribers for '%s': %d", totalMessages, msg.Topic, subscriberCount)
	
	if msg.Topic == "grades" {
		eventType := msg.Payload["type"]
		gradeID := msg.Payload["grade_id"]
		studentID := msg.Payload["student_id"]
		log.Printf("🎓 [GRADE EVENT] Type: %v | Grade ID: %v | Student ID: %v", eventType, gradeID, studentID)
	}

	sentCount := 0
	for _, sub := range subscribers {
		select {
		case sub.Channel <- msg:
			sentCount++
		default:
			log.Printf("⚠️  [PUBLISH] Subscriber %s channel is full, skipping message", sub.ID)
		}
	}

	if subscriberCount > 0 {
		log.Printf("📤 [PUBLISH] Sent to %d/%d subscribers", sentCount, subscriberCount)
	} else {
		log.Printf("💾 [PUBLISH] No active subscribers for topic '%s', message stored for polling", msg.Topic)
	}

	c.JSON(http.StatusOK, gin.H{"message": "published", "id": msg.ID})
}

func subscribeToTopic(c *gin.Context) {
	clientIP := c.ClientIP()
	
	var req struct {
		Topic string `json:"topic"`
	}
	if err := c.BindJSON(&req); err != nil {
		log.Printf("❌ [SUBSCRIBE] Failed to parse JSON from %s: %v", clientIP, err)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	sub := &Subscriber{
		ID:      generateID(),
		Topic:   req.Topic,
		Channel: make(chan Message, 100),
	}

	broker.mu.Lock()
	broker.subscribers[req.Topic] = append(broker.subscribers[req.Topic], sub)
	subscriberCount := len(broker.subscribers[req.Topic])
	broker.mu.Unlock()

	log.Printf("📥 [SUBSCRIBE] New subscriber ID: %s | Topic: '%s' | From: %s", sub.ID, req.Topic, clientIP)
	log.Printf("📊 [STATS] Total subscribers for '%s': %d", req.Topic, subscriberCount)

	c.Stream(func(w io.Writer) bool {
		select {
		case msg := <-sub.Channel:
			data, _ := json.Marshal(msg)
			c.SSEvent("message", string(data))
			return true
		case <-c.Request.Context().Done():
			return false
		}
	})
}

func getMessages(c *gin.Context) {
	topic := c.Param("topic")

	broker.mu.RLock()
	defer broker.mu.RUnlock()

	filtered := make([]Message, 0)
	for _, msg := range broker.messages {
		if msg.Topic == topic {
			filtered = append(filtered, msg)
		}
	}

	c.JSON(http.StatusOK, filtered)
}

func getTopics(c *gin.Context) {
	broker.mu.RLock()
	defer broker.mu.RUnlock()

	topics := make([]string, 0)
	for topic := range broker.subscribers {
		topics = append(topics, topic)
	}

	c.JSON(http.StatusOK, gin.H{"topics": topics})
}

func generateID() string {
	return time.Now().Format("20060102150405") + "-" + randomString(6)
}

func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[time.Now().UnixNano()%int64(len(letters))]
	}
	return string(b)
}
