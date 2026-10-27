package holdlock

import "github.com/redis/go-redis/v9"

// acquireMultiNightScript: all-or-nothing qua nhiều đêm (KEYS = các đêm).
// ARGV[1]=idem, ARGV[2]=soft_ttl, ARGV[3]=hard_ttl, ARGV[4..]=room bit indices.
// Pass 1 kiểm mọi đêm: bit đã có owner KHÁC idem còn trong hard TTL của CHÍNH nó -> ROOM_CONFLICT
// (không ghi gì). Hard TTL riêng = "s:<i>" - soft + hard: EXPIRE của key-đêm bị hold sau làm mới,
// nên key còn sống không có nghĩa bit cũ còn hiệu lực -> owner quá hạn bị ghi đè ở pass 2.
// Pass 2 mới ghi -> Redis chạy script đơn luồng => nguyên tử.
var acquireMultiNightScript = redis.NewScript(`
local idem = ARGV[1]
local soft = tonumber(ARGV[2])
local hard = tonumber(ARGV[3])
local now  = tonumber(redis.call("TIME")[1])

for k = 1, #KEYS do
  for a = 4, #ARGV do
    local owner = redis.call("HGET", KEYS[k], "r:" .. ARGV[a])
    if owner and owner ~= idem then
      local stamp = tonumber(redis.call("HGET", KEYS[k], "s:" .. ARGV[a]))
      if stamp == nil or stamp - soft + hard > now then
        return redis.error_reply("ROOM_CONFLICT")
      end
    end
  end
end

for k = 1, #KEYS do
  for a = 4, #ARGV do
    redis.call("HSET", KEYS[k], "r:" .. ARGV[a], idem)
    redis.call("HSET", KEYS[k], "s:" .. ARGV[a], now + soft)
  end
  redis.call("EXPIRE", KEYS[k], hard)
end
return "OK"
`)

// releaseMultiNightScript: model A — chỉ xóa bit do chính idem sở hữu.
// ARGV[1]=idem, ARGV[2..]=room bit indices. Đêm rỗng -> DEL key.
var releaseMultiNightScript = redis.NewScript(`
local idem = ARGV[1]
for k = 1, #KEYS do
  for a = 2, #ARGV do
    local owner = redis.call("HGET", KEYS[k], "r:" .. ARGV[a])
    if owner == idem then
      redis.call("HDEL", KEYS[k], "r:" .. ARGV[a], "s:" .. ARGV[a])
    end
  end
  if redis.call("HLEN", KEYS[k]) == 0 then
    redis.call("DEL", KEYS[k])
  end
end
return "OK"
`)
