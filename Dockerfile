FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/platform/ ./cmd/api ./cmd/migrate ./cmd/worker

FROM scratch
COPY --from=build /bin/platform/ /
COPY config/provisioning.json /config/provisioning.json
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/api"]
