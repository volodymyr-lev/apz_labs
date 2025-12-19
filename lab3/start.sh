#!/bin/bash

echo "🚀 Starting Lab3 - Microservices Architecture"
echo "=============================================="

# Перевіряємо Docker
if ! command -v docker &> /dev/null; then
    echo "❌ Docker not found. Please install Docker first."
    exit 1
fi

if ! docker compose version &> /dev/null; then
    echo "❌ Docker Compose not found. Please install Docker Compose plugin."
    exit 1
fi

echo "📦 Building and starting all services..."
docker compose up -d --build

echo ""
echo "⏳ Waiting for services to start..."
sleep 15

echo ""
echo "✅ Services are starting up!"
echo ""
echo "🌐 Access points:"
echo "  - Frontend:        http://localhost:4200"
echo "  - Jaeger UI:       http://localhost:16686"
echo "  - Users Service:   http://localhost:8001"
echo "  - Grades REST:     http://localhost:8002"
echo "  - Grades Event:    http://localhost:8003"
echo "  - Notifications:   http://localhost:8004"
echo "  - Message Broker:  http://localhost:8080"
echo ""
echo "📝 Test users:"
echo "  - admin@example.com / admin123"
echo "  - oleksandr@example.com / teacher123"
echo "  - ivan@example.com / student123"
echo ""
echo "📊 To view logs:"
echo "  docker compose logs -f [service-name]"
echo ""
echo "🛑 To stop all services:"
echo "  docker compose down"
echo ""
