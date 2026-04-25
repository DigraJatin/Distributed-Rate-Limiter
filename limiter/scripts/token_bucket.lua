-- Token Bucket Algorithm (Atomic Lua Script)
--
-- HOW TOKEN BUCKET WORKS:
-- Imagine a bucket that holds tokens. It starts full. Each request takes 1 token out.
-- Tokens are added back at a steady rate (e.g., 1 per second). If the bucket is empty,
-- the request is denied. The bucket can never exceed its max capacity.
--
-- WHY REDIS HASH?
-- We store two values per key using a Redis hash (like a dictionary/map):
--   - "tokens":      current number of tokens in the bucket
--   - "last_refill": timestamp of the last time we calculated a refill
-- HMGET reads both values in one command. HMSET writes both in one command.
--
-- KEYS[1] = rate limit key (e.g., "rate_limit:tb:ip:192.168.1.1")
-- ARGV[1] = bucket capacity (e.g., 10)
-- ARGV[2] = refill rate in tokens per second (e.g., 1)
-- ARGV[3] = current time in milliseconds
--
-- Returns: {allowed (0/1), remaining_tokens}

local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

-- Step 1: Get current bucket state from Redis.
-- HMGET returns multiple hash fields at once. Returns nil for missing fields.
local bucket = redis.call('HMGET', key, 'tokens', 'last_refill')
local tokens = tonumber(bucket[1])       -- Current tokens (nil if first request)
local last_refill = tonumber(bucket[2])  -- Last refill time (nil if first request)

-- Step 2: Initialize if this is the first request for this key.
-- The bucket starts full — the user gets their entire quota immediately.
if tokens == nil then
    tokens = capacity
    last_refill = now
end

-- Step 3: Calculate how many tokens to add based on elapsed time.
-- Example: rate=2 tokens/sec, elapsed=1500ms → new_tokens = floor(1500 * 2 / 1000) = 3
-- math.floor ensures we only add whole tokens (no fractional tokens).
local elapsed_ms = now - last_refill
local new_tokens = math.floor(elapsed_ms * rate / 1000)

-- Only update last_refill if we actually added tokens (avoids losing fractional time).
if new_tokens > 0 then
    -- math.min caps the total at capacity — the bucket can't overflow.
    tokens = math.min(capacity, tokens + new_tokens)
    last_refill = now
end

-- Step 4: Try to consume a token.
local allowed = 0
if tokens > 0 then
    tokens = tokens - 1  -- Consume one token
    allowed = 1          -- Request is allowed
end

-- Step 5: Save updated state back to Redis.
-- HMSET writes multiple hash fields at once.
-- EXPIRE sets a TTL so inactive keys are automatically cleaned up.
-- TTL = 2x the time it takes to fully refill the bucket (generous buffer).
local ttl = math.ceil(capacity / rate) * 2
redis.call('HMSET', key, 'tokens', tokens, 'last_refill', last_refill)
redis.call('EXPIRE', key, ttl)

return {allowed, tokens}
