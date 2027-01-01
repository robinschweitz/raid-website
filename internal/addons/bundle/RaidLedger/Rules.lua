-- RaidLedger loot assignment: the shard rule (FR-RL-038), counted shards
-- (FR-RL-039) and the collector (FR-RL-065).
-- The shard rule hands every Shadowfrost Shard to a fixed player (the raider
-- on the legendary quest) as soon as the master looter opens the corpse; the
-- award is `given` without a spec and counts for nobody. Since 2026-12-02 a
-- rule exists only for the shard (the user's decision), and the collector
-- takes everything else that reaches BEUTE: it is parked with the collector
-- (the master looter unless a name is set), an open item to be rolled later.
-- Both go through GiveMasterLoot like any hand-out, so the core records them
-- only when the server's loot line confirms it. They are off by default, act
-- only on an editor's ledger while that player is the master looter, never in
-- test mode, and never touch an item that is being rolled, was won or was put
-- aside. Live (2026-12-02): the server sends the candidates after LOOT_OPENED,
-- and of three hand-outs at once one got lost, so the ledger's ticker calls
-- rules.onLootOpened again while the window is open; items go one at a time,
-- and a hand-out the server did not answer is tried again.
-- Since 2026-12-06 the bloods for the Shadowmourne quest (Festergut's and
-- Rotface's Acidic Blood) have a rule of their own (FR-RL-068): same switch,
-- same hand-out, their own player (empty: the shard player).
local _, ns = ...
local L = ns.L

local SHARD = 50274    -- Shadowfrost Shard
local BLOOD = { [50226] = true, [50231] = true }   -- Festergut's / Rotface's Acidic Blood
local RETRY = 3        -- seconds without an answer before a hand-out is tried again
local TRIES = 3

local rules = {}
ns.rules = rules

local function db()
    local data = ns.ensureDatabase()
    data.rules = data.rules or {}
    data.rules.items = data.rules.items or {}
    return data.rules
end

local function itemID(link)
    if type(link) == "number" then return link end
    if type(link) ~= "string" then return nil end
    return tonumber(string.match(link, "item:(%d+)")) or tonumber(string.match(link, "^%s*(%d+)%s*$"))
end

local function linkOf(id, link)
    if link and string.find(link, "|H") then return link end
    local _, known = GetItemInfo(id)
    return known or ("item:" .. id)
end

function rules.enabled() return db().enabled and true or false end
function rules.announces() return not db().quiet end
function rules.setEnabled(on) db().enabled = on and true or nil end
function rules.setAnnounce(on) db().quiet = not on or nil end

-- The shard rule. Rules for other items, saved before 2026-12-02, are ignored.
local function shardRule() return db().items[SHARD] end
function rules.shardName() local rule = shardRule() return rule and rule.name end
function rules.setShard(name)
    name = ns.field(ns.trim(name or ""))
    db().items[SHARD] = name ~= "" and { name = name, link = linkOf(SHARD) } or nil
end

-- The blood rule (FR-RL-068): its own player, else the shard player.
function rules.isBlood(id) return BLOOD[itemID(id) or 0] and true or false end
function rules.bloodSetName() return db().blood end
function rules.bloodName() return db().blood or rules.shardName() end
function rules.setBlood(name)
    name = ns.field(ns.trim(name or ""))
    db().blood = name ~= "" and name or nil
end

-- ruleName: the player a rule hands item `id` to, and the rule ("shard" or "blood").
local function ruleName(id)
    if id == SHARD then return rules.shardName(), "shard" end
    if id and BLOOD[id] then return rules.bloodName(), "blood" end
end
rules.ruleName = function(item) return ruleName(itemID(item)) end

-- rules.add / rules.remove: the chat commands; false with a reason when refused.
function rules.add(item, name)
    if ns.mayEdit and not ns.mayEdit() then return false, ns.deniedText() end
    local id = itemID(item)
    name = ns.field(ns.trim(name or ""))
    if not id or name == "" then return false, L["usage: /ledger rule add <item link or ID> <name>"] end
    if BLOOD[id] then
        rules.setBlood(name)
        return true, string.format(L["rule: %s goes to %s."], linkOf(id, item), name)
    end
    if id ~= SHARD then return false, L["only Shadowfrost Shards and the Acidic Bloods have a rule; the collector takes everything else."] end
    db().items[id] = { name = name, link = linkOf(id, item) }
    return true, string.format(L["rule: %s goes to %s."], linkOf(id, item), name)
end

function rules.remove(item)
    if ns.mayEdit and not ns.mayEdit() then return false, ns.deniedText() end
    local id = itemID(item)
    if id and BLOOD[id] and db().blood then
        db().blood = nil
        return true, string.format(L["rule removed: %s."], linkOf(id))
    end
    if not id or not db().items[id] then return false, L["no rule for that item."] end
    local rule = db().items[id]
    db().items[id] = nil
    return true, string.format(L["rule removed: %s."], rule.link or id)
end

-- rules.list: the shard and blood rules as { { id, name, link } }, or {}.
function rules.list()
    local list, rule = {}, shardRule()
    if rule then table.insert(list, { id = SHARD, name = rule.name, link = linkOf(SHARD, rule.link) }) end
    if rules.bloodName() then
        for _, id in ipairs({ 50226, 50231 }) do
            table.insert(list, { id = id, name = rules.bloodName(), link = linkOf(id) })
        end
    end
    return list
end

-- The collector (FR-RL-065): off by default; without a name, the master looter.
-- rules.reset (FR-RL-069): NEW RAID puts every ITEM RULES setting back to its
-- default, so a collector left on never hands out the next raid's loot at once.
function rules.reset()
    local data = db()
    data.enabled, data.quiet, data.collect, data.collector, data.blood = nil, nil, nil, nil, nil
    data.items = {}
    ns.say(L["the item rules are back to their defaults (collector and shard rule off, no names)."])
    if rules.refresh then rules.refresh() end
end

function rules.collecting() return db().collect and true or false end

-- rules.summary: who gets loot by rule now, as display names (FR-RL-070):
-- collector, shards, blood; L["off"] for a rule that is off.
function rules.summary()
    local off = L["off"]
    local data = db()
    local collector = data.collect and (data.collector or ns.playerName()) or off
    local on = data.enabled
    local shard = data.items[SHARD] and data.items[SHARD].name
    local shards = on and shard or off
    local blood = on and (data.blood or shard) or off
    return collector, shards, blood
end
function rules.collectorName() return db().collector end
function rules.collector() return db().collector or ns.playerName() end
function rules.setCollecting(on) db().collect = on and true or nil end
function rules.setCollector(name)
    name = ns.field(ns.trim(name or ""))
    db().collector = name ~= "" and name or nil
end

-- An item that may still be handed out: not rolled, won or set aside ...
local function free(entry)
    return entry and not entry.endsAt and not entry.winner and not entry.winners and not entry.nobody
        and not entry.rollLog and not entry.later and not entry.record and not entry.disenchanter
        and not entry.free
end
-- ... and not handed out by rule or collector yet.
local function untouched(entry)
    return free(entry) and not entry.ruleTarget and not entry.collectTarget
end

-- rules.waitingFor: the shard rule's player for a shard in BEUTE that the rule
-- has not handed out yet (shown as RULE -> name), else nil.
function rules.waitingFor(entry)
    if not rules.enabled() or not untouched(entry) then return nil end
    return (ruleName(itemID(entry.item)))
end

-- rules.lockedFor: the shard rule's player while the rule owns a shard in
-- BEUTE (waiting or being handed out): BEUTE and the master-loot popup offer
-- no roll or hand-out for it (raid feedback 2026-12-04). SPLITTER: AUS
-- gives it back to the master looter.
function rules.lockedFor(entry)
    if not entry or not rules.enabled() or not free(entry) then return nil end
    return ruleName(itemID(entry.item))
end

-- Who gets the item in `slot`: the shard rule's player, else the collector.
local function targetOf(info, ruleOn, collector)
    local name = ruleOn and ruleName(itemID(info.link))
    if name then return name, "rule" end
    if collector then return collector, "collect" end
end

local attempts = {}   -- loot slot -> { link, at, tries }: this window's hand-outs

function rules.onLootClosed() attempts = {} end

local function warn(entry, kind, target, link)
    if entry.warned then return end
    entry.warned = true
    local text = string.format(kind == "rule"
        and L["Rule: %s cannot receive %s (not a master-loot candidate); it stays in BEUTE."]
        or L["Collector: %s cannot receive %s (not a master-loot candidate); it stays in BEUTE."], target, link)
    ns.setStatus(text)
    ns.say(text)
end

local function give(hooks, slot, info, entry, mark, target, kind, index, tried, now)
    attempts[slot] = { link = info.link, at = now, tries = (tried and tried.tries or 0) + 1 }
    entry[mark] = target
    if kind == "collect" then hooks.park(slot) end
    GiveMasterLoot(slot, index)
end

-- rules.onLootOpened hands the next shard to the shard rule's player, else the
-- next item to the collector: one at a time, each once the last was answered.
function rules.onLootOpened()
    local hooks = ns.ruleHooks
    local ruleOn, collectOn = rules.enabled(), rules.collecting()
    if not (ruleOn or collectOn) or ns.testMode or not hooks or not hooks.isMasterLooter() then return end
    if ns.mayEdit and not ns.mayEdit() then return end
    -- The candidate list comes from the server a moment after the window opens.
    if not hooks.hasCandidates() or hooks.busy(RETRY) then return end
    local collector = collectOn and rules.collector()
    local now = GetTime()
    local slots = {}
    for slot in pairs(hooks.slots()) do table.insert(slots, slot) end
    table.sort(slots)
    -- Items not tried yet go before a retry, so an item the server never
    -- answers (a second Acidic Blood, live run c71bb0403d5e) holds back no
    -- other item behind it (FR-RL-065, 2026-12-07).
    local retry
    for _, slot in ipairs(slots) do
        local info = hooks.slots()[slot]
        local entry = info.entry
        local target, kind = targetOf(info, ruleOn, collector)
        local tried = attempts[slot]
        if tried and tried.link ~= info.link then tried, attempts[slot] = nil, nil end
        if target and GetLootSlotLink(slot) == info.link then
            local mark = kind == "rule" and "ruleTarget" or "collectTarget"
            -- The last try got no answer either: tell the group once (FR-RL-065, 2026-12-07).
            if tried and not tried.reported and tried.tries >= TRIES and now - tried.at >= RETRY
                and free(entry) and entry[mark] == target then
                tried.reported = true
                hooks.announce(string.format(L["[Loot] %s could not be handed to %s after %d tries; hand it out by hand."],
                    info.link, target, TRIES))
            end
            -- A bundle's other copies follow the first one's target.
            local fresh = not tried and not hooks.pending(slot)
                and (untouched(entry) or (free(entry) and entry[mark] == target))
            local again = tried and now - tried.at >= RETRY and tried.tries < TRIES and free(entry)
                and entry[mark] == target
            if fresh or again then
                local index = hooks.candidateIndex(target)
                if not index then
                    warn(entry, kind, target, info.link)
                elseif fresh then
                    give(hooks, slot, info, entry, mark, target, kind, index, nil, now)
                    return   -- one at a time: the next once the server has answered
                elseif not retry then
                    retry = { slot, info, entry, mark, target, kind, index, tried }
                end
            end
        end
    end
    if retry then
        local slot, info, entry, mark, target, kind, index, tried = unpack(retry)
        hooks.drop(slot)
        give(hooks, slot, info, entry, mark, target, kind, index, tried, now)
    end
end

---------------------------------------------------------------------------
-- Counted items (FR-RL-039): per raid, from its awards.
---------------------------------------------------------------------------
function rules.countedIDs()
    return { [SHARD] = true, [50226] = true, [50231] = true }
end

-- rules.count: { { id, link, total, players = { { name, count } } } } of `raid`.
function rules.count(raid)
    local ids, byID, order = rules.countedIDs(), {}, {}
    for _, record in ipairs(raid and raid.history or {}) do
        local id = record.itemID or itemID(record.item)
        if id and ids[id] and record.state ~= "deleted" then
            local entry = byID[id]
            if not entry then
                entry = { id = id, link = linkOf(id, record.item), total = 0, byName = {}, players = {} }
                byID[id] = entry
                table.insert(order, entry)
            end
            entry.total = entry.total + 1
            local name = record.recipient or "?"
            if not entry.byName[ns.lower(name)] then
                entry.byName[ns.lower(name)] = { name = name, count = 0 }
                table.insert(entry.players, entry.byName[ns.lower(name)])
            end
            entry.byName[ns.lower(name)].count = entry.byName[ns.lower(name)].count + 1
        end
    end
    table.sort(order, function(a, b) return a.id < b.id end)
    for _, entry in ipairs(order) do
        table.sort(entry.players, function(a, b)
            if a.count ~= b.count then return a.count > b.count end
            return ns.lower(a.name) < ns.lower(b.name)
        end)
    end
    return order
end

-- rules.countedSuffix: "  |  4x [Shadowfrost Shard]" for a heading, or "".
function rules.countedSuffix(raid)
    local parts = {}
    for _, entry in ipairs(rules.count(raid)) do table.insert(parts, entry.total .. "x " .. entry.link) end
    if table.getn(parts) == 0 then return "" end
    return "  |  " .. table.concat(parts, ", ")
end

-- rules.countedLines: "[Shadowfrost Shard]: 4 (Tank 3, Heal 1)" per counted item.
function rules.countedLines(raid)
    local lines = {}
    for _, entry in ipairs(rules.count(raid)) do
        local names = {}
        for _, player in ipairs(entry.players) do table.insert(names, player.name .. " " .. player.count) end
        table.insert(lines, string.format("%s: %d (%s)", entry.link, entry.total, table.concat(names, ", ")))
    end
    return lines
end

---------------------------------------------------------------------------
-- The ITEM RULES window (SETTINGS > ITEM RULES, or /ledger rules): the
-- collector above, the shard rule below.
---------------------------------------------------------------------------
-- A narrow window of its own in the middle of the screen, movable, closed
-- with Escape (raid feedback 2026-12-04: it was large and beside the ledger).
local window = CreateFrame("Frame", "RaidLedgerRulesWindow", UIParent)
window:SetWidth(232)
window:SetHeight(298)
window:SetPoint("CENTER", UIParent, "CENTER", 0, 0)
window:SetFrameStrata("DIALOG")
window:SetToplevel(true)
window:SetClampedToScreen(true)
window:EnableMouse(true)
window:SetMovable(true)
window:RegisterForDrag("LeftButton")
window:SetScript("OnDragStart", function(self) self:StartMoving() end)
window:SetScript("OnDragStop", function(self) self:StopMovingOrSizing() end)
ns.makeBackdrop(window, 0.018, 0.031, 0.055, 0.97)
window:Hide()
table.insert(UISpecialFrames, "RaidLedgerRulesWindow")

local title = ns.label(window, "GameFontNormal", 12, {0.54, 0.88, 1.00})
title:SetPoint("TOPLEFT", window, "TOPLEFT", 12, -12)
title:SetText(L["ITEM RULES"])
local close = ns.flatButton(window, "X", 22, "RaidLedgerRulesClose")
close:SetHeight(20)
close:SetPoint("TOPRIGHT", window, "TOPRIGHT", -8, -8)
close:SetScript("OnClick", function() window:Hide() end)

local function box(name, caption, y)
    local text = ns.label(window, "GameFontNormalSmall", 10, {0.75, 0.85, 0.92})
    text:SetPoint("TOPLEFT", window, "TOPLEFT", 12, y - 5)
    text:SetText(caption)
    local edit = CreateFrame("EditBox", name, window, "InputBoxTemplate")
    edit:SetPoint("TOPLEFT", window, "TOPLEFT", 72, y)
    edit:SetWidth(142)
    edit:SetHeight(22)
    edit:SetAutoFocus(false)
    edit:SetMaxLetters(24)
    edit:SetScript("OnEscapePressed", function(self) self:ClearFocus() end)
    edit:SetScript("OnEnterPressed", function(self) self:ClearFocus() end)
    return edit
end

local function hint(name, y, text)
    local label = ns.label(window, "GameFontNormalSmall", 9, {0.45, 0.60, 0.68}, name)
    label:SetPoint("TOPLEFT", window, "TOPLEFT", 12, y)
    label:SetPoint("RIGHT", window, "RIGHT", -12, 0)
    label:SetJustifyH("LEFT")
    label:SetText(text)
    return label
end

-- The collector (FR-RL-065).
local collectButton = ns.flatButton(window, L["COLLECT: OFF"], 101, "RaidLedgerCollectToggle")
collectButton:SetHeight(20)
collectButton:SetPoint("TOPLEFT", window, "TOPLEFT", 12, -36)
local announceButton = ns.flatButton(window, L["ANNOUNCE: ON"], 101, "RaidLedgerRulesAnnounce")
announceButton:SetHeight(20)
announceButton:SetPoint("LEFT", collectButton, "RIGHT", 6, 0)
local collectBox = box("RaidLedgerCollectName", L["Collector"], -62)
ns.attachNameMenu(collectBox, "RaidLedgerCollectNameMenu", "RaidLedgerCollectNameRaid")
hint("RaidLedgerCollectHint", -88,
    L["Empty: you. Every item in BEUTE without the shard rule goes to this player as an open item, rolled later."])

-- The shard rule (FR-RL-038).
local onButton = ns.flatButton(window, L["SHARDS: OFF"], 101, "RaidLedgerRulesToggle")
onButton:SetHeight(20)
onButton:SetPoint("TOPLEFT", window, "TOPLEFT", 12, -126)
local nameBox = box("RaidLedgerRuleName", L["Shards"], -152)
ns.attachNameMenu(nameBox, "RaidLedgerRuleNameMenu", "RaidLedgerRuleNameRaid")   -- FR-RL-061/062
hint("RaidLedgerRuleHint", -178, L["Shadowfrost Shards go to this player and count for nobody."])

-- The blood rule (FR-RL-068): Festergut's and Rotface's Acidic Blood.
local bloodBox = box("RaidLedgerRuleBlood", L["Blood"], -204)
ns.attachNameMenu(bloodBox, "RaidLedgerRuleBloodMenu", "RaidLedgerRuleBloodRaid")
hint("RaidLedgerRuleBloodHint", -230,
    L["Empty: like Shards. Festergut's and Rotface's Acidic Blood (Shadowmourne quest)."])

function rules.refresh()
    collectButton:SetText(rules.collecting() and L["COLLECT: ON"] or L["COLLECT: OFF"])
    onButton:SetText(rules.enabled() and L["SHARDS: ON"] or L["SHARDS: OFF"])
    announceButton:SetText(rules.announces() and L["ANNOUNCE: ON"] or L["ANNOUNCE: OFF"])
    for edit, value in pairs({ [collectBox] = rules.collectorName() or "", [nameBox] = rules.shardName() or "",
        [bloodBox] = rules.bloodSetName() or "" }) do
        if not edit:HasFocus() and edit:GetText() ~= value then edit:SetText(value) end
    end
    local mayEdit = not ns.mayEdit or ns.mayEdit()
    for _, button in ipairs({ onButton, announceButton, collectButton }) do ns.setEnabled(button, mayEdit) end
    if ns.ui and ns.ui.refresh then ns.ui.refresh() end
end

function rules.toggleWindow()
    if window:IsShown() then window:Hide() else
        rules.refresh()
        window:Show()
    end
end

onButton:SetScript("OnClick", function()
    rules.setEnabled(not rules.enabled())
    rules.refresh()
end)
announceButton:SetScript("OnClick", function()
    rules.setAnnounce(not rules.announces())
    rules.refresh()
end)
collectButton:SetScript("OnClick", function()
    rules.setCollecting(not rules.collecting())
    rules.refresh()
end)
-- A typed or picked name counts at once.
collectBox:SetScript("OnTextChanged", function(self)
    if not ns.mayEdit or ns.mayEdit() then rules.setCollector(self:GetText()) end
end)
nameBox:SetScript("OnTextChanged", function(self)
    if not ns.mayEdit or ns.mayEdit() then rules.setShard(self:GetText()) end
end)
-- TELL THE RAID (FR-RL-071): one line in the group's chat, only on a click.
local tellButton = ns.flatButton(window, L["TELL THE RAID"], 208, "RaidLedgerRulesTell")
tellButton:SetHeight(20)
tellButton:SetPoint("BOTTOMLEFT", window, "BOTTOMLEFT", 12, 12)
tellButton:SetScript("OnClick", function()
    local collector, shards, blood = rules.summary()
    local master = ns.masterLooterName and ns.masterLooterName() or nil
    ns.ruleHooks.announce(string.format(L["[Loot] Master looter: %s, collector: %s, shards: %s, blood: %s, rolls: %s."],
        master or L["none"], collector, shards, blood, L[ns.core.roster.rollMode()]))
end)
ns.tip(tellButton, L["Say in the group's chat who gets the loot: master looter, collector, shards and blood"])

bloodBox:SetScript("OnTextChanged", function(self)
    if not ns.mayEdit or ns.mayEdit() then rules.setBlood(self:GetText()) end
end)

ns.tip(collectButton, L["Hand every item in BEUTE to one player as an open item, while you are the master looter"])
ns.tip(collectBox, L["Who collects (empty: you)"])
ns.tip(announceButton, L["Announce shard hand-outs in raid chat, or tell only you"])
ns.tip(onButton, L["The shard rule acts only while this is on, you are the master looter and an editor"])
ns.tip(nameBox, L["Who gets the Shadowfrost Shards"])
ns.tip(bloodBox, L["Who gets the Acidic Blood of Festergut and Rotface (empty: the shard player)"])

-- Addon Forge's test bridge (test client only) may observe and click the window.
local bridgeEvents = CreateFrame("Frame")
bridgeEvents:RegisterEvent("PLAYER_LOGIN")
bridgeEvents:SetScript("OnEvent", function()
    if not (ForgeTestBridge and ForgeTestBridge.RegisterFrame) then return end
    ForgeTestBridge:RegisterFrame("RaidLedgerRulesWindow", window)
    ForgeTestBridge:RegisterFrame("RaidLedgerRulesToggle", onButton)
    ForgeTestBridge:RegisterFrame("RaidLedgerRulesAnnounce", announceButton)
    ForgeTestBridge:RegisterFrame("RaidLedgerRuleName", nameBox)
    ForgeTestBridge:RegisterFrame("RaidLedgerCollectToggle", collectButton)
    ForgeTestBridge:RegisterFrame("RaidLedgerCollectName", collectBox)
    ForgeTestBridge:RegisterFrame("RaidLedgerRulesTell", tellButton)   -- FR-RL-071
end)

---------------------------------------------------------------------------
-- Commands
---------------------------------------------------------------------------
ns.commands.rule = function(rest)
    local command, args = ns.trim(rest or ""):match("^(%S*)%s*(.-)$")
    command = ns.lower(command or "")
    local ok, text
    if command == "add" then
        -- The name is the last word; the item is a link (with spaces) or an ID.
        local item, name = string.match(args, "^(.-)%s+(%S+)$")
        ok, text = rules.add(item, name)
    elseif command == "del" or command == "remove" then
        ok, text = rules.remove(args)
    elseif command == "on" or command == "off" then
        if ns.mayEdit and not ns.mayEdit() then
            text = ns.deniedText()
        else
            rules.setEnabled(command == "on")
            text = rules.enabled() and L["item rules are on."] or L["item rules are off."]
        end
    elseif command == "announce" and (args == "on" or args == "off") then
        rules.setAnnounce(args == "on")
        text = rules.announces() and L["rule hand-outs are announced."] or L["rule hand-outs are told only to you."]
    else
        text = L["usage: /ledger rule add <item link or ID> <name> | del <ID> | on | off | announce on|off"]
    end
    ns.say(text)
    rules.refresh()
end
ns.commands.rules = function()
    local list = rules.list()
    ns.say(rules.enabled() and L["item rules are on."] or L["item rules are off."])
    if not list[1] then ns.say(L["No rules yet."]) end
    for _, rule in ipairs(list) do ns.say(string.format("  %s -> %s", rule.link, rule.name)) end
end
-- /ledger collect on|off|me|<name> (FR-RL-065)
ns.commands.collect = function(rest)
    local arg = ns.trim(rest or "")
    local command = ns.lower(arg)
    if command ~= "" and ns.mayEdit and not ns.mayEdit() then
        ns.say(ns.deniedText())
        return
    end
    if command == "on" or command == "off" then
        rules.setCollecting(command == "on")
    elseif command == "me" then
        rules.setCollector(nil)
    elseif command ~= "" then
        rules.setCollector(arg)
    end
    if rules.collecting() then
        ns.say(string.format(L["collector is on: loot goes to %s."], rules.collector()))
    else
        ns.say(string.format(L["collector is off (it would be %s)."], rules.collector()))
    end
    rules.refresh()
end
ns.commands.counted = function()
    local lines = rules.countedLines(ns.core.shownRaid())
    if not lines[1] then ns.say(L["no counted items in the shown raid."]) end
    for _, line in ipairs(lines) do ns.say(line) end
end
table.insert(ns.help, L["/ledger rule add 50274 <name> | del 50274 | on | off - the Shadowfrost Shard rule"])
table.insert(ns.help, L["/ledger rule add 50226|50231 <name> | del 50226 - the Acidic Blood rule (Festergut, Rotface)"])
table.insert(ns.help, L["/ledger counted - counted items (Shadowfrost Shards) of the shown raid, per player"])
table.insert(ns.help, L["/ledger collect on|off|me|<name> - every item in BEUTE to one player, as open items"])
