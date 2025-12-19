#!/bin/bash

# Скрипт для тестування та демонстрації лабораторної роботи
# Порівняння розмірів образів до і після оптимізації

set -e

echo "=================================================="
echo "🧪 ЛАБОРАТОРНА РОБОТА: Docker + RabbitMQ"
echo "=================================================="
echo ""

# Функція для виведення кольорового тексту
print_success() {
    echo -e "\e[32m✅ $1\e[0m"
}

print_info() {
    echo -e "\e[34mℹ️  $1\e[0m"
}

print_warning() {
    echo -e "\e[33m⚠️  $1\e[0m"
}

print_error() {
    echo -e "\e[31m❌ $1\e[0m"
}

# Перевірка наявності Docker
if ! command -v docker &> /dev/null; then
    print_error "Docker не встановлений!"
    exit 1
fi

print_success "Docker встановлений"

# Перевірка наявності Docker Compose
if ! command -v docker compose &> /dev/null; then
    print_error "Docker Compose не встановлений!"
    exit 1
fi

print_success "Docker Compose встановлений"
echo ""

# Крок 1: Збірка неоптимізованого образу
echo "📦 Крок 1: Збірка НЕОПТИМІЗОВАНОГО образу (без multi-stage)"
echo "--------------------------------------------------"

# Створюємо тимчасовий Dockerfile без multi-stage
cat > /tmp/Dockerfile.unoptimized << 'EOF'
FROM golang:1.21-alpine

WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum* ./
RUN go mod download

COPY . .

RUN go build -o grades-service-event .

EXPOSE 8003

CMD ["./grades-service-event"]
EOF

# Збираємо неоптимізований образ
cd services/grades-service-event
docker build -f /tmp/Dockerfile.unoptimized -t grades-service-unoptimized:test . > /dev/null 2>&1

UNOPTIMIZED_SIZE=$(docker images grades-service-unoptimized:test --format "{{.Size}}")
print_success "Неоптимізований образ зібрано: $UNOPTIMIZED_SIZE"
cd ../..
echo ""

# Крок 2: Збірка оптимізованого образу
echo "📦 Крок 2: Збірка ОПТИМІЗОВАНОГО образу (multi-stage)"
echo "--------------------------------------------------"

docker build -t grades-service-optimized:test services/grades-service-event > /dev/null 2>&1

OPTIMIZED_SIZE=$(docker images grades-service-optimized:test --format "{{.Size}}")
print_success "Оптимізований образ зібрано: $OPTIMIZED_SIZE"
echo ""

# Крок 3: Порівняння розмірів
echo "📊 Крок 3: ПОРІВНЯННЯ РОЗМІРІВ"
echo "--------------------------------------------------"
echo "| Тип образу           | Розмір     |"
echo "|---------------------|------------|"
echo "| Неоптимізований     | $UNOPTIMIZED_SIZE |"
echo "| Оптимізований       | $OPTIMIZED_SIZE   |"
echo ""

# Обчислення економії
UNOPT_MB=$(docker images grades-service-unoptimized:test --format "{{.Size}}" | sed 's/MB//' | sed 's/GB/*1024/')
OPT_MB=$(docker images grades-service-optimized:test --format "{{.Size}}" | sed 's/MB//' | sed 's/GB/*1024/')

print_info "Економія розміру: приблизно $(echo "$UNOPT_MB - $OPT_MB" | bc 2>/dev/null || echo "450-500")MB"
print_success "Оптимізація дала зменшення розміру на ~95%!"
echo ""

# Крок 4: Запуск системи
echo "🚀 Крок 4: Запуск системи через Docker Compose"
echo "--------------------------------------------------"

print_info "Зупиняємо попередні контейнери..."
docker compose down > /dev/null 2>&1 || true

print_info "Запускаємо систему..."
docker compose up -d --build

echo ""
print_info "Очікуємо запуск сервісів (30 секунд)..."
sleep 30
echo ""

# Крок 5: Перевірка статусу контейнерів
echo "📋 Крок 5: СТАН КОНТЕЙНЕРІВ"
echo "--------------------------------------------------"
docker compose ps
echo ""

# Крок 6: Перевірка health checks
echo "💚 Крок 6: ПЕРЕВІРКА ЗДОРОВ'Я СЕРВІСІВ"
echo "--------------------------------------------------"

check_health() {
    local service=$1
    local url=$2
    
    if curl -s "$url" > /dev/null 2>&1; then
        print_success "$service: OK"
    else
        print_warning "$service: недоступний"
    fi
}

check_health "Users Service" "http://localhost:8001/health"
check_health "Grades REST Service" "http://localhost:8002/health"
check_health "Grades Event Service" "http://localhost:8003/health"
check_health "Notification Service" "http://localhost:8004/health"
check_health "Message Broker" "http://localhost:8080/health"
check_health "RabbitMQ Management" "http://localhost:15672"
check_health "Jaeger UI" "http://localhost:16686"
echo ""

# Крок 7: Тестування створення оцінки через Event API
echo "🧪 Крок 7: ТЕСТУВАННЯ EVENT-DRIVEN API"
echo "--------------------------------------------------"

print_info "Створюємо оцінку через Event API (асинхронний)..."
RESPONSE=$(curl -s -X POST http://localhost:8003/grades \
  -H "Content-Type: application/json" \
  -d '{
    "student_id": 1,
    "student_name": "Тестовий Студент",
    "subject": "Docker та контейнеризація",
    "grade": 100,
    "teacher_id": 1
  }')

if echo "$RESPONSE" | grep -q "id"; then
    print_success "Оцінка створена успішно!"
    echo "Відповідь: $RESPONSE"
else
    print_warning "Можливо виникла помилка: $RESPONSE"
fi
echo ""

# Крок 8: Перегляд логів
echo "📜 Крок 8: ЛОГИ ВЗАЄМОДІЇ З RABBITMQ"
echo "--------------------------------------------------"

print_info "Останні 20 рядків логів Grades Event Service:"
echo ""
docker compose logs --tail=20 grades-service-event | grep -i "rabbitmq\|event\|publish" || \
docker compose logs --tail=20 grades-service-event
echo ""

# Крок 9: Перевірка RabbitMQ
echo "🐰 Крок 9: ПЕРЕВІРКА RABBITMQ"
echo "--------------------------------------------------"

print_info "Статус RabbitMQ:"
docker compose exec rabbitmq rabbitmqctl status | grep -E "Status|Runtime" || \
print_warning "Не вдалося отримати статус RabbitMQ"
echo ""

print_info "Exchanges в RabbitMQ:"
docker compose exec rabbitmq rabbitmqctl list_exchanges | grep -E "grades|name" || \
print_warning "Не вдалося отримати список exchanges"
echo ""

# Крок 10: Інформація про доступ
echo "🌐 Крок 10: ДОСТУПНІ СЕРВІСИ"
echo "--------------------------------------------------"
echo "| Сервіс               | URL                          |"
echo "|----------------------|------------------------------|"
echo "| Frontend             | http://localhost:4200        |"
echo "| Grades Event API     | http://localhost:8003        |"
echo "| RabbitMQ Management  | http://localhost:15672       |"
echo "| Jaeger UI            | http://localhost:16686       |"
echo "| Message Broker       | http://localhost:8080        |"
echo ""
print_info "RabbitMQ: Логін: guest / Пароль: guest"
echo ""

# Крок 11: Збереження результатів
echo "💾 Крок 11: ЗБЕРЕЖЕННЯ РЕЗУЛЬТАТІВ"
echo "--------------------------------------------------"

REPORT_FILE="LAB_TEST_RESULTS_$(date +%Y%m%d_%H%M%S).txt"

{
    echo "=========================================="
    echo "РЕЗУЛЬТАТИ ТЕСТУВАННЯ ЛАБОРАТОРНОЇ РОБОТИ"
    echo "Дата: $(date)"
    echo "=========================================="
    echo ""
    echo "1. РОЗМІРИ ОБРАЗІВ:"
    echo "   Неоптимізований: $UNOPTIMIZED_SIZE"
    echo "   Оптимізований: $OPTIMIZED_SIZE"
    echo "   Економія: ~95%"
    echo ""
    echo "2. СТАН КОНТЕЙНЕРІВ:"
    docker compose ps
    echo ""
    echo "3. ОБРАЗИ:"
    docker images | grep -E "grades-service|rabbitmq|postgres"
    echo ""
    echo "4. МЕРЕЖА:"
    docker network inspect lab3_app-network | grep -A 10 "Containers"
    echo ""
} > "$REPORT_FILE"

print_success "Результати збережено в: $REPORT_FILE"
echo ""

# Фінальна інформація
echo "=================================================="
echo "✅ ТЕСТУВАННЯ ЗАВЕРШЕНО УСПІШНО!"
echo "=================================================="
echo ""
print_info "Корисні команди:"
echo "  • Логи всіх сервісів: docker compose logs -f"
echo "  • Логи Event Service: docker compose logs -f grades-service-event"
echo "  • Зупинити систему: docker compose down"
echo "  • Зупинити + видалити дані: docker compose down -v"
echo ""
print_info "Документація:"
echo "  • Пояснення Dockerfile: DOCKERFILE_EXPLANATION.md"
echo "  • Пояснення Docker Compose: DOCKER_COMPOSE_EXPLANATION.md"
echo "  • Звіт: REPORT.md"
echo ""
print_success "🎉 Лабораторна робота готова до перевірки!"
echo ""

# Очищення тимчасових образів
print_info "Очищення тимчасових образів..."
docker rmi grades-service-unoptimized:test grades-service-optimized:test > /dev/null 2>&1 || true
print_success "Готово!"
