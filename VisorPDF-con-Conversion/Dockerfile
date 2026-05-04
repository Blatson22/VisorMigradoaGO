# Build Go binary + pdfcpu CLI for conversions.
FROM golang:1.22-bookworm AS build

WORKDIR /src

COPY go.mod ./
COPY . .
RUN go mod tidy
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/docvault ./cmd/server \
 && go install github.com/pdfcpu/pdfcpu/cmd/pdfcpu@latest

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    ffmpeg \
    poppler-utils \
    tesseract-ocr \
    tesseract-ocr-spa \
    tesseract-ocr-eng \
    libreoffice-writer-nogui \
    libwebp-tools \
    ca-certificates \
 && rm -rf /var/lib/apt/lists/*

COPY --from=build /out/docvault /usr/local/bin/docvault
COPY --from=build /go/bin/pdfcpu /usr/local/bin/pdfcpu

RUN useradd --create-home --uid 1000 appuser
WORKDIR /home/appuser
USER appuser

ENV LISTEN_ADDR=:5000

EXPOSE 5000

CMD ["/usr/local/bin/docvault"]
