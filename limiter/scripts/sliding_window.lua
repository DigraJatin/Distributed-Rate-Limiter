-- Sliding Window Log Algorithm (Atomic Lua Script)
--
-- WHY LUA IN REDIS?
-- Redis executes Lua scripts atomically — no other command can run in between.
-- This prevents race conditions when multiple servers check the same key simultaneously.
-- Without atomicity: Server A reads count=9, Server B reads count=9, both allow → limit exceeded!
-- With Lua script: Only one runs at a time, so the count is always accurate.
--
-- HOW REDIS SORTED SETS WORK:
-- A sorted set stores members with scores. Here:
--   - Member = unique request ID (timestamp + random number)
--   - Score  = request timestamp in milliseconds
-- We can efficiently query "all entries with score between X and Y" (= requests in the time window).
--
-- KEYS[1] = rate limit key (the sorted set in Redis, e.g., "rate_limit:sw:ip:192.168.1.1")
-- ARGV[1] = max allowed requests in window (e.g., 10)
-- ARGV[2] = window size in milliseconds (e.g., 60000 for 60 seconds)
-- ARGV[3] = current time in milliseconds
--
-- Returns: {allowed (0/1), current_count, oldest_entry_timestamp}

local key = KEYS[1]
local limit = tonumber(ARGV[1])     -- Convert string arguments to numbers
local window_ms = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

-- Step 1: Remove entries outside the current window.
-- If window is 60s and now is t=100s, remove everything before t=40s.
-- ZREMRANGEBYSCORE removes all sorted set members with scores in the given range.
-- '-inf' means negative infinity (= the beginning of time).
local window_start = now - window_ms
redis.call('ZREMRANGEBYSCORE', key, '-inf', window_start)

-- Step 2: Count how many requests are in the current window.
-- ZCARD returns the number of members in the sorted set.
local count = redis.call('ZCARD', key)

local allowed = 0
local oldest = 0

-- Step 3: If under the limit, add this request and allow it.
if count < limit then
    -- ZADD adds a member to the sorted set with the given score.
    -- We use "now-<random>" as the member to ensure uniqueness (two requests at the
    -- exact same millisecond won't collide).
    redis.call('ZADD', key, now, now .. '-' .. math.random(1000000))
    count = count + 1
    allowed = 1
end

-- Step 4: Get the oldest entry's timestamp for retry-after calculation.
-- ZRANGE key 0 0 WITHSCORES returns the member with the lowest score (= oldest request).
local oldest_entries = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
if #oldest_entries >= 2 then
    oldest = tonumber(oldest_entries[2]) -- [1]=member, [2]=score (timestamp)
end

-- Step 5: Set TTL so Redis automatically cleans up keys for inactive users.
-- PEXPIRE sets expiration in milliseconds. We add 1 second buffer.
redis.call('PEXPIRE', key, window_ms + 1000)

-- Return results as a Lua table (Redis converts this to a multi-bulk reply).
return {allowed, count, oldest}
