FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod .
COPY *.go ./
RUN go build -o ad_aggregator .

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/ad_aggregator .
ENTRYPOINT ["./ad_aggregator"]

