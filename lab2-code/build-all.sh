#!/usr/bin/env bash
set -e

echo "Building go-producer..."
(cd go-producer && go mod tidy && go build -o producer)

echo "Building go-consumer..."
(cd go-consumer && go mod tidy && go build -o consumer)

echo "Building go-logger..."
(cd go-logger && go mod tidy && go build -o logger)

echo "All Go projects built successfully."
