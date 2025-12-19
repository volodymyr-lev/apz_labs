package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.17.0"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	db         *gorm.DB
	brokerURL  string
	tracer     trace.Tracer
	rabbitConn *amqp.Connection
	rabbitChan *amqp.Channel
)

type Grade struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	StudentID   uint      `gorm:"not null;index" json:"student_id"`
	StudentName string    `json:"student_name"`
	Subject     string    `gorm:"not null" json:"subject"`
	Grade       int       `gorm:"not null" json:"grade"`
	Date        time.Time `gorm:"not null" json:"date"`
	TeacherID   uint      `gorm:"not null" json:"teacher_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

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

type BrokerMessage struct {
	Topic   string      `json:"topic"`
	Payload interface{} `json:"payload"`
}

func main() {
	brokerURL = os.Getenv("BROKER_URL")
	if brokerURL == "" {
		brokerURL = "http://localhost:8080"
	}

	initDB()

	initRabbitMQ()
	defer func() {
		if rabbitChan != nil {
			rabbitChan.Close()
		}
		if rabbitConn != nil {
			rabbitConn.Close()
		}
	}()

	shutdown := initTracer()
	defer shutdown()

	tracer = otel.Tracer("grades-service-event")

	router := gin.Default()

	router.Use(otelgin.Middleware("grades-service-event"))

	router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	router.GET("/health", healthCheck)
	router.GET("/grades", getGrades)
	router.GET("/grades/:id", getGrade)
	router.POST("/grades", createGrade) // Event-driven підхід
	router.PUT("/grades/:id", updateGrade)
	router.DELETE("/grades/:id", deleteGrade)
	router.GET("/stats/student/:id", getStudentStats)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8003"
	}

	log.Printf("Grades Service (EVENT-DRIVEN) started on :%s", port)
	router.Run(":" + port)
}

func initDB() {
	dbHost := os.Getenv("DB_HOST")
	dbPort := os.Getenv("DB_PORT")
	dbUser := os.Getenv("DB_USER")
	dbPassword := os.Getenv("DB_PASSWORD")
	dbName := os.Getenv("DB_NAME")

	if dbHost == "" {
		dbHost = "localhost"
	}
	if dbPort == "" {
		dbPort = "5432"
	}

	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=Europe/Kiev",
		dbHost, dbUser, dbPassword, dbName, dbPort)

	var err error
	db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	if err := db.AutoMigrate(&Grade{}); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}

	log.Println("Database initialized successfully")
}

func initRabbitMQ() {
	host := os.Getenv("RABBITMQ_HOST")
	port := os.Getenv("RABBITMQ_PORT")
	user := os.Getenv("RABBITMQ_USER")
	password := os.Getenv("RABBITMQ_PASSWORD")

	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "5672"
	}
	if user == "" {
		user = "guest"
	}
	if password == "" {
		password = "guest"
	}

	rabbitURL := fmt.Sprintf("amqp://%s:%s@%s:%s/", user, password, host, port)

	var err error
	for i := 0; i < 10; i++ {
		rabbitConn, err = amqp.Dial(rabbitURL)
		if err == nil {
			break
		}
		log.Printf("Failed to connect to RabbitMQ (attempt %d/10): %v", i+1, err)
		time.Sleep(3 * time.Second)
	}

	if err != nil {
		log.Fatalf("Failed to connect to RabbitMQ after 10 attempts: %v", err)
	}

	rabbitChan, err = rabbitConn.Channel()
	if err != nil {
		log.Fatalf("Failed to open RabbitMQ channel: %v", err)
	}

	err = rabbitChan.ExchangeDeclare(
		"grades_events", // назва exchange
		"topic",         // тип: topic для маршрутизації по патернах
		true,            // durable: зберігається при рестарті
		false,           // auto-deleted
		false,           // internal
		false,           // no-wait
		nil,             // arguments
	)
	if err != nil {
		log.Fatalf("Failed to declare exchange: %v", err)
	}

	log.Println("RabbitMQ initialized successfully")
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
			semconv.ServiceName("grades-service-event"),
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
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "grades-service-event", "approach": "event-driven"})
}

func createGrade(c *gin.Context) {
	_, span := tracer.Start(c.Request.Context(), "createGrade")
	defer span.End()

	var grade Grade
	if err := c.BindJSON(&grade); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	grade.Date = time.Now()

	startDB := time.Now()
	if err := db.Create(&grade).Error; err != nil {
		span.RecordError(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create grade"})
		return
	}
	dbDuration := time.Since(startDB)

	startPublish := time.Now()
	event := GradeEvent{
		Type:        "grade.created",
		GradeID:     grade.ID,
		StudentID:   grade.StudentID,
		StudentName: grade.StudentName,
		Subject:     grade.Subject,
		Grade:       grade.Grade,
		Date:        grade.Date,
		TeacherID:   grade.TeacherID,
		Timestamp:   time.Now(),
	}

	go publishEvent(context.Background(), event)
	publishDuration := time.Since(startPublish)

	span.SetAttributes(
		attribute.Int("grade.id", int(grade.ID)),
		attribute.Int("student.id", int(grade.StudentID)),
		attribute.Int("grade.value", grade.Grade),
		attribute.Int64("db.duration.ms", dbDuration.Milliseconds()),
		attribute.Int64("publish.duration.ms", publishDuration.Milliseconds()),
	)

	log.Printf("[EVENT-DRIVEN] Grade created: %d for student %d, DB took %v, publish initiated %v",
		grade.ID, grade.StudentID, dbDuration, publishDuration)

	c.JSON(http.StatusCreated, grade)
}

func publishEvent(ctx context.Context, event GradeEvent) {
	_, span := tracer.Start(ctx, "publishEvent")
	defer span.End()

	if rabbitChan != nil {
		publishToRabbitMQ(ctx, event, span)
	}

	publishToCustomBroker(ctx, event, span)
}

func publishToRabbitMQ(ctx context.Context, event GradeEvent, span trace.Span) {
	data, err := json.Marshal(event)
	if err != nil {
		span.RecordError(err)
		log.Printf("Failed to marshal event for RabbitMQ: %v", err)
		return
	}

	routingKey := event.Type // grade.created, grade.updated, grade.deleted

	err = rabbitChan.PublishWithContext(
		ctx,
		"grades_events", // exchange
		routingKey,      // routing key
		false,           // mandatory
		false,           // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			Body:         data,
			DeliveryMode: amqp.Persistent, // зберігати повідомлення на диску
			Timestamp:    time.Now(),
		},
	)

	if err != nil {
		span.RecordError(err)
		log.Printf("Failed to publish event to RabbitMQ: %v", err)
		return
	}

	span.SetAttributes(attribute.String("rabbitmq.routing_key", routingKey))
	log.Printf("Event published to RabbitMQ successfully: %s (routing: %s)", event.Type, routingKey)
}

func publishToCustomBroker(ctx context.Context, event GradeEvent, span trace.Span) {
	message := BrokerMessage{
		Topic:   "grades",
		Payload: event,
	}

	data, err := json.Marshal(message)
	if err != nil {
		span.RecordError(err)
		log.Printf("Failed to marshal event: %v", err)
		return
	}

	url := fmt.Sprintf("%s/publish", brokerURL)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(data))
	if err != nil {
		span.RecordError(err)
		log.Printf("Failed to create request: %v", err)
		return
	}

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		span.RecordError(err)
		log.Printf("Failed to publish event to custom broker: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		log.Printf("Failed to publish event to custom broker, status: %d", resp.StatusCode)
		return
	}

	log.Printf("Event published to custom broker successfully: %s", event.Type)
}

func getGrades(c *gin.Context) {
	_, span := tracer.Start(c.Request.Context(), "getGrades")
	defer span.End()

	var grades []Grade
	query := db.Model(&Grade{})

	if studentID := c.Query("student_id"); studentID != "" {
		query = query.Where("student_id = ?", studentID)
	}

	if subject := c.Query("subject"); subject != "" {
		query = query.Where("subject = ?", subject)
	}

	if err := query.Order("date DESC").Find(&grades).Error; err != nil {
		span.RecordError(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not fetch grades"})
		return
	}

	c.JSON(http.StatusOK, grades)
}

func getGrade(c *gin.Context) {
	_, span := tracer.Start(c.Request.Context(), "getGrade")
	defer span.End()

	id := c.Param("id")

	var grade Grade
	if err := db.First(&grade, id).Error; err != nil {
		span.RecordError(err)
		c.JSON(http.StatusNotFound, gin.H{"error": "Grade not found"})
		return
	}

	c.JSON(http.StatusOK, grade)
}

func updateGrade(c *gin.Context) {
	id := c.Param("id")

	var grade Grade
	if err := db.First(&grade, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Grade not found"})
		return
	}

	var updateData map[string]interface{}
	if err := c.ShouldBindJSON(&updateData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := db.Model(&grade).Updates(updateData).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not update grade"})
		return
	}

	go publishEvent(context.Background(), GradeEvent{
		Type:        "grade.updated",
		GradeID:     grade.ID,
		StudentID:   grade.StudentID,
		StudentName: grade.StudentName,
		Subject:     grade.Subject,
		Grade:       grade.Grade,
		Date:        grade.Date,
		TeacherID:   grade.TeacherID,
		Timestamp:   time.Now(),
	})

	c.JSON(http.StatusOK, grade)
}

func deleteGrade(c *gin.Context) {
	id := c.Param("id")

	var grade Grade
	if err := db.First(&grade, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Grade not found"})
		return
	}

	if err := db.Delete(&grade).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not delete grade"})
		return
	}

	go publishEvent(context.Background(), GradeEvent{
		Type:      "grade.deleted",
		GradeID:   grade.ID,
		StudentID: grade.StudentID,
		Timestamp: time.Now(),
	})

	c.JSON(http.StatusOK, gin.H{"message": "Grade deleted successfully"})
}

func getStudentStats(c *gin.Context) {
	_, span := tracer.Start(c.Request.Context(), "getStudentStats")
	defer span.End()

	studentID := c.Param("id")

	var grades []Grade
	if err := db.Where("student_id = ?", studentID).Find(&grades).Error; err != nil {
		span.RecordError(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not fetch grades"})
		return
	}

	var total, count int
	for _, grade := range grades {
		total += grade.Grade
		count++
	}

	average := 0.0
	if count > 0 {
		average = float64(total) / float64(count)
	}

	c.JSON(http.StatusOK, gin.H{
		"student_id": studentID,
		"grades":     grades,
		"average":    average,
		"count":      count,
	})
}
