FROM --platform=$BUILDPLATFORM golang:1.27.3-alpine@sha256:fa3d596898d9f126af7c01d14ee7597bab3f39cccf392ef36b69fe77cd681f18 AS build
WORKDIR /src
COPY go.mod ./
COPY server/*.go server/
COPY ui/ ui/
RUN go test ./...
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /hooklens ./server

RUN mkdir -m 700 /auth
FROM scratch
COPY LICENSE /LICENSE
COPY --from=build /hooklens /hooklens
COPY --from=build --chown=65532:65532 /auth /auth
ENV HOOKLENS_AUTH_DIR=/auth
VOLUME ["/auth"]
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/hooklens"]
