# Optional container build. Not needed to run from a terminal.
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /taskbot ./cmd/bot

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=build /taskbot /app/taskbot
COPY configs /app/configs
COPY locales /app/locales
COPY --from=web /web/dist /app/web/dist
USER nonroot
ENTRYPOINT ["/app/taskbot"]
