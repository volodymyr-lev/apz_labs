package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"os"
	"time"
	"github.com/streadway/amqp"
	"github.com/google/uuid"
)

func failOnError(err error, msg string) {
	if err != nil {
		log.Fatalf("%s: %s", msg, err)
	}
}

func waitForRabbitMQ(url string) {
   for {
	   conn, err := amqp.Dial(url)
	   if err == nil {
		   conn.Close()
		   return
	   }
	   fmt.Println("Waiting for RabbitMQ...")
	   time.Sleep(2 * time.Second)
   }
}

func main() {
   rabbitHost := os.Getenv("RABBITMQ_HOST")
   if rabbitHost == "" {
	   rabbitHost = "localhost"
   }
   rabbitURL := "amqp://guest:guest@" + rabbitHost + ":5672/"
   waitForRabbitMQ(rabbitURL)
   conn, err := amqp.Dial(rabbitURL)
   failOnError(err, "Failed to connect to RabbitMQ")
   defer conn.Close()

   ch, err := conn.Channel()
   failOnError(err, "Failed to open a channel")
   defer ch.Close()

   err = ch.ExchangeDeclare(
	   "topic_grades",
	   "topic",
	   true,  // durable
	   false, // auto-deleted
	   false, // internal
	   false, // no-wait
	   nil,   // arguments
   )
   failOnError(err, "Failed to declare topic exchange")

   err = ch.ExchangeDeclare(
	   "fanout_logs",
	   "fanout",
	   true,
	   false,
	   false,
	   false,
	   nil,
   )
   failOnError(err, "Failed to declare log fanout exchange")

   students := []string{"Ivan", "Olena", "Petro", "Natalia", "Andriy", "Misha", "Volodymyr"}
   subjects := []string{"math", "physics", "history", "english"}
   rand.Seed(time.Now().UnixNano())

   fmt.Println("✅ Grade Producer started. Sending grade events every 3 seconds...")
   for i := 1; i <= 15; i++ {
	   gradeEvent := GradeEvent{
		   EventId:     uuid.New(),
		   StudentName: students[rand.Intn(len(students))],
		   Subject:     subjects[rand.Intn(len(subjects))],
		   Grade:       rand.Intn(12) + 1, // 1-12
		   RecordedAt:  time.Now().UTC(),
	   }
	   jsonBody, err := json.Marshal(gradeEvent)
	   if err != nil {
		   logMsg := LogEntry{
			   Level:     "ERROR",
			   Source:    "PRODUCER",
			   Message:   fmt.Sprintf("Failed to serialize GradeEvent: %s", err),
			   Timestamp: time.Now().UTC(),
		   }
		   sendLog(ch, logMsg)
		   fmt.Printf("[ERROR] Failed to serialize grade event: %s\n", err)
		   continue
	   }
	   routingKey := "grades." + gradeEvent.Subject + ".new"
	   err = ch.Publish(
		   "topic_grades",
		   routingKey,
		   false,
		   false,
		   amqp.Publishing{
			   ContentType: "application/json",
			   Body:        jsonBody,
		   },
	   )
	   if err != nil {
		   logMsg := LogEntry{
			   Level:     "ERROR",
			   Source:    "PRODUCER",
			   Message:   fmt.Sprintf("Failed to publish grade event: %s", err),
			   Timestamp: time.Now().UTC(),
		   }
		   sendLog(ch, logMsg)
		   fmt.Printf("[ERROR] Failed to publish grade event: %s\n", err)
		   continue
	   }
	   logMsg := LogEntry{
		   Level:     "SUCCESS",
		   Source:    "PRODUCER",
		   Message:   fmt.Sprintf("Grade event sent: %s", gradeEvent.EventId),
		   Timestamp: time.Now().UTC(),
	   }
	   sendLog(ch, logMsg)
	   fmt.Printf("[#%d] Sent grade %d for '%s' in subject '%s'. Key: '%s'\n", i, gradeEvent.Grade, gradeEvent.StudentName, gradeEvent.Subject, routingKey)
	   time.Sleep(3 * time.Second)
   }
}

func sendLog(ch *amqp.Channel, logMsg LogEntry) {
   logBody, err := json.Marshal(logMsg)
   if err != nil {
	   fmt.Printf("[ERROR] Failed to serialize log entry: %s\n", err)
	   return
   }
   ch.Publish(
	   "fanout_logs",
	   "",
	   false,
	   false,
	   amqp.Publishing{
		   ContentType: "application/json",
		   Body:        logBody,
	   },
   )
}
