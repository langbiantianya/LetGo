plugin = {
  id = "apibay",
  name = "apibay.org",
  version = "1.0.0",
  description = "The Pirate Bay 公开 JSON 接口",
  categories = {0, 100, 200, 300, 400, 600},
}

function search(query, opts)
  local category = 0
  if opts and opts.category then
    category = opts.category
  end
  local url = "https://apibay.org/q.php?q=" .. url.escape(query)
    .. "&cat=" .. tostring(category)
  local resp, err = http.get(url, { headers = { ["User-Agent"] = "LetGo-Search/1.0" } })
  if err then return nil, err end
  if resp.status ~= 200 then return nil, "HTTP " .. tostring(resp.status) end

  local rows, decodeErr = json.decode(resp.body)
  if not rows then return nil, decodeErr or "invalid json" end
  local out = {}
  for _, r in ipairs(rows) do
    if r.id ~= "0" and r.id ~= 0 and r.info_hash and #r.info_hash == 40 then
      table.insert(out, {
        info_hash = r.info_hash,
        name = r.name,
        size = tonumber(r.size) or 0,
        seeders = tonumber(r.seeders) or 0,
        leechers = tonumber(r.leechers) or 0,
        added = tonumber(r.added) or 0,
        category = tonumber(r.category) or 0,
        num_files = tonumber(r.num_files) or 0,
        status = r.status,
      })
    end
  end
  return out
end
