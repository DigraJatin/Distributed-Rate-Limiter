-- Sliding Window Log Algorithm (Atomic Lua Script)
-- KEYS[1] = rate limit key (sorted set)
-- ARGV[1] = max allowed requests in window
-- ARGV[2] = window size in milliseconds
-- ARGV[3] = current time in milliseconds
--
-- Returns: {allowed (0/1), current_count, oldest_entry_timestamp}

local key = KEYS[1]
local limit = tonumber(ARGV[1])
local window_ms = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

-- Remove entries outside the current window
local window_start = now - window_ms
redis.call('ZREMRANGEBYSCORE', key, '-inf', window_start)

-- Count current requests in window
local count = redis.call('ZCARD', key)

local allowed = 0
local oldest = 0

if count < limit then
    -- Add current request with timestamp as score and unique member
    redis.call('ZADD', key, now, now .. '-' .. math.random(1000000))
    count = count + 1
    allowed = 1
end

-- Get oldest entry for retry-after calculation
local oldest_entries = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
if #oldest_entries >= 2 then
    oldest = tonumber(oldest_entries[2])
end

-- Set TTL to window size + buffer
redis.call('PEXPIRE', key, window_ms + 1000)

return {allowed, count, oldest}
