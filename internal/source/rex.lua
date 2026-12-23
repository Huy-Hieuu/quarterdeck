-- Lists the terminals of all Rex sessions and the state their programs report.
-- Read-only: it opens, focuses and types nothing.
local term = "com.superlogical.terminal"
local out, down = {}, {}

local function read(host, api)
  local _, err = api.call("session.attach_all", { event_scope = "session" })
  if err then error(err, 0) end
  for _, s in ipairs(api.call("session.list").sessions or {}) do
    local listed = api.call("session.list_blocks", { session_id = s.session_id }) or {}
    for _, b in ipairs(listed.blocks or {}) do
      if b.creator_name == term and b.placement == "placed" then
        local args = { session_id = s.session_id, block_id = b.block_id }
        local status = api.block.call(term, "program_status", args)
        local best
        for _, r in ipairs(status and status.records or {}) do
          if not best or tostring(r.updated_at) > tostring(best.updated_at) then best = r end
        end
        if best then
          local title = api.block.call(term, "title", args)
          out[#out + 1] = {
            host = host, session = s.label, block = b.block_id, state = best.state,
            task = best.title, title = title and title.title, updated = best.updated_at,
          }
        end
      end
    end
  end
end

local ok, err = pcall(read, "", rex)
if not ok then error(tostring(err), 0) end
for _, label in ipairs(rex.servers() or {}) do
  if not pcall(function() read(label, rex.server(label)) end) then down[#down + 1] = label end
end
return { blocks = out, down = down }
