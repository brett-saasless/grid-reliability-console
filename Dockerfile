# One image: the Vite/React build embedded into a single Go binary (R42, R47).
FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build && touch dist/.keep

FROM golang:1.26-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /gridrc ./cmd/server

FROM alpine:3.22
RUN adduser -D -u 10001 app && mkdir /data && chown app /data
USER app
COPY --from=server /gridrc /gridrc
ENV PORT=8080 GRIDRC_DATA_DIR=/data GRIDRC_MODE=local
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["/gridrc"]
