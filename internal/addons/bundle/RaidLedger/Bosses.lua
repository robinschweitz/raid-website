-- RaidLedger boss names (FR-RL-040): which boss an item or award came from.
-- The core keeps each loot source's creature ID (`npc`, exported to the
-- website) and, for chests, the boss of the last boss fight (`boss`). This
-- file turns them into names, in this order:
--   1. the name the client gave that creature when its loot was taken
--      (RaidLedgerDB.npcNames, so it is in the client's language),
--   2. the built-in table below (always for bosses made of several creatures,
--      such as the Blood Prince Council), then the loot table of the other
--      WotLK raids (LootTable.lua, FR-RL-064),
--   3. the creature ID itself.
-- Loot from no boss corpse (chests, an untargeted or trash corpse) gets its
-- boss from the items in the loot window (FR-RL-064) before the chest name
-- and the last boss fight.
-- Names are learned only for creatures whose loot was taken, so the saved
-- list stays as small as the loot list.
local _, ns = ...
local L = ns.L

local CHEST_WINDOW = 300   -- seconds after a boss fight in which a chest belongs to it

-- Icecrown Citadel. `fixed` bosses consist of several creatures and always
-- show the table's name. ASSUMPTION: the gunship's and Valithria's IDs are the
-- units the client shows during those fights (boss1-boss4 or the target);
-- to be checked live.
local BOSSES = {
    [36612] = { name = "Lord Marrowgar" },
    [36855] = { name = "Lady Deathwhisper" },
    [36948] = { name = "Gunship Battle", fixed = true },   -- Muradin Bronzebeard
    [36939] = { name = "Gunship Battle", fixed = true },   -- High Overlord Saurfang
    [37540] = { name = "Gunship Battle", fixed = true },   -- The Skybreaker
    [37215] = { name = "Gunship Battle", fixed = true },   -- Orgrim's Hammer
    [37813] = { name = "Deathbringer Saurfang" },
    [36626] = { name = "Festergut" },
    [36627] = { name = "Rotface" },
    [36678] = { name = "Professor Putricide" },
    [37970] = { name = "Blood Prince Council", fixed = true },   -- Prince Valanar
    [37972] = { name = "Blood Prince Council", fixed = true },   -- Prince Keleseth
    [37973] = { name = "Blood Prince Council", fixed = true },   -- Prince Taldaram
    [37955] = { name = "Blood-Queen Lana'thel" },
    [36789] = { name = "Valithria Dreamwalker" },
    [36853] = { name = "Sindragosa" },
    [36597] = { name = "The Lich King" },
}

-- Chests (FR-RL-063): the name the client shows for the chest when it is
-- opened, read from the mouse-over tooltip. The English names are built in;
-- any other (e.g. German) name is learned when a player picks the boss for
-- that chest's loot by hand, and recognised from then on.
local CHESTS = {
    ["Gunship Armory"] = 36948,
    ["Cache of the Dreamwalker"] = 36789,
}
-- FR-RL-064: the chest names of the loot table (English and German) as well.
local TABLE = ns.lootTable or { bosses = {}, chests = {} }
for name, npc in pairs(TABLE.chests or {}) do
    if not CHESTS[name] then CHESTS[name] = npc end
end

-- The bosses offered when a player picks one by hand, in Icecrown order.
local CHOICES = { 36612, 36855, 36948, 37813, 36626, 36627, 36678, 37970, 37955, 36789, 36853, 36597 }

local bosses = {}
ns.bosses = bosses

-- npcFromGUID reads the creature ID from a 3.3.5a GUID (same rule as the core).
local function npcFromGUID(guid)
    if type(guid) ~= "string" then return nil end
    local kind = string.sub(guid, 3, 5)
    if kind ~= "F13" and kind ~= "F15" then return nil end
    return tonumber(string.sub(guid, 9, 12), 16)
end

local function names()
    local db = ns.ensureDatabase()
    db.npcNames = db.npcNames or {}
    return db.npcNames
end

-- ns.learnName keeps the client's name of a creature whose loot was taken.
function ns.learnName(npc, name)
    npc = tonumber(npc)
    if not npc or type(name) ~= "string" then return end
    name = ns.field(ns.trim(name))
    -- A creature the client does not know yet is "Unknown" (UNKNOWNOBJECT).
    if name == "" or name == (UNKNOWNOBJECT or "Unknown") then return end
    names()[npc] = name
end

-- tableName: the loot table's name of boss `npc` in the client's language,
-- and whether that boss consists of several creatures.
local function tableName(npc)
    npc = TABLE.members and TABLE.members[npc] or npc
    local row = TABLE.bosses and TABLE.bosses[npc]
    if not row then return nil end
    return (GetLocale() == "deDE" and row[3] or row[2]), row[4]
end

-- bosses.nameOf: the name of creature `npc`, or nil without an ID.
function bosses.nameOf(npc)
    npc = tonumber(npc)
    if not npc then return nil end
    local known = BOSSES[npc]
    if known and known.fixed then return L[known.name] end
    local listed, several = tableName(npc)
    if listed and several then return listed end
    local learned = names()[npc]
    if learned then return learned end
    if known then return L[known.name] end
    if listed then return listed end
    return string.format(L["NPC %d"], npc)
end

---------------------------------------------------------------------------
-- FR-RL-064: the boss from the items in the loot window. Each item of the
-- loot table names the bosses that drop it; the boss is the one that all
-- listed items of the window share. Items in no list (tokens, trash, gold)
-- say nothing; items of two different bosses give no boss.
---------------------------------------------------------------------------
local itemBosses   -- itemID -> { npc, ... }, built on first use

local function bossesOf(itemID)
    if not itemBosses then
        itemBosses = {}
        for npc, row in pairs(TABLE.bosses or {}) do
            for _, id in ipairs(row[5] or {}) do
                itemBosses[id] = itemBosses[id] or {}
                table.insert(itemBosses[id], npc)
            end
        end
    end
    return itemBosses[itemID]
end
bosses.bossesOf = bossesOf

-- bosses.fromItems: the one boss all listed items of `links` share, or nil.
function bosses.fromItems(links)
    local common
    for _, link in ipairs(links) do
        local id = tonumber(string.match(link or "", "item:(%d+)"))
        local list = id and bossesOf(id)
        if list then
            if not common then
                common = {}
                for _, npc in ipairs(list) do common[npc] = true end
            else
                local still = {}
                for _, npc in ipairs(list) do
                    if common[npc] then still[npc] = true end
                end
                common = still
            end
        end
    end
    if not common then return nil end
    local found
    for npc in pairs(common) do
        if found then return nil end   -- still two bosses possible
        found = npc
    end
    return found
end

-- ns.lootWindowBoss: the boss of the items in the open loot window, or nil.
function ns.lootWindowBoss()
    local links = {}
    for slot = 1, GetNumLootItems() or 0 do
        local link = GetLootSlotLink(slot)
        if link then table.insert(links, link) end
    end
    return bosses.fromItems(links)
end

-- ns.corpseBoss: for a corpse that is no known boss (trash, a wrong
-- mouse-over), the boss of its items; nil for a boss's own corpse.
function ns.corpseBoss(npc)
    npc = tonumber(npc)
    if npc and (BOSSES[npc] or tableName(npc)) then return nil end
    return ns.lootWindowBoss()
end

-- bosses.sourceOf: where an active entry or award came from ("Other" when
-- neither a corpse nor a recent boss fight is known).
function bosses.sourceOf(x)
    if not x then return nil end
    return bosses.nameOf(x.boss) or bosses.nameOf(x.npc) or L["Other"]
end

-- ns.addSourceLine adds "From: <boss>" to the shown tooltip.
function ns.addSourceLine(x)
    local source = bosses.sourceOf(x)
    if source then GameTooltip:AddLine(string.format(L["From: %s"], source), 0.75, 0.85, 0.92) end
end

---------------------------------------------------------------------------
-- The last boss fight, for chests (gunship, Valithria): a boss unit
-- (boss1-boss4), or a target or group member's target that is a known boss
-- or classified "worldboss". The fight's time moves on while the boss is seen
-- and when combat ends after it was seen.
---------------------------------------------------------------------------
local lastBoss          -- { npc, name, at }
local seenInCombat = false

local function noteBoss(unit)
    -- A dead boss (its corpse targeted for loot) is no fight that goes on.
    if not UnitExists(unit) or UnitIsPlayer(unit) or UnitIsDead(unit) then return false end
    local npc = npcFromGUID(UnitGUID(unit))
    if not npc then return false end
    local classification = UnitClassification and UnitClassification(unit)
    if not BOSSES[npc] and not tableName(npc) and classification ~= "worldboss"
        and not string.find(unit, "^boss") then return false end
    lastBoss = { npc = npc, name = UnitName(unit), at = time() }
    if UnitAffectingCombat("player") then seenInCombat = true end
    return true
end

-- ns.isBossUnit: `unit` is a raid boss: a boss unit (boss1-boss4), classified
-- "worldboss", or a creature the built-in table or the loot table names as a
-- boss (bosses the server does not classify as "worldboss"). Used by the loot
-- method button (FR-RL-019).
function ns.isBossUnit(unit)
    if string.find(unit, "^boss") then return UnitExists(unit) and true or false end
    if UnitClassification and UnitClassification(unit) == "worldboss" then return true end
    if not UnitExists(unit) or UnitIsPlayer(unit) then return false end
    local npc = npcFromGUID(UnitGUID(unit))
    return npc and (BOSSES[npc] or tableName(npc)) and true or false
end

function bosses.scan()
    for i = 1, 4 do noteBoss("boss" .. i) end
    noteBoss("target")
    local prefix, count = "raid", GetNumRaidMembers() or 0
    if count == 0 then prefix, count = "party", GetNumPartyMembers() or 0 end
    for i = 1, count do noteBoss(prefix .. i .. "target") end
end

local function chestNames()
    local db = ns.ensureDatabase()
    db.chestNames = db.chestNames or {}
    return db.chestNames
end

-- ns.chestName: the name of the object under the mouse when loot opens from
-- no corpse (a chest), from the game tooltip, or nil.
function ns.chestName()
    if not (GameTooltip and GameTooltip:IsShown()) then return nil end
    local line = _G["GameTooltipTextLeft1"]
    local text = line and line:GetText()
    if type(text) ~= "string" then return nil end
    text = ns.field(ns.trim(string.gsub(text, "|c%x%x%x%x%x%x%x%x", "")))
    text = string.gsub(text, "|r", "")
    return text ~= "" and text or nil
end

-- ns.chestBoss: for loot that comes from no corpse, the boss of its items
-- (FR-RL-064), else of a known chest (learned or built in, FR-RL-063), else of
-- the boss fight that ended at most CHEST_WINDOW seconds ago.
function ns.chestBoss(chest)
    local fromItems = ns.lootWindowBoss()
    if fromItems then return fromItems end
    local known = chest and (chestNames()[chest] or CHESTS[chest])
    if known then return known end
    if not lastBoss or time() - lastBoss.at > CHEST_WINDOW then return nil end
    ns.learnName(lastBoss.npc, lastBoss.name)
    return lastBoss.npc
end

---------------------------------------------------------------------------
-- /ledger bosses: the shown raid's awards per boss, in the order of their
-- first award.
---------------------------------------------------------------------------
function bosses.report(raid)
    local order, groups = {}, {}
    for i = table.getn(raid.history or {}), 1, -1 do   -- history is newest first
        local record = raid.history[i]
        if record.state ~= "deleted" then
            local source = bosses.sourceOf(record)
            if not groups[source] then
                groups[source] = {}
                table.insert(order, source)
            end
            table.insert(groups[source], record)
        end
    end
    if table.getn(order) == 0 then
        ns.say(L["no awards to list by boss."])
        return
    end
    for _, source in ipairs(order) do
        local list = groups[source]
        ns.say(string.format(L["%s: %d item(s)"], source, table.getn(list)))
        for _, record in ipairs(list) do
            ns.say(string.format("  %s -> %s", record.item or "?", record.recipient or "?"))
        end
    end
end

---------------------------------------------------------------------------
-- Picking the boss by hand (FR-RL-063): a click on a boss heading in BEUTE or
-- VERGABEN (grouping on) opens this list; the choice applies to every item
-- under that heading and teaches the names of the chests they came from.
---------------------------------------------------------------------------
-- bosses.assign sets the boss of list lines ({ entry }, { record },
-- { records }) or of awards; npc nil goes back to the creature the loot came from.
function bosses.assign(items, npc)
    local function set(x)
        if not x then return end
        x.boss = npc
        -- (no boss) forgets a learned chest name too, so a wrong one can be undone (2026-12-07).
        if x.chest then chestNames()[x.chest] = npc end
    end
    for _, item in ipairs(items or {}) do
        local x = item.entry or item.record or (not item.records and item) or nil
        set(x)
        if x and x.record then set(x.record) end
        for _, record in ipairs((item.records or (x and x.records)) or {}) do set(record) end
    end
end

local ROW_HEIGHT = 16
local menu = CreateFrame("Frame", "RaidLedgerBossMenu", UIParent)
menu:SetFrameStrata("DIALOG")
menu:SetClampedToScreen(true)
menu:SetWidth(230)   -- the German caption needs 221 px
menu:SetHeight((table.getn(CHOICES) + 1) * ROW_HEIGHT + 26)
ns.makeBackdrop(menu, 0.025, 0.052, 0.078, 0.99)
menu:EnableMouse(true)
menu:Hide()
local menuCaption = ns.label(menu, "GameFontNormalSmall", 10, {0.94, 0.97, 1.00}, "RaidLedgerBossMenuCaption")
menuCaption:SetPoint("TOPLEFT", menu, "TOPLEFT", 8, -6)
menuCaption:SetText(L["Which boss did this drop?"])
for i = 1, table.getn(CHOICES) + 1 do
    local npc = CHOICES[i]   -- the last row: no boss (back to the loot's own source)
    local row = CreateFrame("Button", "RaidLedgerBossMenu" .. i, menu)
    row:SetHeight(ROW_HEIGHT)
    row:SetPoint("TOPLEFT", menu, "TOPLEFT", 4, -22 - (i - 1) * ROW_HEIGHT)
    row:SetPoint("RIGHT", menu, "RIGHT", -4, 0)
    row:SetHighlightTexture("Interface\\QuestFrame\\UI-QuestTitleHighlight")
    local text = ns.label(row, "GameFontNormalSmall", 10, {0.82, 0.91, 0.96}, "RaidLedgerBossMenu" .. i .. "Text")
    text:SetPoint("LEFT", row, "LEFT", 4, 0)
    text:SetText(npc and L[BOSSES[npc].name] or L["(no boss)"])
    row:SetScript("OnClick", function()
        local items = menu.items
        menu:Hide()
        if ns.mayEdit and not ns.mayEdit() then
            ns.say(ns.deniedText())
            return
        end
        bosses.assign(items, npc)
        if ns.ui and ns.ui.refresh then ns.ui.refresh() end
    end)
end

-- ns.openBossMenu shows the boss list below `anchor` for `items`.
function ns.openBossMenu(anchor, items)
    if menu:IsShown() and menu.anchor == anchor then
        menu:Hide()
        return
    end
    menu.anchor, menu.items = anchor, items
    menu:ClearAllPoints()
    menu:SetPoint("TOPLEFT", anchor, "BOTTOMLEFT", 0, -2)
    menu:Show()
end

local commands, help = {}, {}   -- registered at the end (FR-RL-060)
commands.bosses = function()
    bosses.report(ns.core.shownRaid())
end
table.insert(help, L["/ledger bosses - the shown raid's loot per boss"])

local events = CreateFrame("Frame")
events:RegisterEvent("INSTANCE_ENCOUNTER_ENGAGE_UNIT")
events:RegisterEvent("PLAYER_TARGET_CHANGED")
events:RegisterEvent("PLAYER_REGEN_DISABLED")
events:RegisterEvent("PLAYER_REGEN_ENABLED")
events:RegisterEvent("UNIT_TARGET")
events:SetScript("OnEvent", function(_, event)
    if event == "PLAYER_REGEN_DISABLED" then
        seenInCombat = false
        bosses.scan()
    elseif event == "PLAYER_REGEN_ENABLED" then
        if lastBoss and seenInCombat then lastBoss.at = time() end
        seenInCombat = false
    elseif event == "UNIT_TARGET" then
        -- Raid members change targets all the time: scan at most once a
        -- second, and only in combat.
        if UnitAffectingCombat("player") and GetTime() >= (bosses.nextScan or 0) then
            bosses.nextScan = GetTime() + 1
            bosses.scan()
        end
    else
        bosses.scan()
    end
end)

RaidLedger:RegisterModule("Bosses", { commands = commands, help = help })   -- FR-RL-060
