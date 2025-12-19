# ЕТАП 1: BUILDER - Збірка програми
# Використовуємо офіційний образ Go з Alpine Linux для мінімального розміру
# golang:1.21-alpine містить компілятор Go та базові інструменти
FROM golang:1.21-alpine AS builder

# Встановлюємо робочу директорію всередині контейнера
# Всі наступні команди виконуватимуться в цій директорії
WORKDIR /app

# Встановлюємо необхідні системні пакети:
# - git: для завантаження Go модулів з репозиторіїв
# - ca-certificates: для HTTPS з'єднань
RUN apk add --no-cache git ca-certificates

# Копіюємо файли з описом залежностей
# go.mod містить список модулів, go.sum - їх контрольні суми
# Копіюємо їх окремо для використання кешу Docker layers
COPY go.mod go.sum* ./

# Завантажуємо всі залежності проекту
# Цей шар буде закешований, якщо go.mod/go.sum не змінилися
RUN go mod download

# Копіюємо весь вихідний код програми
# Це робиться після go mod download для оптимізації кешування
COPY . .

# Компілюємо Go програму в статичний бінарний файл:
# CGO_ENABLED=0 - вимикає CGO, створює повністю статичний бінарник
# GOOS=linux - цільова ОС Linux
# -o grades-service-event - ім'я вихідного файлу
# -ldflags="-s -w" - видаляє таблицю символів та debug інформацію (зменшує розмір)
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o grades-service-event .

# ===================================
# ЕТАП 2: RUNTIME - Фінальний образ
# ===================================
# Використовуємо мінімальний Alpine Linux образ (~5MB)
# Це значно зменшує розмір фінального образу
FROM alpine:latest

# Встановлюємо SSL сертифікати для HTTPS запитів
# Необхідні для з'єднань з зовнішніми сервісами
RUN apk --no-cache add ca-certificates

# Створюємо непривілейованого користувача для безпеки
# Програма не повинна працювати від root
RUN addgroup -g 1000 appuser && \
    adduser -D -u 1000 -G appuser appuser

# Встановлюємо робочу директорію
WORKDIR /home/appuser

# Копіюємо скомпільований бінарник з етапу builder
# Використовуємо тільки бінарник, без build інструментів
COPY --from=builder /app/grades-service-event .

# Змінюємо власника файлів на непривілейованого користувача
RUN chown -R appuser:appuser /home/appuser

# Перемикаємося на непривілейованого користувача
USER appuser

# Відкриваємо порт 8003 для HTTP сервера
# Це інформаційна директива, фактично порт відкривається при запуску
EXPOSE 8003

# Перевірка здоров'я контейнера
# Docker буде перевіряти чи живий сервіс
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8003/health || exit 1

# Запускаємо програму
# CMD виконується при старті контейнера
CMD ["./grades-service-event"]
