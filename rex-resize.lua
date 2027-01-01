local block_id = rex.args.block_id
local size_file = rex.args.size_file
local tmp_file = rex.args.tmp_file

if type(block_id) ~= "string" or block_id == "" then
	error("missing block_id")
end
if type(size_file) ~= "string" or size_file == "" then
	error("missing size_file")
end
if type(tmp_file) ~= "string" or tmp_file == "" then
	error("missing tmp_file")
end

local last

local function write_size(rows, cols)
	if type(rows) ~= "number" or type(cols) ~= "number" then
		return
	end
	rows = math.floor(rows)
	cols = math.floor(cols)
	if rows <= 0 or cols <= 0 or rows > 4096 or cols > 4096 then
		return
	end
	local line = string.format("%d %d", rows, cols)
	if line == last then
		return
	end
	local f = io.open(tmp_file, "w")
	if not f then
		return
	end
	local ok = f:write(line .. "\n")
	local closed = f:close()
	if ok and closed then
		if os.rename(tmp_file, size_file) then
			last = line
		else
			os.remove(tmp_file)
		end
	else
		os.remove(tmp_file)
	end
end

rex.on("terminal.size_changed", function(ctx, ev)
	local ev_block = (ev and ev.block_id) or (ctx and ctx.block_id)
	if ev_block ~= block_id then
		return
	end
	write_size(ev.rows, ev.columns)
end)
