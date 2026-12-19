# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM node:lts-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json frontend/.npmrc ./
RUN --mount=type=secret,id=npmrc,target=/root/.npmrc npm ci
COPY docs/ /src/docs/
COPY LICENSES/ /src/LICENSES/
COPY skills/emailauthn/ /src/skills/emailauthn/
COPY clients/web/src/ /src/clients/web/src/
COPY frontend/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1 AS backend
ARG VERSION=dev
ARG COMMIT=unknown
ARG RELEASED=
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY embed.go schema.sql ./
COPY LICENSES/ ./LICENSES/
COPY selfhost/ ./selfhost/
COPY cmd/ ./cmd/
COPY gen/ ./gen/
COPY internal/ ./internal/
COPY --from=frontend /src/frontend/build/client/ ./internal/web/dist/
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT -X github.com/MicahParks/emailauthn/internal/license.released=$RELEASED" -o /emailauthn ./cmd/emailauthn

FROM scratch AS binary
COPY --from=backend /emailauthn /emailauthn

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=backend /emailauthn /emailauthn
ENV EMAILAUTHN_IMAGE=micahparks/emailauthn
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=30s --retries=6 CMD ["/emailauthn", "healthcheck"]
ENTRYPOINT ["/emailauthn"]
