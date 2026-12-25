FROM golang:1.23-alpine AS builder
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY backend/go.mod backend/go.sum ./backend/
WORKDIR /src/backend
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/moma-backend ./cmd/server

FROM alpine:3.20
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata && addgroup -S moma && adduser -S moma -G moma
COPY --from=builder /out/moma-backend /app/moma-backend
COPY data/seed /app/data/seed
COPY frontend/dist /app/frontend/dist
USER moma
EXPOSE 18150
ENV MOMA_ADDR=:18150 MOMA_ENV=production
ENTRYPOINT ["/app/moma-backend"]
