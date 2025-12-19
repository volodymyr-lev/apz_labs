package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.17.0"
	"go.opentelemetry.io/otel/trace"
)

var (
	brokerURL string
	tracer    trace.Tracer
)

type GradeEvent struct {
	Type        string    `json:"type"`
	GradeID     uint      `json:"grade_id"`
	StudentID   uint      `json:"student_id"`
	StudentName string    `json:"student_name"`
	Subject     string    `json:"subject"`
	Grade       int       `json:"grade"`
	Date        time.Time `json:"date"`
	TeacherID   uint      `json:"teacher_id"`
	Timestamp   time.Time `json:"timestamp"`
}

type Notification struct {
	ID        uint      `json:"id"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
	Read      bool      `json:"read"`
}

var notifications []Notification
var notificationID uint = 1
var processedMessages = make(map[string]bool)

func main() {
	brokerURL = os.Getenv("BROKER_URL")
	if brokerURL == "" {
		brokerURL = "http://localhost:8080"
	}

	shutdown := initTracer()
	defer shutdown()

	tracer = otel.Tracer("notification-service")

	go subscribeToEvents()

	router := gin.Default()

	router.Use(otelgin.Middleware("notification-service"))

	router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	router.GET("/health", healthCheck)
	router.GET("/notifications", getNotifications)
	router.PUT("/notifications/:id/read", markAsRead)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8004"
	}

	log.Printf("Notification Service started on :%s", port)
	router.Run(":" + port)
}

func initTracer() func() {
	ctx := context.Background()

	jaegerEndpoint := os.Getenv("JAEGER_ENDPOINT")
	if jaegerEndpoint == "" {
		jaegerEndpoint = "localhost:4318"
	}

	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpoint(jaegerEndpoint),
		otlptracehttp.WithInsecure(),
	)
	if err != nil {
		log.Printf("Failed to create trace exporter: %v", err)
		return func() {}
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName("notification-service"),
		)),
	)

	otel.SetTracerProvider(tp)

	return func() {
		if err := tp.Shutdown(ctx); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}
}

func healthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "notification-service"})
}

func subscribeToEvents() {
	log.Println("Starting to subscribe to events...")

	for {
		time.Sleep(2 * time.Second)
		
		ctx, span := tracer.Start(context.Background(), "pollEvents")
		
		url := fmt.Sprintf("%s/messages/grades", brokerURL)
		
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			span.RecordError(err)
			log.Printf("Failed to create request: %v", err)
			span.End()
			continue
		}

		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			span.RecordError(err)
			log.Printf("Failed to fetch messages: %v", err)
			span.End()
			continue
		}

		if resp.StatusCode == http.StatusOK {
			var messages []struct {
				ID        string                 `json:"id"`
				Topic     string                 `json:"topic"`
				Payload   map[string]interface{} `json:"payload"`
				Timestamp time.Time              `json:"timestamp"`
			}
			
			body, _ := io.ReadAll(resp.Body)
			if err := json.Unmarshal(body, &messages); err != nil {
				span.RecordError(err)
				log.Printf("Failed to unmarshal messages: %v", err)
			} else {
				for _, msg := range messages {
					if processedMessages[msg.ID] {
						continue
					}
					processedMessages[msg.ID] = true
					
					payloadJSON, _ := json.Marshal(msg.Payload)
					var event GradeEvent
					if err := json.Unmarshal(payloadJSON, &event); err == nil {
						handleEvent(ctx, event)
					}
				}
			}
		}

		resp.Body.Close()
		span.End()
	}
}

func handleEvent(ctx context.Context, event GradeEvent) {
	_, span := tracer.Start(ctx, "handleEvent")
	defer span.End()

	span.SetAttributes(
		attribute.String("event.type", event.Type),
		attribute.Int("grade.id", int(event.GradeID)),
		attribute.Int("student.id", int(event.StudentID)),
	)

	var message string
	switch event.Type {
	case "grade.created":
		message = fmt.Sprintf("Нова оцінка: %s отримав(ла) %d балів з предмету %s",
			event.StudentName, event.Grade, event.Subject)
	case "grade.updated":
		message = fmt.Sprintf("Оцінку оновлено: %s, предмет %s, оцінка %d",
			event.StudentName, event.Subject, event.Grade)
	case "grade.deleted":
		message = fmt.Sprintf("Оцінку видалено: ID %d, студент %d",
			event.GradeID, event.StudentID)
	default:
		message = fmt.Sprintf("Невідома подія: %s", event.Type)
	}

	notification := Notification{
		ID:        notificationID,
		Type:      event.Type,
		Message:   message,
		Timestamp: time.Now(),
		Read:      false,
	}
	notificationID++

	notifications = append(notifications, notification)

	log.Printf("✅ [NOTIFICATION CREATED] Type: %s | ID: %d", event.Type, notification.ID)
	log.Printf("📝 [MESSAGE] %s", message)
	
	switch event.Type {
	case "grade.created":
		log.Printf("🎓 [GRADE RECEIVED] Student: %s | Subject: %s | Grade: %d | Grade ID: %d",
			event.StudentName, event.Subject, event.Grade, event.GradeID)
	case "grade.updated":
		log.Printf("📝 [GRADE UPDATED] Student: %s | Subject: %s | New Grade: %d | Grade ID: %d",
			event.StudentName, event.Subject, event.Grade, event.GradeID)
	case "grade.deleted":
		log.Printf("🗑️ [GRADE DELETED] Grade ID: %d | Student ID: %d", event.GradeID, event.StudentID)
	}

}

func getNotifications(c *gin.Context) {
	_, span := tracer.Start(c.Request.Context(), "getNotifications")
	defer span.End()

	start := 0
	if len(notifications) > 50 {
		start = len(notifications) - 50
	}

	c.JSON(http.StatusOK, notifications[start:])
}

func markAsRead(c *gin.Context) {
	id := c.Param("id")

	for i := range notifications {
		if fmt.Sprint(notifications[i].ID) == id {
			notifications[i].Read = true
			c.JSON(http.StatusOK, notifications[i])
			return
		}
	}

	c.JSON(http.StatusNotFound, gin.H{"error": "Notification not found"})
}
