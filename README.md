# Distributed Rate Limiter

A production-ready distributed rate limiter built with **Go** and **Redis**, supporting **Token Bucket** and **Sliding Window** algorithms with per-user/IP rate limiting across multiple application instances.

## Features

- **Token Bucket Algorithm** — Smooth, bursty traffic handling with configurable capacity and refill rate
- **Sliding Window Log Algorithm** — Precise request counting within a rolling time window
- **Distributed Consistency** — Redis + Lua scripts ensure atomic operations across multiple app instances
- **Per-User / Per-IP Limiting** — Composite key extraction from `X-User-ID` header or client IP
- **Standard Rate Limit Headers** — `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `Retry-After`
- **Fail-Open Design** — Requests are allowed if Redis is temporarily unavailable
- **Graceful Shutdown** — Clean server shutdown with in-flight request draining
- **Docker Support** — Docker Compose for local development with Redis

## Architecture

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for detailed flow diagrams, LLD, and data structure documentation.

### High-Level Overview

```
Clients → Load Balancer → [App Instance 1..N] → Redis (shared state)
                                │
                          Rate Limit Middleware
                          (Lua scripts for atomicity)
```

### Project Structure

```
RateLimiter/
├── cmd/
│   └── server/
│       └── main.go              # Application entrypoint
├── config/
│   └── config.go                # Environment-based configuration
├── redis/
│   └── client.go                # Redis client wrapper
├── limiter/
│   ├── limiter.go               # RateLimiter interface & types
│   ├── token_bucket.go          # Token bucket implementation
│   ├── sliding_window.go        # Sliding window implementation
│   ├── limiter_test.go          # Integration tests
│   └── scripts/
│       ├── token_bucket.lua     # Atomic token bucket Lua script
│       └── sliding_window.lua   # Atomic sliding window Lua script
├── middleware/
│   ├── ratelimit.go             # HTTP rate limit middleware
│   └── middleware_test.go       # Middleware unit tests
├── handler/
│   ├── handler.go               # REST API handlers
│   ├── router.go                # Route definitions
│   ├── logging.go               # Request logging middleware
│   └── handler_test.go          # Handler unit tests
├── docs/
│   └── ARCHITECTURE.md          # Flow diagrams & LLD
├── docker-compose.yml           # Redis + app containers
├── Dockerfile                   # Multi-stage build
├── go.mod
├── go.sum
└── README.md
```

---

## Step 0: Prerequisites — Install Everything You Need

### Install Go (v1.22+)

**Windows:**
1. Download the installer from https://go.dev/dl/ (e.g., `go1.22.x.windows-amd64.msi`)
2. Run the installer and follow prompts
3. Verify:
   ```powershell
   go version
   # go version go1.22.x windows/amd64
   ```

**macOS:**
```bash
brew install go
go version
```

**Linux (Ubuntu/Debian):**
```bash
sudo apt update
sudo apt install -y golang-go
# OR for latest version:
wget https://go.dev/dl/go1.22.5.linux-amd64.tar.gz
sudo tar -C /usr/local -xzf go1.22.5.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
source ~/.bashrc
go version
```

### Install Docker & Docker Compose

**Windows:**
1. Download **Docker Desktop** from https://www.docker.com/products/docker-desktop/
2. Run installer → enable WSL 2 when prompted → restart
3. Verify:
   ```powershell
   docker --version
   docker compose version
   ```

**macOS:**
```bash
brew install --cask docker
# Launch Docker Desktop from Applications
docker --version
```

**Linux (Ubuntu):**
```bash
# Install Docker
curl -fsSL https://get.docker.com -o get-docker.sh
sudo sh get-docker.sh
sudo usermod -aG docker $USER
# Log out and back in, then:
docker --version

# Docker Compose is included with Docker Engine 20.10+
docker compose version
```

### Install Redis (Optional — Docker method is easier)

If you want Redis installed natively instead of via Docker:

**Windows:**
```powershell
# Use WSL2 or install via Chocolatey
choco install redis-64
# OR use Docker (recommended):
docker run -d --name redis -p 6379:6379 redis:7-alpine
```

**macOS:**
```bash
brew install redis
brew services start redis
redis-cli ping   # Should return PONG
```

**Linux (Ubuntu):**
```bash
sudo apt update
sudo apt install -y redis-server
sudo systemctl start redis-server
sudo systemctl enable redis-server
redis-cli ping   # Should return PONG
```

### Install curl (for API testing)

Most systems have it pre-installed. Verify:
```bash
curl --version
```

**Windows (if missing):**
```powershell
# curl is built into Windows 10/11. If not available:
choco install curl
```

### Install Git (to clone the project)

```bash
git --version
# If not installed: https://git-scm.com/downloads
```

---

## Step 1: Get the Project

```bash
# Clone the repo
git clone <your-repo-url> RateLimiter
cd RateLimiter

# Download Go dependencies
go mod download
```

Or if you already have the source:
```bash
cd RateLimiter
go mod download
```

Verify everything compiles:
```bash
go build ./...
# No output = success
```

---

## Step 2: Start Redis

You need a running Redis instance. Pick ONE option:

### Option A: Docker (Recommended — Zero Config)

```bash
docker run -d \
  --name redis \
  -p 6379:6379 \
  redis:7-alpine \
  redis-server --appendonly yes
```

### Option B: Docker Compose (starts Redis + App together)

```bash
docker compose up --build
# Skip to "Step 4: Test the APIs" — the app is already running!
```

### Option C: Native Redis (if installed locally)

```bash
# macOS
brew services start redis

# Linux
sudo systemctl start redis-server

# Windows (WSL)
sudo service redis-server start
```

### Verify Redis is Running

```bash
# Using redis-cli (if installed)
redis-cli ping
# Expected: PONG

# Using Docker
docker exec redis redis-cli ping
# Expected: PONG

# If you see "Could not connect" — Redis is not running. Go back and start it.
```

---

## Step 3: Build & Run the Application

### Option A: Run Directly (Development)

```bash
# Default: token bucket, 10 tokens, 1 token/sec refill
go run ./cmd/server
```

You'll see:
```
2026/04/22 10:00:00 Connected to Redis at localhost:6379
2026/04/22 10:00:00 Using token bucket algorithm: capacity=10, refill=1/s
2026/04/22 10:00:00 Server starting on port 8080
```

### Option B: Build Binary & Run

```bash
# Build
go build -o bin/rate-limiter ./cmd/server

# Run (Linux/macOS)
./bin/rate-limiter

# Run (Windows)
.\bin\rate-limiter.exe
```

### Option C: Docker Compose (App + Redis in One Command)

```bash
docker compose up --build
```

This starts both Redis and the application. The app waits for Redis health check before starting.

### Option D: Docker Only (App Image)

```bash
# Build the image
docker build -t rate-limiter .

# Run (assumes Redis is already on host at localhost:6379)
docker run -p 8080:8080 \
  -e REDIS_ADDR=host.docker.internal:6379 \
  rate-limiter
```

### Verify the App is Running

```bash
curl http://localhost:8080/health
```

Expected response:
```json
{"algorithm":"token_bucket","status":"healthy"}
```

If you get **"connection refused"** — the server isn't running. Check the terminal for errors.

---

## Step 4: Test the APIs (Client Testing Guide)

The server is at **http://localhost:8080**. Here's every endpoint and how to test it.

### 4.1 Health Check (Not Rate Limited)

```bash
curl -i http://localhost:8080/health
```

**Expected Response:**
```
HTTP/1.1 200 OK
Content-Type: application/json

{"algorithm":"token_bucket","status":"healthy"}
```

### 4.2 Ping Endpoint (Rate Limited)

```bash
curl -i http://localhost:8080/ping
```

**Expected Response (when allowed):**
```
HTTP/1.1 200 OK
Content-Type: application/json
X-Ratelimit-Algorithm: token_bucket
X-Ratelimit-Limit: 10
X-Ratelimit-Remaining: 9

{"message":"pong"}
```

**Expected Response (when rate limited):**
```
HTTP/1.1 429 Too Many Requests
Retry-After: 1
X-Ratelimit-Algorithm: token_bucket
X-Ratelimit-Limit: 10
X-Ratelimit-Remaining: 0

{"error":"rate limit exceeded","retry_after_ms":1000}
```

### 4.3 Protected Resource (Rate Limited)

```bash
# Without user ID (rate limited by IP)
curl -i http://localhost:8080/api/resource

# With user ID (rate limited per user)
curl -i -H "X-User-ID: user123" http://localhost:8080/api/resource
curl -i -H "X-User-ID: user456" http://localhost:8080/api/resource
```

**Expected Response:**
```json
{"data":"This is a protected resource","message":"You have successfully accessed the rate-limited resource"}
```

### 4.4 Check Rate Limit Status

```bash
curl -i "http://localhost:8080/api/check?key=myapp"
```

**Expected Response:**
```json
{"allowed":true,"remaining":9,"limit":10}
```

### 4.5 Trigger Rate Limiting (Exhaust the Limit)

**Linux/macOS (bash):**
```bash
echo "--- Sending 15 rapid requests (limit is 10) ---"
for i in $(seq 1 15); do
  STATUS=$(curl -s -o /dev/null -w '%{http_code}' http://localhost:8080/ping)
  echo "Request $i: HTTP $STATUS"
done
```

**Windows (PowerShell):**
```powershell
Write-Host "--- Sending 15 rapid requests (limit is 10) ---"
1..15 | ForEach-Object {
    $response = Invoke-WebRequest -Uri "http://localhost:8080/ping" -Method GET -ErrorAction SilentlyContinue
    if ($response) {
        Write-Host "Request $_`: HTTP $($response.StatusCode)"
    } else {
        Write-Host "Request $_`: HTTP 429 (Rate Limited)"
    }
}
```

**Windows (PowerShell — with full headers):**
```powershell
1..15 | ForEach-Object {
    try {
        $r = Invoke-WebRequest -Uri "http://localhost:8080/ping" -Method GET
        Write-Host "Request $_`: $($r.StatusCode) | Remaining: $($r.Headers['X-RateLimit-Remaining'])"
    } catch {
        Write-Host "Request $_`: 429 RATE LIMITED | Retry-After: $($_.Exception.Response.Headers['Retry-After'])"
    }
}
```

**Expected output:**
```
Request 1: HTTP 200 | Remaining: 9
Request 2: HTTP 200 | Remaining: 8
...
Request 10: HTTP 200 | Remaining: 0
Request 11: 429 RATE LIMITED
...
Request 15: 429 RATE LIMITED
```

### 4.6 Test Per-User Rate Limiting

Each user has their own independent rate limit:

```bash
# user123 gets their own bucket of 10 tokens
curl -s -o /dev/null -w '%{http_code}' -H "X-User-ID: user123" http://localhost:8080/ping
# 200

# user456 also gets their own bucket (independent)
curl -s -o /dev/null -w '%{http_code}' -H "X-User-ID: user456" http://localhost:8080/ping
# 200

# Even if user123 is exhausted, user456 still works
```

### 4.7 Test with Postman

1. **Import these requests** into Postman (or create manually):

| Method | URL | Headers |
|---|---|---|
| GET | `http://localhost:8080/health` | *(none)* |
| GET | `http://localhost:8080/ping` | *(none)* |
| GET | `http://localhost:8080/api/resource` | `X-User-ID: user123` |
| GET | `http://localhost:8080/api/check?key=testuser` | *(none)* |

2. **Check rate limit headers** in the response:
   - `X-RateLimit-Limit` — your total limit
   - `X-RateLimit-Remaining` — how many requests you have left
   - `X-RateLimit-Algorithm` — which algorithm is active

3. **Use Postman Runner** to send multiple requests rapidly and watch `Remaining` count down to 0, then see 429 responses.

### 4.8 Test with Browser

Open these URLs in your browser:
- http://localhost:8080/health — Health check
- http://localhost:8080/ping — Ping (refresh rapidly to trigger 429)
- http://localhost:8080/api/resource — Protected resource
- http://localhost:8080/api/check?key=browser — Check limit status

---

## Step 5: Switch Algorithms

### Use Token Bucket (Default)

```bash
# Linux/macOS
export RATE_LIMIT_ALGORITHM=token_bucket
export BUCKET_CAPACITY=10
export REFILL_RATE=1
go run ./cmd/server

# Windows PowerShell
$env:RATE_LIMIT_ALGORITHM="token_bucket"
$env:BUCKET_CAPACITY="10"
$env:REFILL_RATE="1"
go run ./cmd/server
```

Behavior: Allows bursts of 10, then refills 1 token/second.

### Use Sliding Window

```bash
# Linux/macOS
export RATE_LIMIT_ALGORITHM=sliding_window
export RATE_LIMIT=10
export WINDOW_SIZE_SECONDS=60
go run ./cmd/server

# Windows PowerShell
$env:RATE_LIMIT_ALGORITHM="sliding_window"
$env:RATE_LIMIT="10"
$env:WINDOW_SIZE_SECONDS="60"
go run ./cmd/server
```

Behavior: Exactly 10 requests allowed per 60-second rolling window.

### Docker Compose — Switch Algorithm

Edit `docker-compose.yml` environment section:

```yaml
environment:
  - RATE_LIMIT_ALGORITHM=sliding_window
  - RATE_LIMIT=100
  - WINDOW_SIZE_SECONDS=60
```

Then: `docker compose up --build`

---

## Step 6: Configuration Reference

All configuration is via environment variables:

| Variable | Default | Description |
|---|---|---|
| `SERVER_PORT` | `8080` | HTTP server port |
| `REDIS_ADDR` | `localhost:6379` | Redis connection address (host:port) |
| `REDIS_PASSWORD` | *(empty)* | Redis password (leave empty for no auth) |
| `REDIS_DB` | `0` | Redis database number (0-15) |
| `RATE_LIMIT_ALGORITHM` | `token_bucket` | `token_bucket` or `sliding_window` |
| `BUCKET_CAPACITY` | `10` | Max tokens in bucket (token bucket only) |
| `REFILL_RATE` | `1` | Tokens added per second (token bucket only) |
| `RATE_LIMIT` | `10` | Max requests per window (sliding window only) |
| `WINDOW_SIZE_SECONDS` | `60` | Window duration in seconds (sliding window only) |

---

## Step 7: Run the Tests

### Unit Tests (No Redis Required)

```bash
go test ./handler/... ./middleware/... -v
```

Expected: all 12 tests pass.

### Integration Tests (Requires Running Redis)

```bash
# Make sure Redis is running first (Step 2)!
go test ./limiter/... -v
```

Expected: token bucket + sliding window tests pass (includes timing-based refill/expiry tests).

### Run ALL Tests

```bash
go test ./... -v
```

### Run with Race Detector

```bash
go test ./... -v -race
```

### Generate Coverage Report

```bash
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out -o coverage.html
# Open coverage.html in a browser to see line-by-line coverage
```

### Windows PowerShell — Full Test Run

```powershell
# Start Redis if not running
docker run -d --name redis -p 6379:6379 redis:7-alpine

# Run all tests
go test ./... -v

# Cleanup
docker stop redis; docker rm redis
```

---

## Step 8: Inspect Redis State (Debug / Learn)

Connect to Redis to see the rate limit keys:

```bash
# If using Docker
docker exec -it redis redis-cli

# If installed locally
redis-cli
```

**Useful Redis commands:**

```redis
# See all rate limit keys
KEYS rate_limit:*

# Token bucket — inspect a key
HGETALL rate_limit:tb:ip:127.0.0.1
# Returns: tokens, last_refill

# Sliding window — inspect a key
ZRANGE rate_limit:sw:ip:127.0.0.1 0 -1 WITHSCORES
# Returns: all request timestamps in the window

# Check TTL on a key
TTL rate_limit:tb:ip:127.0.0.1

# Manually delete a key (reset rate limit for a user)
DEL rate_limit:tb:user:user123

# Flush all rate limit data (careful!)
# DEL $(redis-cli KEYS "rate_limit:*")
```

---

## Step 9: Production Deployment

### Build a Production Binary

```bash
# Linux
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o bin/rate-limiter ./cmd/server

# Windows
$env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="amd64"
go build -ldflags="-s -w" -o bin/rate-limiter.exe ./cmd/server

# macOS (Apple Silicon)
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o bin/rate-limiter ./cmd/server
```

### Deploy with Docker to a Server

```bash
# Build production image
docker build -t rate-limiter:latest .

# Tag for your registry
docker tag rate-limiter:latest your-registry.com/rate-limiter:latest

# Push
docker push your-registry.com/rate-limiter:latest

# Run on server
docker run -d \
  --name rate-limiter \
  -p 8080:8080 \
  -e REDIS_ADDR=your-redis-host:6379 \
  -e REDIS_PASSWORD=your-redis-password \
  -e BUCKET_CAPACITY=100 \
  -e REFILL_RATE=10 \
  --restart unless-stopped \
  rate-limiter:latest
```

### Deploy to AWS / Cloud

**Redis Options:**
- **AWS ElastiCache** — Managed Redis (recommended for AWS)
- **Azure Cache for Redis** — Managed Redis on Azure
- **GCP Memorystore** — Managed Redis on GCP
- **Redis Cloud** (redis.com) — Managed Redis, any cloud
- **Self-hosted Redis** — Run your own Redis on a VM

**App Options:**
- **AWS ECS / Fargate** — Deploy the Docker image
- **AWS EC2** — Run the binary directly
- **Kubernetes** — Deploy with a K8s Deployment + Service
- **Azure Container Instances** — Deploy Docker image
- **GCP Cloud Run** — Deploy Docker image

Example with a managed Redis:
```bash
# Point the app to your cloud Redis
export REDIS_ADDR=my-redis-cluster.abc123.cache.amazonaws.com:6379
export REDIS_PASSWORD=my-secret-password
export BUCKET_CAPACITY=1000
export REFILL_RATE=100
./bin/rate-limiter
```

### Run Multiple Instances (Distributed)

The whole point of this project — multiple app instances sharing one Redis:

```bash
# Terminal 1
SERVER_PORT=8080 go run ./cmd/server

# Terminal 2
SERVER_PORT=8081 go run ./cmd/server

# Terminal 3
SERVER_PORT=8082 go run ./cmd/server
```

All three instances share the same Redis rate limit state. A user who hits instance 1 and then instance 2 sees the same limit counter.

Test it:
```bash
# Hit different instances — they share the same rate limit
curl -H "X-User-ID: user123" http://localhost:8080/ping  # Remaining: 9
curl -H "X-User-ID: user123" http://localhost:8081/ping  # Remaining: 8
curl -H "X-User-ID: user123" http://localhost:8082/ping  # Remaining: 7
```

---

## API Reference

| Method | Path | Rate Limited | Description |
|---|---|---|---|
| `GET` | `/health` | No | Health check — returns `{"status":"healthy","algorithm":"..."}` |
| `GET` | `/ping` | Yes | Simple ping — returns `{"message":"pong"}` |
| `GET` | `/api/resource` | Yes | Protected resource endpoint |
| `GET` | `/api/check?key=<id>` | Yes | Check rate limit status for an arbitrary key |

### Rate Limit Response Headers

Every rate-limited endpoint returns these headers:

| Header | Example | Description |
|---|---|---|
| `X-RateLimit-Limit` | `10` | Total limit (capacity or window limit) |
| `X-RateLimit-Remaining` | `7` | Remaining requests allowed |
| `X-RateLimit-Algorithm` | `token_bucket` | Active algorithm |
| `Retry-After` | `1` | Seconds to wait (only on 429 responses) |

### HTTP Status Codes

| Code | Meaning |
|---|---|
| `200` | Request allowed |
| `400` | Bad request (missing required parameter) |
| `429` | Rate limit exceeded — retry after `Retry-After` seconds |
| `500` | Internal server error |

---

## Troubleshooting

### "connection refused" when starting the app

Redis is not running. Start it:
```bash
docker run -d --name redis -p 6379:6379 redis:7-alpine
```

### "rate limiter error" in logs but requests still succeed

This is the **fail-open** design. Redis is temporarily unavailable but the app allows requests to avoid downtime. Fix your Redis connection.

### Rate limit not working across instances

All instances must point to the **same Redis**. Check `REDIS_ADDR` is identical across all instances.

### Want to reset a user's rate limit

```bash
redis-cli DEL "rate_limit:tb:user:user123"
# or for sliding window:
redis-cli DEL "rate_limit:sw:user:user123"
```

### "go: module not found" errors

```bash
go mod tidy
go mod download
```

### Docker build fails

Make sure Docker daemon is running:
```bash
docker info
```

### Port 8080 already in use

```bash
# Change port
export SERVER_PORT=9090
go run ./cmd/server

# Or find and kill the process using 8080
# Linux/macOS:
lsof -i :8080
kill <PID>

# Windows PowerShell:
Get-NetTCPConnection -LocalPort 8080 | Select-Object OwningProcess
Stop-Process -Id <PID>
```

---

## How It Works

### Token Bucket

The token bucket maintains a counter of available tokens per key (user/IP). Tokens are replenished at a fixed rate up to a maximum capacity. Each request consumes one token. If no tokens are available, the request is rejected.

**Redis storage:** Hash with `tokens` and `last_refill` fields.

**Pros:** Allows short bursts of traffic, smooth rate limiting.

### Sliding Window Log

The sliding window tracks each request timestamp in a Redis sorted set. On each request, expired entries (outside the window) are removed, and if the count is under the limit, the request is allowed.

**Redis storage:** Sorted set with timestamp scores.

**Pros:** Precise counting, no boundary issues like fixed windows.

### Distributed Consistency

Both algorithms use **Redis Lua scripts** executed via `EVAL`/`EVALSHA`. Lua scripts run atomically on the Redis server, eliminating race conditions between check-and-update operations across distributed app instances.

## Algorithm Comparison

| Feature | Token Bucket | Sliding Window |
|---|---|---|
| Burst handling | Allows bursts up to capacity | Strict per-window limit |
| Memory usage | O(1) per key | O(n) per key (n = requests) |
| Precision | Approximate | Exact |
| Redis data type | Hash | Sorted Set |
| Best for | APIs with bursty traffic | Strict compliance requirements |

## License

MIT
