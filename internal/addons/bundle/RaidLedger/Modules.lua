-- RaidLedger modules (FR-RL-060): one way to add a part to the addon.
--
--   RaidLedger:RegisterModule("Name", {
--       api = 1,                                -- the RaidLedger.API the part needs
--       commands = { hello = function(rest) end },   -- /ledger hello ...
--       help = { "/ledger hello - ..." },             -- lines of /ledger help
--       messages = { ZZ = function(fields, sender) end },   -- addon message kinds
--       tab = { id, caption, panel, refresh, buttonName },  -- as ns.addTab takes it
--       onLoad = function(api) end,             -- once the saved data is loaded
--   })
--
-- A part's message handler gets a message only after Access.lua read it. It
-- checks the sender itself (api.trusts) and drops malformed fields (Addon
-- Forge SC-019). Clashes raise an error that names the part, never pass
-- silently. A part keeps its saved data in RaidLedger:ModuleDB(name), which
-- test mode puts aside with the raid's data (FR-RL-041).
local _, ns = ...

local API = 1
-- Message kinds the core (RaidLedger.lua) and Access.lua read themselves.
local RESERVED = { A = true, L = true, Q = true, W = true, T = true, D = true,
                   HQ = true, H = true, HW = true, E = true }
local FIELDS = { api = true, commands = true, help = true, messages = true, tab = true, onLoad = true }

local modules, order, messages = {}, {}, {}
local loaded = false

local function fail(name, text)
    error("RaidLedger module " .. tostring(name) .. ": " .. text, 3)
end

local function moduleDB(name)
    local db = ns.ensureDatabase()
    db.modules = db.modules or {}
    db.modules[name] = db.modules[name] or {}
    return db.modules[name]
end

local function apiFor(name)
    return {
        L = ns.L, say = ns.say, core = ns.core,
        db = function() return moduleDB(name) end,
        trusts = ns.trusts, mayEdit = ns.mayEdit,
        inTestMode = function() return ns.testMode and true or false end,
        addTab = ns.addTab, rowList = ns.rowList, setStatus = ns.setStatus,
    }
end

local function start(name)
    local spec = modules[name]
    if spec.onLoad and not spec.started then
        spec.started = true
        spec.onLoad(apiFor(name))
    end
end

RaidLedger = RaidLedger or {}
RaidLedger.API = API

function RaidLedger:RegisterModule(name, spec)
    if type(name) ~= "string" or not string.find(name, "^%a[%w_]*$") then
        fail(name, "needs a name of letters, digits and _")
    end
    if type(spec) ~= "table" then fail(name, "needs a table") end
    if modules[name] then fail(name, "is registered already") end
    for key in pairs(spec) do
        if not FIELDS[key] then fail(name, "has an unknown field " .. tostring(key)) end
    end
    if (spec.api or 1) > API then
        fail(name, "needs RaidLedger API " .. tostring(spec.api) .. ", this RaidLedger has " .. API)
    end
    -- Check everything before anything is added, so a refused part leaves no trace.
    for command, fn in pairs(spec.commands or {}) do
        if type(fn) ~= "function" then fail(name, "command " .. tostring(command) .. " is not a function") end
        if command == "help" or ns.commands[command] then fail(name, "command " .. command .. " is taken") end
    end
    for kind, fn in pairs(spec.messages or {}) do
        if type(kind) ~= "string" or not string.find(kind, "^%u%u?%u?$") then
            fail(name, "message kind " .. tostring(kind) .. " must be 1-3 capital letters")
        end
        if type(fn) ~= "function" then fail(name, "message kind " .. kind .. " needs a function") end
        if RESERVED[kind] or messages[kind] then fail(name, "message kind " .. kind .. " is taken") end
    end
    if spec.tab and not ns.addTab then fail(name, "has a tab, but the window is not loaded yet") end

    modules[name] = spec
    table.insert(order, name)
    for command, fn in pairs(spec.commands or {}) do ns.commands[command] = fn end
    for _, line in ipairs(spec.help or {}) do table.insert(ns.help, line) end
    for kind, fn in pairs(spec.messages or {}) do messages[kind] = fn end
    if spec.tab then
        local t = spec.tab
        spec.tabButton = ns.addTab(t[1], t[2], t[3], t[4], t[5])
    end
    if loaded then start(name) end
    return spec.tabButton
end

function RaidLedger:ModuleDB(name)
    if not modules[name] then error("RaidLedger:ModuleDB: no module " .. tostring(name), 2) end
    return moduleDB(name)
end

function RaidLedger:Modules()
    local names = {}
    for _, name in ipairs(order) do table.insert(names, name) end
    return names
end

-- The core passes every addon message that Access.lua did not consume.
function ns.moduleMessage(f, sender)
    local fn = messages[f[1]]
    if fn then fn(f, sender) return true end
end

local events = CreateFrame("Frame")
events:RegisterEvent("ADDON_LOADED")
events:SetScript("OnEvent", function(self, event, addon)
    if addon ~= "RaidLedger" then return end
    self:UnregisterEvent("ADDON_LOADED")
    loaded = true
    for _, name in ipairs(order) do start(name) end
end)
