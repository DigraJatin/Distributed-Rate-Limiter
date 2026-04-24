# System Architecture - High Level Flow

```
┌─────────────────────────────────────────────────────────────────────┐
│                        CLIENT REQUESTS                              │
│              (Browser / Mobile App / API Consumer)                   │
└──────────────────────────────┬──────────────────────────────────────┘
                               │
                               ▼
┌─────────────────────────────────────────────────────────────────────┐
│                     LOAD BALANCER / GATEWAY                         │
│                  (Forwards X-Forwarded-For header)                  │
└──────────────────────────────┬──────────────────────────────────────┘
                               │
              ┌────────────────┼────────────────┐
              ▼                ▼                ▼
┌──────────────────┐ ┌──────────────────┐ ┌──────────────────┐
│  App Instance 1  │ │  App Instance 2  │ │  App Instance N  │
│  ┌────────────┐  │ │  ┌────────────┐  │ │  ┌────────────┐  │
│  │ HTTP Server│  │ │  │ HTTP Server│  │ │  │ HTTP Server│  │
│  └─────┬──────┘  │ │  └─────┬──────┘  │ │  └─────┬──────┘  │
│        ▼         │ │        ▼         │ │        ▼         │
│  ┌────────────┐  │ │  ┌────────────┐  │ │  ┌────────────┐  │
│  │ Rate Limit │  │ │  │ Rate Limit │  │ │  │ Rate Limit │  │
│  │ Middleware │  │ │  │ Middleware │  │ │  │ Middleware │  │
│  └─────┬──────┘  │ │  └─────┬──────┘  │ │  └─────┬──────┘  │
│        │         │ │        │         │ │        │         │
└────────┼─────────┘ └────────┼─────────┘ └────────┼─────────┘
         │                    │                    │
         └────────────────────┼────────────────────┘
                              │
                              ▼
              ┌───────────────────────────────┐
              │        REDIS CLUSTER          │
              │   (Shared State Store)        │
              │                               │
              │  ┌─────────────────────────┐  │
              │  │   Lua Scripts Execute   │  │
              │  │   Atomically (EVAL)     │  │
              │  └─────────────────────────┘  │
              │                               │
              │  Key: rate_limit:{algo}:{id}  │
              └───────────────────────────────┘
```

# Request Flow Diagram

```
Client                    Server                   Middleware               Redis
  │                         │                         │                      │
  │──── HTTP Request ──────▶│                         │                      │
  │                         │── Extract Key ─────────▶│                      │
  │                         │  (IP / User-ID)         │                      │
  │                         │                         │── EVALSHA Lua ──────▶│
  │                         │                         │   Script             │
  │                         │                         │                      │
  │                         │                         │   ┌──────────────┐   │
  │                         │                         │   │ Atomic Check │   │
  │                         │                         │   │ + Update     │   │
  │                         │                         │   └──────────────┘   │
  │                         │                         │                      │
  │                         │                         │◀─ {allowed, remain}──│
  │                         │                         │                      │
  │                         │◀─ Set Rate Headers ─────│                      │
  │                         │   X-RateLimit-Limit     │                      │
  │                         │   X-RateLimit-Remaining │                      │
  │                         │                         │                      │
  │  [If Allowed]           │                         │                      │
  │◀──── 200 OK ───────────│                         │                      │
  │                         │                         │                      │
  │  [If Denied]            │                         │                      │
  │◀──── 429 Too Many ─────│                         │                      │
  │      + Retry-After      │                         │                      │
```

# Token Bucket Algorithm Flow

```
                    ┌───────────────────────┐
                    │   Incoming Request    │
                    └───────────┬───────────┘
                                │
                                ▼
                    ┌───────────────────────┐
                    │  HMGET bucket state   │
                    │  (tokens, last_refill)│
                    └───────────┬───────────┘
                                │
                                ▼
                    ┌───────────────────────┐
                    │  First request?       │
                    │  Initialize bucket    │
                    │  tokens = capacity    │
                    └───────────┬───────────┘
                                │
                                ▼
                    ┌───────────────────────┐
                    │  Calculate elapsed    │
                    │  time since refill    │
                    └───────────┬───────────┘
                                │
                                ▼
                    ┌───────────────────────┐
                    │  Add new tokens       │
                    │  min(cap, tokens +    │
                    │  elapsed * rate)      │
                    └───────────┬───────────┘
                                │
                                ▼
                    ┌───────────────────────┐
                    │  tokens > 0 ?         │
                    └────┬─────────────┬────┘
                    YES  │             │  NO
                         ▼             ▼
              ┌──────────────┐  ┌──────────────┐
              │ tokens -= 1  │  │   DENIED     │
              │  ALLOWED     │  │ Return 429   │
              └──────┬───────┘  └──────┬───────┘
                     │                 │
                     └────────┬────────┘
                              ▼
                    ┌───────────────────────┐
                    │  HMSET + EXPIRE       │
                    │  Persist new state    │
                    └───────────────────────┘
```

# Sliding Window Algorithm Flow

```
                    ┌───────────────────────┐
                    │   Incoming Request    │
                    └───────────┬───────────┘
                                │
                                ▼
                    ┌───────────────────────┐
                    │  ZREMRANGEBYSCORE     │
                    │  Remove expired       │
                    │  entries < (now - W)  │
                    └───────────┬───────────┘
                                │
                                ▼
                    ┌───────────────────────┐
                    │  ZCARD               │
                    │  Count entries in     │
                    │  current window       │
                    └───────────┬───────────┘
                                │
                                ▼
                    ┌───────────────────────┐
                    │  count < limit ?      │
                    └────┬─────────────┬────┘
                    YES  │             │  NO
                         ▼             ▼
              ┌──────────────┐  ┌──────────────┐
              │ ZADD request │  │   DENIED     │
              │ timestamp    │  │ Return 429   │
              │ ALLOWED      │  │ + Retry-After│
              └──────┬───────┘  └──────┬───────┘
                     │                 │
                     └────────┬────────┘
                              ▼
                    ┌───────────────────────┐
                    │  PEXPIRE key          │
                    │  TTL = window + 1s    │
                    └───────────────────────┘
```

# Low-Level Design (LLD) - Class/Package Diagram

```
┌─────────────────────────────────────────────────────────────────┐
│                          cmd/server                             │
│  ┌───────────────────────────────────────────────────────────┐  │
│  │ main.go                                                   │  │
│  │  - Load config                                            │  │
│  │  - Connect Redis                                          │  │
│  │  - Initialize limiter (token_bucket | sliding_window)     │  │
│  │  - Start HTTP server with graceful shutdown               │  │
│  └───────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────┘
         │ uses            │ uses              │ uses
         ▼                 ▼                   ▼
┌─────────────┐  ┌──────────────────┐  ┌──────────────────────┐
│   config    │  │     redis        │  │      handler         │
│             │  │                  │  │                      │
│ Config      │  │ Client          │  │ Handler              │
│  .ServerPort│  │  .RDB           │  │  .HealthCheck()      │
│  .RedisAddr │  │  .NewClient()   │  │  .Ping()             │
│  .Algorithm │  │  .Close()       │  │  .Resource()         │
│  .RateLimit │  │                 │  │  .CheckLimit()       │
│  ...        │  │                 │  │ NewRouter()          │
│ Load()      │  │                 │  │ LoggingMiddleware()  │
└─────────────┘  └────────┬────────┘  └──────────┬───────────┘
                          │                      │
                          ▼                      │ uses
               ┌────────────────────┐            │
               │     limiter        │◀───────────┘
               │                    │
               │ <<interface>>      │
               │ RateLimiter        │
               │  .Allow(ctx, key)  │
               │  .Name()           │
               │                    │
               │ ┌────────────────┐ │
               │ │ TokenBucket    │ │
               │ │  .rdb          │ │
               │ │  .capacity     │ │
               │ │  .rate         │ │
               │ │  .script (Lua) │ │
               │ └────────────────┘ │
               │ ┌────────────────┐ │
               │ │ SlidingWindow  │ │
               │ │  .rdb          │ │
               │ │  .limit        │ │
               │ │  .window       │ │
               │ │  .script (Lua) │ │
               │ └────────────────┘ │
               └────────────────────┘
                          ▲
                          │ uses
               ┌────────────────────┐
               │    middleware      │
               │                    │
               │ RateLimitMiddleware│
               │  .limiter          │
               │  .keyFunc          │
               │  .Wrap(handler)    │
               │                    │
               │ IPKeyFunc()        │
               │ UserKeyFunc()      │
               │ CompositeKeyFunc() │
               └────────────────────┘
```

# Redis Data Structures

```
Token Bucket:
┌─────────────────────────────────────────────────┐
│  Key: rate_limit:tb:{identifier}                │
│  Type: Hash                                     │
│  ┌─────────────┬─────────────────────────────┐  │
│  │ Field       │ Description                 │  │
│  ├─────────────┼─────────────────────────────┤  │
│  │ tokens      │ Current available tokens    │  │
│  │ last_refill │ Timestamp of last refill ms │  │
│  └─────────────┴─────────────────────────────┘  │
│  TTL: 2 * (capacity / rate) seconds             │
└─────────────────────────────────────────────────┘

Sliding Window:
┌─────────────────────────────────────────────────┐
│  Key: rate_limit:sw:{identifier}                │
│  Type: Sorted Set                               │
│  ┌──────────────────┬────────────────────────┐  │
│  │ Score            │ Member                 │  │
│  ├──────────────────┼────────────────────────┤  │
│  │ timestamp_ms     │ {ts}-{random}          │  │
│  │ timestamp_ms     │ {ts}-{random}          │  │
│  │ ...              │ ...                    │  │
│  └──────────────────┴────────────────────────┘  │
│  TTL: window_size + 1 second                    │
└─────────────────────────────────────────────────┘
```
