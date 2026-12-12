# syntax=docker/dockerfile:1.7
# Keep the build toolchain and runtime distribution explicit so security updates
# are reviewable instead of depending on floating major-version tags.
ARG GO_VERSION=1.26.6
ARG ALPINE_VERSION=3.23
ARG NODE_VERSION=22
ARG GIT_COMMIT=unknown

# CSS stage: rebuild static/app.css so it always matches the templates.
FROM node:${NODE_VERSION}-alpine AS css

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY tailwind.config.js ./
COPY tailwind ./tailwind
COPY templates ./templates
COPY static ./static
RUN npm run build:css

# Build stage
FROM golang:${GO_VERSION}-alpine${ALPINE_VERSION} AS builder

WORKDIR /app
ARG GIT_COMMIT=unknown

# Install build dependencies for SQLite
RUN apk add --no-cache gcc musl-dev

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .
COPY --from=css /app/static/app.css ./static/app.css

# Read version and build with ldflags
RUN --mount=type=cache,target=/root/.cache/go-build \
    VERSION=$(cat VERSION | tr -d '\n') && \
    GOCACHE=/root/.cache/go-build CGO_ENABLED=1 go build -ldflags "-X shopping-list/handlers.AppVersion=$VERSION -X shopping-list/handlers.GitCommit=$GIT_COMMIT" -o shopping-list .

# Production stage
FROM alpine:${ALPINE_VERSION}

LABEL org.opencontainers.image.source=https://github.com/jimboradley/Cartography
LABEL org.opencontainers.image.description="Open source self-hosted groceries list for families and shared households"
LABEL org.opencontainers.image.licenses="MIT with Commons Clause"

WORKDIR /app

# Install current runtime security updates and only the packages used by Koffan.
RUN apk upgrade --no-cache && \
    apk add --no-cache ca-certificates tzdata

# Copy binary from builder
COPY --from=builder /app/shopping-list .

# Create data directory for database
RUN mkdir -p /data

# Set environment variables
ENV APP_ENV=production
ENV PORT=8080
ENV DB_PATH=/data/shopping.db

# Expose port
EXPOSE 8080

# Health check (uses $PORT so custom port overrides still report healthy)
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider "http://127.0.0.1:${PORT}/login" || exit 1

# Run the application
CMD ["./shopping-list"]
