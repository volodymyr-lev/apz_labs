package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"
	"github.com/streadway/amqp"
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

   msgs, err := ch.Consume(
	   q.Name,
	   "",
	   true,
	   false,
	   false,
	   false,
	   nil,
   )
   failOnError(err, "Failed to register a consumer")

   fmt.Println("[*] Waiting for grades. To exit press CTRL+C")
   for d := range msgs {
	   var grade GradeEvent
	   err := json.Unmarshal(d.Body, &grade)
	   var logMsg LogEntry
	   if err != nil {
		   logMsg = LogEntry{
			   Level:     "ERROR",
			   Source:    "CONSUMER",
			   Message:   fmt.Sprintf("Failed to parse grade event: %s", err),
			   Timestamp: time.Now().UTC(),
		   }
		   sendLog(ch, logMsg)
		   fmt.Printf("[ERROR] Failed to parse grade event: %s\n", err)
		   continue
	   }
	   logMsg = LogEntry{
		   Level:     "SUCCESS",
		   Source:    "CONSUMER",
		   Message:   fmt.Sprintf("Received grade event: %s", grade.EventId),
		   Timestamp: time.Now().UTC(),
	   }
	   sendLog(ch, logMsg)
	   fmt.Printf("[RECEIVED] Grade %d for '%s' in subject '%s'. EventId: %s\n", grade.Grade, grade.StudentName, grade.Subject, grade.EventId)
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
