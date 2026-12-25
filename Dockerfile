# Builds one backend service: docker build --build-arg SERVICE=auth-service .
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder

ARG SERVICE
ARG TARGETOS
ARG TARGETARCH
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY pkg ./pkg
COPY scripts ./scripts
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/service "./cmd/${SERVICE}" \
 && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/seed-admin ./scripts/seed-admin

FROM alpine:3.22

# The document service reads the text of PDFs and pictures with these
ARG SERVICE
RUN apk add --no-cache ca-certificates tzdata \
 && if [ "$SERVICE" = "document-service" ]; then apk add --no-cache poppler-utils tesseract-ocr tesseract-ocr-data-eng; fi \
 && adduser -u 1000 -D app

COPY --from=builder /out/service /out/seed-admin /usr/local/bin/

USER app
WORKDIR /home/app
EXPOSE 8080

# Settings come from ERP_* environment variables, or from a file named by ERP_CONFIG
ENTRYPOINT ["service"]
