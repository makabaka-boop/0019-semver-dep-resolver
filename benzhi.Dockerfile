# Evaluation Dockerfile (single-stage, full Go toolchain retained).
# Kept separate from the project's own production Dockerfile.
FROM golang:1.22

WORKDIR /app

# Pre-download dependencies so the container builds/tests offline.
COPY go.mod go.sum ./
RUN go mod download

# Copy the whole project.
COPY . .

# Pre-compile once so the build cache and dependency cache stay in the image.
RUN go build ./...

CMD ["bash"]
