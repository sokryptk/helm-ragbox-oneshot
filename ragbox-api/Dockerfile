FROM node:22-alpine AS ui
WORKDIR /ui
COPY ui/package*.json ./
RUN npm ci
COPY ui/ .
RUN npm run build

FROM golang:1.23-alpine AS api
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY main.go .
COPY --from=ui /ui/dist ./ui/dist
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o ragbox-api .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=api /app/ragbox-api /ragbox-api
EXPOSE 8000
CMD ["/ragbox-api"]
