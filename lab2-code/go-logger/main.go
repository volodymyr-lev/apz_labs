package main

import (
	"encoding/json"
	"fmt"
	"log"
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
   _ = os.WriteFile("processed_grades.txt", []byte{}, 0644)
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

	q, err := ch.QueueDeclare(
		"",    // empty name = random queue
		false, // durable
		true,  // delete when unused
		true,  // exclusive
		false, // no-wait
		nil,   // arguments
	)
	failOnError(err, "Failed to declare a queue")

	err = ch.QueueBind(
		q.Name,
		"grades.*.new",
		"topic_grades",
		false,
		nil,
	)
	failOnError(err, "Failed to bind queue")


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

	   logQ, err := ch.QueueDeclare(
		   "",    // empty name = random queue
		   false, // durable
		   true,  // delete when unused
		   true,  // exclusive
		   false, // no-wait
		   nil,   // arguments
	   )
	   failOnError(err, "Failed to declare a log queue")

	   err = ch.QueueBind(
		   logQ.Name,
		   "",
		   "fanout_logs",
		   false,
		   nil,
	   )
	   failOnError(err, "Failed to bind log queue")

   logMsgs, err := ch.Consume(
	   logQ.Name,
	   "",
	   true,
	   false,
	   false,
	   false,
	   nil,
   )
   failOnError(err, "Failed to register a log consumer")

   gradeQ, err := ch.QueueDeclare(
	   "",    // empty name = random queue
	   false, // durable
	   true,  // delete when unused
	   true,  // exclusive
	   false, // no-wait
	   nil,   // arguments
   )
   failOnError(err, "Failed to declare a grade queue")

   err = ch.QueueBind(
	   gradeQ.Name,
	   "grades.*.new",
	   "topic_grades",
	   false,
	   nil,
   )
   failOnError(err, "Failed to bind grade queue")

   gradeMsgs, err := ch.Consume(
	   gradeQ.Name,
	   "",
	   true,
	   false,
	   false,
	   false,
	   nil,
   )
   failOnError(err, "Failed to register a grade consumer")

   fmt.Println("[Logger] Waiting for logs and grades. To exit press CTRL+C")

   go func() {
	   for d := range gradeMsgs {
		   var grade GradeEvent
		   if err := json.Unmarshal(d.Body, &grade); err == nil && grade.EventId != (uuid.UUID{}) {
			   entry := fmt.Sprintf(
				   "EVENT ID: %s\nSTUDENT: %s\nSUBJECT: %s\nGRADE: %d\nTIME: %s\n-------------------------------\n",
				   grade.EventId, grade.StudentName, grade.Subject, grade.Grade, grade.RecordedAt.Format(time.RFC3339),
			   )
			   f, err := os.OpenFile("processed_grades.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			   if err == nil {
				   f.WriteString(entry)
				   f.Close()
			   }
			   fmt.Printf("[GRADE] %s: %s %s %d\n", grade.EventId, grade.StudentName, grade.Subject, grade.Grade)
		   }
	   }
   }()

   for d := range logMsgs {
	   var logEntry LogEntry
	   if err := json.Unmarshal(d.Body, &logEntry); err == nil {
		   logLine := fmt.Sprintf(
			   "[%s] [%s] %s (%s)\n",
			   logEntry.Level, logEntry.Source, logEntry.Message, logEntry.Timestamp.Format(time.RFC3339),
		   )
		   fmt.Print(logLine)
	   }
   }
}
