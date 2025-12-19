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
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.17.0"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	db              *gorm.DB
	usersServiceURL string
	tracer          trace.Tracer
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

type User struct {
	ID    uint   `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
	Group string `json:"group"`
}

func main() {
	usersServiceURL = os.Getenv("USERS_SERVICE_URL")
	if usersServiceURL == "" {
		usersServiceURL = "http://localhost:8001"
	}

	initDB()

	shutdown := initTracer()
	defer shutdown()

	tracer = otel.Tracer("grades-service-rest")

	router := gin.Default()

	router.Use(otelgin.Middleware("grades-service-rest"))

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
	router.POST("/grades", createGrade)
	router.PUT("/grades/:id", updateGrade)
	router.DELETE("/grades/:id", deleteGrade)
	router.GET("/stats/student/:id", getStudentStats)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8002"
	}

	log.Printf("Grades Service (REST) started on :%s", port)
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

	seedData()
	log.Println("Database initialized successfully")
}

func seedData() {
	var count int64
	db.Model(&Grade{}).Count(&count)
	if count > 0 {
		log.Println("Database already seeded")
		return
	}

	grades := []Grade{
		{StudentID: 1, Subject: "Математика", Grade: 90, Date: time.Now().AddDate(0, 0, -5), TeacherID: 3, StudentName: "Іван Петренко"},
		{StudentID: 1, Subject: "Програмування", Grade: 95, Date: time.Now().AddDate(0, 0, -3), TeacherID: 3, StudentName: "Іван Петренко"},
		{StudentID: 2, Subject: "Математика", Grade: 85, Date: time.Now().AddDate(0, 0, -4), TeacherID: 3, StudentName: "Марія Коваль"},
		{StudentID: 2, Subject: "Програмування", Grade: 88, Date: time.Now().AddDate(0, 0, -2), TeacherID: 3, StudentName: "Марія Коваль"},
	}

	for _, grade := range grades {
		db.Create(&grade)
	}

	log.Printf("Seeded %d grades", len(grades))
}

func initTracer() func() {
	ctx := context.Background()

	jaegerEndpoint := os.Getenv("JAEGER_ENDPOINT")
	if jaegerEndpoint == "" {
		jaegerEndpoint = "http://localhost:4318/v1/traces"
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
			semconv.ServiceName("grades-service-rest"),
		)),
	)

	otel.SetTracerProvider(tp)
	
	otel.SetTextMapPropagator(propagation.TraceContext{})

	return func() {
		if err := tp.Shutdown(ctx); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}
}

func healthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "grades-service-rest", "approach": "classical"})
}

func createGrade(c *gin.Context) {
	ctx, span := tracer.Start(c.Request.Context(), "createGrade")
	defer span.End()

	var grade Grade
	if err := c.BindJSON(&grade); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	startFetch := time.Now()
	user, err := fetchUser(ctx, grade.StudentID)
	fetchDuration := time.Since(startFetch)
	
	if err != nil {
		span.RecordError(err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Student not found"})
		return
	}

	grade.StudentName = user.Name
	grade.Date = time.Now()

	if err := db.Create(&grade).Error; err != nil {
		span.RecordError(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create grade"})
		return
	}

	span.SetAttributes(
		attribute.Int("grade.id", int(grade.ID)),
		attribute.Int("student.id", int(grade.StudentID)),
		attribute.Int("grade.value", grade.Grade),
		attribute.Int64("fetch.duration.ms", fetchDuration.Milliseconds()),
	)

	log.Printf("[REST] Grade created: %d for student %d (%s), fetch took %v", grade.ID, grade.StudentID, grade.StudentName, fetchDuration)
	
	c.JSON(http.StatusCreated, grade)
}

func fetchUser(ctx context.Context, userID uint) (*User, error) {
	_, span := tracer.Start(ctx, "fetchUser")
	defer span.End()

	url := fmt.Sprintf("%s/users/%d", usersServiceURL, userID)
	
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: otelhttp.NewTransport(http.DefaultTransport),
	}
	
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("user not found")
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var user User
	if err := json.Unmarshal(body, &user); err != nil {
		return nil, err
	}

	span.SetAttributes(attribute.String("user.name", user.Name))

	return &user, nil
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
