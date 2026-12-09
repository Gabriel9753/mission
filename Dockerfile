FROM node:22-alpine AS frontend
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/assets.go web/assets.go
COPY --from=frontend /src/web/dist web/dist
RUN CGO_ENABLED=0 go build -trimpath -o /mission ./cmd/mission

FROM alpine:3.23
RUN apk add --no-cache ca-certificates poppler-utils
COPY --from=backend /mission /usr/local/bin/mission
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["mission"]
CMD ["serve"]
