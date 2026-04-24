-- Token Bucket Algorithm (Atomic Lua Script)
-- KEYS[1] = rate limit key
-- ARGV[1] = bucket capacity
-- ARGV[2] = refill rate (tokens per second)
-- ARGV[3] = current time in milliseconds
--
-- Returns: {allowed (0/1), remaining_tokens}

local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

-- Get current state
local bucket = redis.call('HMGET', key, 'tokens', 'last_refill')
local tokens = tonumber(bucket[1])
local last_refill = tonumber(bucket[2])

-- Initialize if first request
if tokens == nil then
    tokens = capacity
    last_refill = now
end

-- Calculate tokens to add based on elapsed time
local elapsed_ms = now - last_refill
local new_tokens = math.floor(elapsed_ms * rate / 1000)

if new_tokens > 0 then
    tokens = math.min(capacity, tokens + new_tokens)
    last_refill = now
end

-- Try to consume a token
local allowed = 0
if tokens > 0 then
    tokens = tokens - 1
    allowed = 1
end

-- Persist state with TTL (2x the time to fill bucket)
local ttl = math.ceil(capacity / rate) * 2
redis.call('HMSET', key, 'tokens', tokens, 'last_refill', last_refill)
redis.call('EXPIRE', key, ttl)

return {allowed, tokens}
