FROM golang:1.26.11-alpine3.24 AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/mahjong-score ./cmd/server \
    && mkdir /out/data

FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=build /out/mahjong-score /mahjong-score
COPY --from=build --chown=65532:65532 /out/data /data
EXPOSE 8080
ENV TZ=Asia/Tokyo
ENV ADDR=:8080
ENV DATABASE_PATH=/data/mahjong-score.db
ENTRYPOINT ["/mahjong-score"]
