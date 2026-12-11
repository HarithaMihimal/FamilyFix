FROM node:22-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.22-alpine AS backend
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/familyflix .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 1000 familyflix \
    && adduser -S -D -H -u 1000 -G familyflix familyflix
WORKDIR /app/backend
COPY --from=backend /out/familyflix /usr/local/bin/familyflix
COPY --from=frontend /src/frontend/dist /app/frontend/dist
RUN mkdir -p /app/backend/data/movies \
    && chown -R familyflix:familyflix /app/backend/data
ENV FAMILYFLIX_HOST=0.0.0.0 \
    FAMILYFLIX_PORT=3000 \
    FAMILYFLIX_DATA_DIR=/app/backend/data \
    FAMILYFLIX_FRONTEND_DIR=/app/frontend/dist
VOLUME ["/app/backend/data"]
EXPOSE 3000
USER familyflix
ENTRYPOINT ["/usr/local/bin/familyflix"]
