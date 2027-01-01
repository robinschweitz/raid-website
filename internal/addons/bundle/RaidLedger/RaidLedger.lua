-- RaidLedger: raid roll and master-loot award ledger for WoW 3.3.5a / Lua 5.1.
-- Records who really received each item (master-loot handouts, confirmed by the
-- loot chat line), allows manual corrections and exports the ledger for the
-- raid website (RS2;LOOT).
local addonName, ns = ...
local L = ns.L
local Ledger = CreateFrame("Frame")   -- events and timers; the window is UI.lua's
-- The window (UI.lua and the tab files) fills these in; the core only calls them.
local ui = { status = function() end, refresh = function() end, suggest = function() end,
    show = function() end, shown = function() return false end,
    showMasterLoot = function() end, hideMasterLoot = function() end, refreshMasterLoot = function() end }
ns.ui = ui
local MAX_HISTORY = 250
local MAX_ACTIVE = 10
-- Default roll and tie-break lengths; /ledger timer changes them (saved).
local ROLL_SECONDS = 30
local TIE_SECONDS = 15
local ROLL_LIMITS = { 3, 300 }
local TIE_LIMITS = { 5, 120 }
local EXPORT_FORMAT = "RS2"
-- Tokens are not counted in the item tally (matched in the item link's name).
local TOKEN_NAMES = { "Weiheabzeichen" }
-- "boe": a free roll for any character on a bind-on-equip item nobody wanted
-- for this character; it counts in no tally (the website's BOE method).
local SPEC_NAMES = { ms = L["main spec"], os = L["off spec"], boe = L["BoE"], fr = L["focus roll"] }
-- The roll mode (FR-RL-073): which rolls count. Focus rolls are 101-200, 2 won per player and raid.
local ROLL_MODES = { normal = true, enhanced = true, focus = true }
local FOCUS_ROLLS = 2
-- Items nobody wants go to the disenchanter or the guild bank: they keep their
-- holder (who has the item) but count for nobody.
local NO_TALLY = { disenchanted = true, bank = true }

local active = {}
local selected          -- the selected entry table (not an index: inserts shift indices)
local editing           -- the history record whose recipient is being corrected
local lootSlots = {}    -- slot -> { entry = active entry, link = item link } of the open loot window
local drops = {}        -- source:link -> entries of the copies still on the source (never listed twice)
local windowKey, windowNpc
local windowCount = 0
local lastKill          -- { guid, npc } of the latest creature death, for chests
local patterns = {}
local syncAt            -- when to ask the group for the shared ledger (after login)
local wishAskAt         -- when to ask the group's wishlist addons for their lists
local groupSize = 0
-- Members' wishlists, shared by RaidWishlist ("W" messages). Kept for this
-- session only; the ledger asks again after a login or /reload.
local wishlists = {}    -- lower(name) -> { name, at, items = { [itemID] = { spec, enhanced, rank } } }

local function trim(value)
    return (value or ""):match("^%s*(.-)%s*$")
end

local function lower(value)
    return string.lower(value or "")
end

-- field strips characters that would break the export or the ledger display.
local function field(value)
    return (string.gsub(value or "", "[|;\r\n]", ""))
end

local function itemIDFromLink(link)
    if type(link) ~= "string" then return nil end
    return tonumber(string.match(link, "item:(%d+)"))
end

-- npcFromGUID reads the creature ID from a 3.3.5a GUID such as 0xF130003B6900182E.
local function npcFromGUID(guid)
    if type(guid) ~= "string" then return nil end
    local kind = string.sub(guid, 3, 5)
    if kind ~= "F13" and kind ~= "F15" then return nil end
    return tonumber(string.sub(guid, 9, 12), 16)
end

-- patternFromFormat turns a client format string (LOOT_ITEM, RANDOM_ROLL_RESULT)
-- into an anchored Lua pattern. Localized clients use positional specifiers
-- ("%1$s" on deDE); "%1" would otherwise become an invalid back-reference.
local function patternFromFormat(format)
    if type(format) ~= "string" or format == "" then return nil end
    format = format:gsub("%%%d+%$", "%%")
    format = format:gsub("([%(%)%.%+%-%*%?%[%]%^%$])", "%%%1")
    format = format:gsub("%%s", "(.-)")
    format = format:gsub("%%d", "(%%d+)")
    return "^" .. format .. "$"
end

local function playerName()
    return UnitName("player") or ""
end

local function isPlayer(name)
    return lower(name) == lower(playerName())
end

local function say(text)
    DEFAULT_CHAT_FRAME:AddMessage("RaidLedger: " .. text)
end

-- announce goes to raid chat in a raid, party chat in a party, else local chat.
-- announce sends to raid or party chat; with `warning` (the start of a roll
-- or tie-break, FR-RL-010) as a raid warning when the player may send one.
local function announce(text, warning)
    if GetNumRaidMembers() and GetNumRaidMembers() > 0 then
        SendChatMessage(text, (warning and (IsRaidLeader() or IsRaidOfficer())) and "RAID_WARNING" or "RAID")
    elseif GetNumPartyMembers() and GetNumPartyMembers() > 0 then
        SendChatMessage(text, "PARTY")
    else
        DEFAULT_CHAT_FRAME:AddMessage("RaidLedger: " .. text)
    end
end

-- Loot rules (decided by the raid): /rnd 100 is main spec, /rnd 99 off spec.
-- An enhanced main-spec roll is 1+X..100+X with X = min(EP, 50) (the guild
-- website's rule), so any X from 1 to 50 counts (2-101 up to 51-150). Main spec
-- always beats off spec; within one spec the player with the fewest items this
-- raid wins, and the roll decides between equal tallies.
local function rollKind(low, high)
    if low == 1 and high == 100 then return "ms" end
    if low == 1 and high == 99 then return "os" end
    if high == low + 99 and low >= 2 and low <= 51 then return "ms" end
    if low == 101 and high == 200 then return "fr" end   -- focus roll (FR-RL-073)
end

-- isBindOnEquip reads the item's tooltip (3.3.5a has no bind type in
-- GetItemInfo). Cached per item; an item the client has not seen yet reads as
-- not BoE.
local scanTip = CreateFrame("GameTooltip", "RaidLedgerScanTip", nil, "GameTooltipTemplate")
local bindOnEquip = {}
local function isBindOnEquip(link)
    local id = tonumber(string.match(link or "", "item:(%d+)"))
    if not id or not ITEM_BIND_ON_EQUIP then return false end
    if bindOnEquip[id] == nil then
        scanTip:SetOwner(WorldFrame, "ANCHOR_NONE")
        scanTip:SetHyperlink("item:" .. id)
        local found = false
        for i = 2, math.min(scanTip:NumLines(), 6) do
            local line = _G["RaidLedgerScanTipTextLeft" .. i]
            if line and line:GetText() == ITEM_BIND_ON_EQUIP then found = true end
        end
        local seen = scanTip:NumLines() > 0
        scanTip:Hide()
        if not seen then return false end   -- not cached yet: ask again later
        bindOnEquip[id] = found
    end
    return bindOnEquip[id]
end

local function isToken(link)
    for _, name in ipairs(TOKEN_NAMES) do
        if string.find(link or "", name, 1, true) then return true end
    end
    return false
end

-- rollLabel describes a counted roll: "MS", "MS 21-120" (with points) or "OS".
local function rollLabel(r)
    if r.kind == "os" then return "OS" end
    if r.kind == "boe" then return "BoE" end
    if r.low and r.low > 1 then return "MS " .. r.low .. "-" .. r.high end
    return "MS"
end

local function itemCount(n, token)
    if token then return n == 1 and L["1 token"] or string.format(L["%d tokens"], n) end
    return n == 1 and L["1 item"] or string.format(L["%d items"], n)
end

-- specCounts: a player's main- and off-spec tally in one text ("1 MS / 0 OS
-- items"); a single number confused the raid when an off-spec win said 0.
function ns.specCounts(counts, name, token)
    local entry = counts[lower(name)] or {}
    return string.format(token and L["%d MS / %d OS tokens"] or L["%d MS / %d OS items"], entry.ms or 0, entry.os or 0)
end

-- ranksAbove orders counted rolls: main spec first, then the fewest items, then
-- the highest roll.
local KIND_RANK = { fr = 3, ms = 2, os = 1 }   -- a focus roll beats main spec (FR-RL-073)
local function ranksAbove(a, b)
    if a.kind ~= b.kind then return (KIND_RANK[a.kind] or 0) > (KIND_RANK[b.kind] or 0) end
    if (a.tally or 0) ~= (b.tally or 0) then return (a.tally or 0) < (b.tally or 0) end
    return a.value > b.value
end

local function ensureDatabase()
    RaidLedgerDB = RaidLedgerDB or {}
    local db = RaidLedgerDB
    db.history = db.history or {}
    db.raids = db.raids or {}   -- finished raids, newest first (FR-RL-023)
    db.nextID = db.nextID or 0
    -- Records from version 1.0 have no stable ID yet; number them oldest first.
    for i = table.getn(db.history), 1, -1 do
        local record = db.history[i]
        if not record.id then
            db.nextID = db.nextID + 1
            record.id = db.nextID
            record.itemID = record.itemID or itemIDFromLink(record.item)
            record.state = record.state or "manual"
            record.confirmed = true
        end
    end
    return db
end

local function rollSeconds() return ensureDatabase().rollSeconds or ROLL_SECONDS end
local function tieSeconds() return ensureDatabase().tieSeconds or TIE_SECONDS end

-- reminders: the seconds left at which a roll of this length is announced
-- again - half and a quarter of its time, rounded to whole seconds.
local function reminders(seconds)
    return { math.floor(seconds / 2 + 0.5), math.floor(seconds / 4 + 0.5) }
end

---------------------------------------------------------------------------
-- Raid history (FR-RL-023 to FR-RL-028). The current raid lives in the
-- database itself (history, session, startedAt, raidID, disenchanter,
-- tallyAdjust); a saved raid in db.raids has the same fields plus recorder
-- and closedAt. Functions that take a `raid` work on either.
---------------------------------------------------------------------------
-- storedBy: the one other raid each sender may store per login (FR-RL-026),
-- so a ledger cannot push our saved raids out with made-up raids.
local saved = { DEFAULT_KEEP = 20, storedBy = {}, sharedBy = {}, toldShared = {} }

function saved.keep() return ensureDatabase().keepRaids or saved.DEFAULT_KEEP end

-- saved.recorderOf reads who started a raid from its key ("Name-<time>").
function saved.recorderOf(session)
    return string.match(session or "", "^(.-)%-%d+$")
end

function saved.find(session)
    for _, raid in ipairs(ensureDatabase().raids) do
        if raid.session == session then return raid end
    end
end

-- saved.raidOf: the raid (current or saved) an award belongs to.
function saved.raidOf(record)
    local db = ensureDatabase()
    for _, r in ipairs(db.history) do
        if r == record then return db end
    end
    for _, raid in ipairs(db.raids) do
        for _, r in ipairs(raid.history) do
            if r == record then return raid end
        end
    end
    return db
end

-- saved.time: when a raid started, from its first award or its key.
function saved.time(raid)
    return raid.startedAt or tonumber(string.match(raid.session or "", "%-(%d+)$")) or 0
end

-- saved.insert adds a raid in date order, newest first.
function saved.insert(raid)
    local raids = ensureDatabase().raids
    local position = table.getn(raids) + 1
    for i, other in ipairs(raids) do
        if saved.time(other) < saved.time(raid) then position = i break end
    end
    table.insert(raids, position, raid)
end

-- saved.trim drops the oldest raids beyond the number the player keeps.
function saved.trim()
    local raids = ensureDatabase().raids
    while table.getn(raids) > saved.keep() do table.remove(raids) end
end

-- saved.close keeps the current raid as a saved raid, when it holds anything.
function saved.close()
    local db = ensureDatabase()
    local hasTally = next(db.tallyAdjust or {}) ~= nil
    if table.getn(db.history) == 0 and not hasTally then return end
    local session = db.session or (field(playerName()) .. "-" .. time())
    table.insert(db.raids, 1, { session = session, recorder = saved.recorderOf(session) or playerName(),
        history = db.history, startedAt = db.startedAt, raidID = db.raidID, disenchanter = db.disenchanter,
        tallyAdjust = db.tallyAdjust or {}, trades = db.trades, closedAt = time() })
    saved.trim()
end

local function findRecord(id, raid)
    for _, record in ipairs((raid or ensureDatabase()).history) do
        if record.id == id then return record end
    end
end

-- tallies counts this raid's awards per player and spec ({ ms = n, os = n }),
-- keyed by lower-case name. Items and tokens (Weiheabzeichen) are separate
-- lists: tallies() counts items, tallies(true) tokens. Removed awards and
-- awards without a spec (handed out without a roll) do not count; a held item
-- counts for its winner. Items already won in the roll list but not handed
-- out yet count for their winners too (raid of 2026-10-19: loot stayed on the
-- corpse while it was rolled, and the next roll said "0 items so far"), except
-- the entry `except` that is being decided.
local function tallies(tokens, except, raid)
    local db = ensureDatabase()
    raid = raid or db
    local counts = {}
    local function add(name, spec)
        local key = lower(name)
        counts[key] = counts[key] or { ms = 0, os = 0 }
        counts[key][spec] = counts[key][spec] + 1
    end
    for _, r in ipairs(raid.history) do
        if (r.spec == "ms" or r.spec == "os") and r.state ~= "deleted" and not NO_TALLY[r.state]
            and (r.token and true or false) == (tokens and true or false) then
            add((r.state == "held" and r.winner) or r.recipient, r.spec)
        end
    end
    for _, entry in ipairs(raid == db and active or {}) do
        if entry ~= except and not entry.free and (isToken(entry.item) and true or false) == (tokens and true or false) then
            for _, w in ipairs(entry.winners or { entry.winner }) do
                if w.kind == "ms" or w.kind == "os" then add(w.name, w.kind) end
            end
        end
    end
    -- Corrections by hand (the tally tab) on top; a tally never drops below 0.
    for key, fix in pairs(raid.tallyAdjust or {}) do
        local ms, os = fix[tokens and "tms" or "ms"] or 0, fix[tokens and "tos" or "os"] or 0
        if ms ~= 0 or os ~= 0 then
            counts[key] = counts[key] or { ms = 0, os = 0 }
            counts[key].ms = math.max(0, counts[key].ms + ms)
            counts[key].os = math.max(0, counts[key].os + os)
        end
    end
    return counts
end

-- isOpenAward: an item handed out only to be held until it is rolled - parked
-- with a raider (unique items) or kept by the master looter without a roll.
local function isOpenAward(r)
    return r.state == "parked" or (r.state == "held" and not r.winner and not r.spec)
end

local function tallyOf(counts, name, kind)
    local entry = counts[lower(name)]
    return entry and entry[kind] or 0
end

-- applyWishlist reads "W;<exported at>;<part>;<parts>;<itemID>:<m|o>:<0|1>:<rank>,...".
-- Part 1 starts a fresh copy of the sender's list.
local function applyWishlist(f, sender)
    local at, part, parts = tonumber(f[2]) or 0, tonumber(f[3]), tonumber(f[4])
    if not part or not parts or part < 1 or part > parts or parts > 20 then return false end
    local key = lower(sender)
    local list = wishlists[key]
    if part == 1 or not list or list.at ~= at then
        list = { name = sender, at = at, items = {} }
        wishlists[key] = list
    end
    for itemID, spec, enhanced, rank in string.gmatch(f[5] or "", "(%d+):([mo]):([01]):(%d+)") do
        list.items[tonumber(itemID)] = { spec = spec == "o" and "os" or "ms", enhanced = enhanced == "1", rank = tonumber(rank) }
    end
    return true
end

-- wishersOf lists who wished for an item: main spec first, then by rank.
local function wishersOf(itemID)
    local list = {}
    if not itemID then return list end
    for _, wishlist in pairs(wishlists) do
        local wish = wishlist.items[itemID]
        if wish then
            table.insert(list, { name = wishlist.name, spec = wish.spec, enhanced = wish.enhanced, rank = wish.rank })
        end
    end
    table.sort(list, function(a, b)
        if a.spec ~= b.spec then return a.spec == "ms" end
        if a.rank ~= b.rank then return a.rank < b.rank end
        return a.name < b.name
    end)
    return list
end

local function wishOf(name, itemID)
    local wishlist = wishlists[lower(name or "")]
    return wishlist and itemID and wishlist.items[itemID]
end

local function knowsWishlists()
    return next(wishlists) ~= nil
end

local function summaryLine(name)
    local items, tokens = tallies(), tallies(true)
    return string.format(L["%s this raid: items %d MS / %d OS, tokens %d MS / %d OS"], name,
        tallyOf(items, name, "ms"), tallyOf(items, name, "os"), tallyOf(tokens, name, "ms"), tallyOf(tokens, name, "os"))
end

-- announceAward tells the raid who got an item, so nobody has to ask.
local function announceAward(record, how)
    if record.state == "parked" then
        announce(string.format(L["[Loot] %s is parked with %s until it is rolled."], record.item, record.recipient))
        return
    elseif record.state == "disenchanted" then
        announce(string.format(L["[Loot] %s will be disenchanted (%s)."], record.item, record.recipient))
        return
    elseif record.state == "bank" then
        announce(string.format(L["[Loot] %s goes to the guild bank (%s)."], record.item, record.recipient))
        return
    end
    -- The winner needs to know which raider currently holds the item.
    local recipient = record.recipient
    if record.holder and lower(record.holder) ~= lower(record.recipient) then
        how = how or string.format(L["pick it up from %s"], record.holder)
    elseif record.state == "held" and record.winner and lower(record.winner) ~= lower(record.recipient) then
        recipient = record.winner   -- an award saved before 2026-10-26
    end
    local spec = record.spec and (" - " .. SPEC_NAMES[record.spec]) or ""
    -- A rule's hand-out with announcing off is told to this player only (FR-RL-038).
    local send = (record.rule and ns.rules and not ns.rules.announces()) and say or announce
    send(string.format(L["[Loot] %s goes to %s%s%s."], record.item, recipient, spec,
        how and (" (" .. how .. ")") or ""))
end

local function isActive(entry)
    for _, candidate in ipairs(active) do
        if candidate == entry then return true end
    end
    return false
end

-- sortedRollLog copies an entry's roll log for the ledger: by round (1 = the
-- roll, 2+ = tie-breaks), counted rolls in winning order (main spec, fewest
-- items, highest roll), then ignored rolls in the order they came in.
local function sortedRollLog(entry)
    if not entry.rollLog then return {} end
    local counts = tallies(isToken(entry.item), entry)
    local log = {}
    for index, r in ipairs(entry.rollLog) do
        local copy = { name = r.name, value = r.value, round = r.round, note = r.note, order = index,
            kind = r.kind, low = r.low, high = r.high, was = r.was }
        if r.kind and not r.note then copy.tally = tallyOf(counts, r.name, r.kind) end
        table.insert(log, copy)
    end
    table.sort(log, function(a, b)
        if a.round ~= b.round then return a.round < b.round end
        if (a.note == nil) ~= (b.note == nil) then return a.note == nil end
        if a.note == nil and (a.kind ~= b.kind or a.tally ~= b.tally or a.value ~= b.value) then
            return ranksAbove(a, b)
        end
        return a.order < b.order
    end)
    for _, r in ipairs(log) do r.order = nil end
    return log
end

---------------------------------------------------------------------------
-- Shared ledger: every award change goes to the other addon users in the
-- group, so officers see the same list and a crashed master looter can get
-- the ledger back (/ledger sync).
---------------------------------------------------------------------------
local SYNC_PREFIX = "FLLedger"
local outbox = {}
local NOTE_CODES = { ["re-roll"] = "r", ["not in tie-break"] = "t", passed = "p", ["not counted"] = "n", ["too late"] = "l",
    ["no focus left"] = "f" }

local function groupChannel()
    if GetNumRaidMembers() and GetNumRaidMembers() > 0 then return "RAID" end
    if GetNumPartyMembers() and GetNumPartyMembers() > 0 then return "PARTY" end
end

local function queue(message)
    if groupChannel() then table.insert(outbox, message) end
end

local function currentSession()
    local db = ensureDatabase()
    db.session = db.session or (field(playerName()) .. "-" .. time())
    return db.session
end

local rollCount = 0

-- shareRollStart tells wishlist addons that a roll (or a tie-break among
-- `tied`) is open for an item: "S;session;origin;rollKey;itemID;seconds;round;
-- tied,names". It jumps the queue, so award backlogs cannot delay it.
local function shareRollStart(entry, seconds, tied)
    if entry.disenchanter or not groupChannel() then return end
    if not entry.rollKey then
        rollCount = rollCount + 1
        entry.rollKey = field(playerName()) .. "-" .. time() .. "-" .. rollCount
    end
    local itemID = string.match(entry.item or "", "item:(%d+)")
    table.insert(outbox, 1, table.concat({ "S", currentSession(), field(playerName()), entry.rollKey,
        itemID or "", seconds, entry.round or 1, tied and table.concat(tied, ",") or "" }, ";"))
end

-- currentSession names this raid's ledger; it changes with every new raid.
-- A correction of a saved raid carries that raid's key and a 20th field "1",
-- so ledgers that do not hold that raid ignore it (FR-RL-027); a shared
-- finished raid (FR-RL-030) has "2", which receivers keep.
local function encodeRecord(r, session, mark)
    return table.concat({ "A", session or currentSession(), field(r.origin or playerName()), r.id, r.rev or 1, r.at or 0,
        r.itemID or "", r.npc or "", field(r.recipient), r.state or "manual", r.confirmed and 1 or 0,
        r.spec or "", r.roll or "", r.low or "", r.high or "", field(r.winner or ""), r.rolls or 0,
        r.token and 1 or "", r.time or "" }, ";") .. (mark and (";" .. mark) or "")
end

-- encodeLog splits a roll log into messages of at most ~200 characters.
local function encodeLog(r, session)
    local entries = {}
    for _, e in ipairs(r.rollLog or {}) do
        local code = e.note and (NOTE_CODES[e.note] or "x") or ""
        table.insert(entries, table.concat({ field(e.name), e.value, e.low or 1, e.high or 100, e.round or 1,
            code, e.tally or "" }, ","))
    end
    local parts, current = {}, {}
    local length = 0
    for _, entry in ipairs(entries) do
        if length + string.len(entry) > 160 and table.getn(current) > 0 then
            table.insert(parts, current)
            current, length = {}, 0
        end
        table.insert(current, entry)
        length = length + string.len(entry) + 1
    end
    if table.getn(current) > 0 then table.insert(parts, current) end
    local messages = {}
    for index, part in ipairs(parts) do
        table.insert(messages, table.concat({ "L", session or currentSession(), field(r.origin or playerName()), r.id,
            index, table.getn(parts), table.concat(part, "/") }, ";"))
    end
    return messages
end

-- publish sends a changed award (with its roll log when withLog is set).
local function publish(record, withLog)
    record.origin = record.origin or playerName()
    record.rev = (record.rev or 0) + 1
    local raid = saved.raidOf(record)
    local session = raid ~= ensureDatabase() and raid.session or nil
    queue(encodeRecord(record, session, session and "1" or nil))
    if withLog then
        for _, message in ipairs(encodeLog(record, session)) do queue(message) end
    end
end

local function findRoll(entry, name)
    -- A bundle's winners from before a tie-break are not in its latest rolls.
    for _, r in ipairs(entry.winners or {}) do
        if lower(r.name) == lower(name) then return r end
    end
    for _, r in ipairs(entry.rolls or {}) do
        if lower(r.name) == lower(name) then return r end
    end
end

-- recordAward stores an award and removes the item from the active list.
-- Items the recorder keeps without a roll are "held" (open) until rolled.
-- The award's spec comes from the recipient's roll, or for a held item from
-- the roll winner's (the master looter passes it on later).
local function recordAward(entry, recipient, state, confirmed)
    local db = ensureDatabase()
    local winner = entry.winner and entry.winner.name
    local roll = findRoll(entry, recipient)
    if not roll and isPlayer(recipient) and winner then roll = findRoll(entry, winner) end
    local bundled = (entry.count or 1) > 1
    -- Before this award changes the tallies; a bundle keeps the log of its
    -- decision for every copy (its earlier copies count by now).
    local log = entry.bundleLog or sortedRollLog(entry)
    if bundled then entry.bundleLog = log end
    -- A bundle copy belongs to the roller it was won by.
    if bundled and roll then winner = roll.name end
    -- Kept by the recorder for its roll winner, the item is the winner's award
    -- at once; chat says where to pick it up (trades are not tracked).
    -- Kept without a roll, it is an open item until it is rolled.
    local holder
    -- An item rule's hand-out (FR-RL-038) is given, also to the master looter.
    local byRule = entry.ruleTarget and lower(entry.ruleTarget) == lower(recipient)
    if state ~= "parked" and not NO_TALLY[state] and isPlayer(recipient) and not byRule then
        if winner and lower(winner) ~= lower(recipient) then
            holder, recipient = recipient, winner
        elseif not winner then
            state = "held"
        end
    end
    db.nextID = db.nextID + 1
    local record = {
        id = db.nextID,
        item = entry.item or L["Unknown item"],
        itemID = itemIDFromLink(entry.item),
        npc = entry.npc,
        boss = entry.boss,
        chest = entry.chest,
        rule = byRule or nil,
        recipient = field(recipient),
        state = state,
        holder = holder and field(holder),
        confirmed = confirmed and true or false,
        rolls = table.getn(entry.rolls or {}),
        roll = roll and roll.value,
        spec = roll and roll.kind,
        low = roll and roll.low,
        high = roll and roll.high,
        winner = winner,
        token = isToken(entry.item) or nil,
        rollLog = log,
        time = date("%H:%M"),
        at = time(),
    }
    table.insert(db.history, 1, record)
    db.startedAt = db.startedAt or record.at
    while table.getn(db.history) > MAX_HISTORY do
        table.remove(db.history)
    end
    if NO_TALLY[record.state] then record.roll, record.spec, record.low, record.high, record.winner = nil, nil, nil, nil, nil end
    if bundled then
        -- One copy of a bundle: the rest stays in the loot list for the next
        -- winner (the callers put that name in the box).
        local owner = lower(roll and roll.name or recipient)
        entry.count = entry.count - 1
        -- entry.awarded counts the copies each player got (FR-RL-059: a
        -- player may win several); the hand-out takes one of their wins.
        entry.awarded = entry.awarded or {}
        entry.awarded[owner] = (tonumber(entry.awarded[owner]) or 0) + 1
        for i = 1, table.getn(entry.winners or {}) do
            if lower(entry.winners[i].name) == owner then
                table.remove(entry.winners, i)
                break
            end
        end
        entry.winner = entry.winners and entry.winners[1]
        publish(record, true)
        return record
    end
    entry.record = record
    publish(record, true)
    for index = table.getn(active), 1, -1 do
        if active[index] == entry then table.remove(active, index) end
    end
    if selected == entry then selected = nil end
    return record
end

-- buildExport renders "RS2;LOOT;<raidID>;<recorder>;<startedAt>;<exportedAt>"
-- followed by "<id>;<awardedAt>;<npcID or ->;<itemID or ->;<recipient>;<state>;
-- <roll or ->;<ms|os|->;<low-high or ->;<roll winner or ->" per award, oldest
-- first. The winner tells the website who a held item goes to. The range shows
-- enhanced rolls (e.g. 21-120), whose points the website deducts. IDs never change, so the website can update lines it
-- already imported; removed awards stay in the export as "deleted" tombstones.
-- The separator is ";" because "|" starts escape sequences ("|T", "|c") in a
-- WoW EditBox, and character names cannot contain ";".
local function buildExport(raidID, recorder, startedAt, exportedAt, history)
    local lines = { table.concat({ EXPORT_FORMAT, "LOOT", tostring(raidID), field(recorder),
        tostring(startedAt or exportedAt), tostring(exportedAt) }, ";") }
    for i = table.getn(history), 1, -1 do
        local r = history[i]
        lines[table.getn(lines) + 1] = table.concat({ tostring(r.id), tostring(r.at or 0),
            r.npc and tostring(r.npc) or "-", r.itemID and tostring(r.itemID) or "-",
            field(r.recipient), r.state or "manual", r.roll and tostring(r.roll) or "-",
            r.spec or "-", r.low and (r.low .. "-" .. r.high) or "-",
            r.winner and field(r.winner) ~= "" and field(r.winner) or "-" }, ";")
    end
    return table.concat(lines, "\n")
end

local stateLabels = { given = L["GIVEN"], held = L["HELD BY YOU"], manual = L["MANUAL"], deleted = L["REMOVED"],
    parked = L["OPEN"], disenchanted = L["DISENCHANT"], bank = L["GUILD BANK"] }

-- The core's functions that do not fit in the main chunk's 200 locals.
local roster = { offeredRaids = {} }

-- The roll mode (FR-RL-073): "normal", "enhanced" (default) or "focus".
function roster.rollMode() return ensureDatabase().rollMode or "enhanced" end
function roster.setRollMode(mode)
    if not ROLL_MODES[mode] then return false end
    ensureDatabase().rollMode = mode ~= "enhanced" and mode or nil
    ui.refresh()
    return true
end
-- roster.modeKind: the kind of a roll in this mode; nil when it does not count.
function roster.modeKind(low, high)
    local kind, mode = rollKind(low, high), roster.rollMode()
    if kind == "fr" and mode ~= "focus" then return nil end
    if kind == "ms" and low > 1 and mode ~= "enhanced" then return nil end
    return kind
end
-- roster.rollStartText: the roll start line names the rolls that count.
function roster.rollStartText()
    local mode = roster.rollMode()
    if mode == "normal" then return L["[Loot] %s - /rnd now! %d seconds. /rnd 100 main spec, /rnd 99 off spec."] end
    if mode == "focus" then
        return L["[Loot] %s - /rnd now! %d seconds. /rnd 100 main spec, /rnd 99 off spec, /rnd 101-200 focus (2 per raid)."]
    end
    return L["[Loot] %s - /rnd now! %d seconds. /rnd 100 main spec (enhanced: 1+X to 100+X, X up to 50), /rnd 99 off spec."]
end
-- roster.focusWon: items `name` won with a focus roll this raid, decided ones
-- included; a lost focus roll is not used up (FR-RL-073).
function roster.focusWon(name)
    local key, n = lower(name), 0
    for _, r in ipairs(ensureDatabase().history) do
        if r.spec == "fr" and r.state ~= "deleted" and lower((r.state == "held" and r.winner) or r.recipient or "") == key then
            n = n + 1
        end
    end
    for _, entry in ipairs(active) do
        for _, w in ipairs(entry.winners or { entry.winner }) do
            if w.kind == "fr" and lower(w.name) == key then n = n + 1 end
        end
    end
    return n
end
-- roster.soleEnhanced: when the item's only main-spec roll is enhanced, it
-- counts as plain main spec without its points, which the player keeps (FR-RL-073).
function roster.soleEnhanced(entry)
    local main
    for _, r in ipairs(entry.rolls) do
        if r.kind == "ms" then
            if main then return end
            main = r
        end
    end
    if main and main.low and main.low > 1 then
        main.value = main.value - (main.low - 1)
        main.low, main.high, main.kept = 1, 100, true
    end
end

-- roster.denied stops a change by someone who is not an editor (Access.lua)
-- and says why, in the window and in chat.
function roster.denied()
    if not ns.mayEdit or ns.mayEdit() then return false end
    ui.status(ns.deniedText())
    say(ns.deniedText())
    return true
end

local function activeRollCount(entry)
    return table.getn(entry.rolls)
end

local function selectedEntry()
    if not selected then return nil end
    for _, entry in ipairs(active) do
        if entry == selected then return entry end
    end
    selected = nil
end

-- Rolls belong to the entry whose roll is running, not to whatever row the
-- master looter happens to have selected (new loot or clicks must not steal them).
local function rollingEntry()
    local latest
    for _, entry in ipairs(active) do
        if entry.endsAt and not entry.winner and (not latest or entry.startedAt > latest.startedAt) then
            latest = entry
        end
    end
    return latest
end

-- lootSlotOf returns the slot of `entry` in the open master-loot window, if any.
local function lootSlotOf(entry)
    if not entry then return nil end
    local method = GetLootMethod()
    if method ~= "master" then return nil end
    for slot, info in pairs(lootSlots) do
        if info.entry == entry and GetLootSlotLink(slot) == info.link then return slot end
    end
end

local function candidateIndex(name)
    for i = 1, 40 do
        local candidate = GetMasterLootCandidate(i)
        if candidate and lower(candidate) == lower(name) then return i end
    end
end

-- raidMembers lists the group: name, raid group and class token.
function roster.members()
    local members = {}
    local count = GetNumRaidMembers()
    if count and count > 0 then
        for i = 1, count do
            local name, _, group, _, _, class = GetRaidRosterInfo(i)
            if name then table.insert(members, { name = name, group = group or 1, class = class }) end
        end
        return members
    end
    for i = 0, GetNumPartyMembers() do
        local unit = i == 0 and "player" or ("party" .. i)
        local name = UnitName(unit)
        if name then table.insert(members, { name = name, group = 1, class = select(2, UnitClass(unit)) }) end
    end
    return members
end

-- winningRoll is the top counted roll of the last round in a sorted roll log.
local function winningRoll(log)
    local best
    for _, r in ipairs(log) do
        if not r.note and (not best or r.round > best.round) then best = r end
    end
    return best
end

-- openRecords: awards still to be rolled (parked, or kept without a roll),
-- oldest first, except those whose later roll is already in the roll list.
local function openRecords()
    local rolling, list = {}, {}
    for _, entry in ipairs(active) do
        if entry.later and entry.records then
            for _, record in ipairs(entry.records) do rolling[record] = true end
        elseif entry.later and entry.record then
            rolling[entry.record] = true
        end
    end
    local history = ensureDatabase().history
    for i = table.getn(history), 1, -1 do
        local record = history[i]
        if isOpenAward(record) and not rolling[record] then table.insert(list, record) end
    end
    return list
end

-- The loot source identifies a corpse or chest across reopened loot windows:
-- the dead target's GUID, else the dead corpse under the mouse (a right-click
-- loots without targeting), else the latest creature death (chests).
local function ensureWindowSource()
    if windowKey then return end
    windowCount = windowCount + 1
    local guid, name
    for _, unit in ipairs({ "target", "mouseover" }) do
        if not guid and UnitExists(unit) and UnitIsDead(unit) and not UnitIsPlayer(unit) then
            guid, name = UnitGUID(unit), UnitName(unit)
        end
    end
    -- Boss names (FR-RL-040, Bosses.lua): a corpse teaches its name; loot from
    -- no corpse (gunship, Valithria) belongs to a boss fight that just ended.
    roster.windowBoss, roster.windowChest, roster.windowCorpse = nil, nil, guid and true or nil
    roster.windowEntries = {}
    if guid then
        windowKey, windowNpc = guid, npcFromGUID(guid)
        if ns.learnName then ns.learnName(windowNpc, name) end
        roster.windowBoss = ns.corpseBoss and ns.corpseBoss(windowNpc) or nil   -- FR-RL-064
    elseif lastKill then
        windowKey, windowNpc = "kill:" .. lastKill.guid, lastKill.npc
        if ns.learnName then ns.learnName(lastKill.npc, lastKill.name) end
        roster.windowChest = ns.chestName and ns.chestName() or nil   -- FR-RL-063
        roster.windowBoss = ns.chestBoss and ns.chestBoss(roster.windowChest) or nil
    else
        windowKey, windowNpc = "window:" .. windowCount, nil
        roster.windowChest = ns.chestName and ns.chestName() or nil   -- FR-RL-063
        roster.windowBoss = ns.chestBoss and ns.chestBoss(roster.windowChest) or nil
    end
end

-- Each copy of an item on a source is listed once, however often the corpse
-- is opened: the n-th copy of a link in the window is the n-th copy listed
-- from that source and not handed out yet. Slots are no key, since the client
-- lists the remaining items from slot 1 on when a corpse is opened again
-- (raid of 2026-10-26: reopening the boss listed its loot again).
local function addMasterLootItem(slot, seen)
    local item = GetLootSlotLink(slot)
    if not item or item == "" then return end
    -- Only items at or above the group's loot threshold are worth a roll.
    local _, _, _, quality = GetLootSlotInfo(slot)
    local threshold = GetLootThreshold()
    if quality and threshold and quality < threshold then return end
    ensureWindowSource()
    local key = windowKey .. ":" .. item
    seen[key] = (seen[key] or 0) + 1
    local copies = drops[key] or {}
    drops[key] = copies
    local entry = copies[seen[key]]
    if entry then
        lootSlots[slot] = { entry = entry, link = item, key = key }
        return
    end
    -- Identical tokens from one corpse are one bundle, rolled once (raid
    -- feedback 2026-10-19), while nothing has been rolled for it yet.
    if isToken(item) then
        for _, other in ipairs(active) do
            if other.window == windowKey and other.item == item and not other.later and not other.rollLog then
                other.count = (other.count or 1) + 1
                table.insert(copies, other)
                lootSlots[slot] = { entry = other, link = item, key = key }
                ui.refresh()
                return
            end
        end
    end
    entry = { slot = slot, item = item, npc = windowNpc, boss = roster.windowBoss, chest = roster.windowChest, rolls = {},
        window = windowKey }
    table.insert(copies, entry)
    table.insert(roster.windowEntries, entry)
    lootSlots[slot] = { entry = entry, link = item, key = key }
    table.insert(active, 1, entry)
    while table.getn(active) > MAX_ACTIVE do table.remove(active) end
    -- New loot needs attention: leave the roll log of an old award.
    if not selectedEntry() then selected = entry end
    ui.refresh()
end

local handedSlots = {}   -- slot -> link handed out in this window, until the server empties it

local function captureMasterLoot()
    local count = GetNumLootItems() or 0
    local oldSlots, changed = lootSlots, false
    lootSlots = {}
    local seen = {}
    for slot = 1, count do
        if handedSlots[slot] and handedSlots[slot] == GetLootSlotLink(slot) then
            -- Handed out, not emptied yet: it is no copy left on the source.
            changed = changed or oldSlots[slot] ~= nil
        else
            handedSlots[slot] = nil
            addMasterLootItem(slot, seen)
        end
    end
    for slot, old in pairs(oldSlots) do
        local current = lootSlots[slot]
        if not current or current.entry ~= old.entry or current.link ~= old.link then changed = true end
    end
    for slot in pairs(lootSlots) do
        if not oldSlots[slot] then changed = true end
    end
    if changed then roster.refreshWindowBoss() end
    return changed
end

-- roster.refreshWindowBoss: the client lists an item it has not cached yet
-- without a link and adds it a moment later (live, 2026-12-02: a first
-- gunship chest showed only "NPC 37035"). When the items now name a boss
-- (FR-RL-064), it becomes the window's boss, also for its items listed or
-- handed out before that still carry the old guess; a boss picked by hand stays.
function roster.refreshWindowBoss()
    if not windowKey or not ns.lootWindowBoss then return end
    local boss
    if roster.windowCorpse then boss = ns.corpseBoss and ns.corpseBoss(windowNpc) else boss = ns.lootWindowBoss() end
    local old = roster.windowBoss
    if not boss or boss == old then return end
    roster.windowBoss = boss
    for _, entry in ipairs(roster.windowEntries or {}) do
        if entry.boss == old then entry.boss = boss end
        if entry.record and entry.record.boss == old then entry.record.boss = boss end
    end
end

-- forgetCopy: a handed-out copy has left its source.
local function forgetCopy(info)
    local copies = info and info.key and drops[info.key]
    if not copies then return end
    for i, entry in ipairs(copies) do
        if entry == info.entry then
            table.remove(copies, i)
            return
        end
    end
end

-- onGiveMasterLoot runs after every master-loot handout, from this ledger or
-- from the default master-loot menu, and records the real recipient.
local parkSlots = {}     -- loot slot -> state ("parked", "disenchanted", "bank") of a special handout
local pendingHandouts = {} -- loot slot -> request, until the server's loot line confirms it
local finishLaterRoll   -- defined with the award button

-- completeMasterHandout changes the ledger only after the client confirms the
-- recipient received the item. GiveMasterLoot itself can be rejected silently.
local function completeMasterHandout(pending)
    local slot, info, entry = pending.slot, pending.info, pending.entry
    forgetCopy(info)
    handedSlots[slot] = pending.link
    local record = entry.record
    if record then
        -- Recorded by hand before the handout: the handout is the truth.
        record.recipient, record.holder = field(pending.name), nil
        record.state = pending.mode or "given"
        if not pending.mode and isPlayer(pending.name) then
            if record.winner and lower(record.winner) ~= lower(pending.name) then
                record.recipient, record.holder = field(record.winner), field(pending.name)
            elseif not record.winner then
                record.state = "held"
            end
        end
        if NO_TALLY[pending.mode] then record.roll, record.spec, record.low, record.high, record.winner = nil, nil, nil, nil, nil end
        record.confirmed = true
        publish(record)
    else
        record = recordAward(entry, pending.name, pending.mode or "given", true)
        ui.suggest(entry)   -- a bundle's next winner
    end
    ui.status(string.format(L["Award #%d confirmed: %s received the item."], record.id, record.recipient))
    announceAward(record)
    ui.refresh()
    ui.refreshMasterLoot()
end

local function onGiveMasterLoot(slot, candidate)
    local name = GetMasterLootCandidate(candidate)
    local info = lootSlots[slot]
    local link = (info and info.link) or GetLootSlotLink(slot)
    if not name or not link then return end
    local mode = parkSlots[slot]
    parkSlots[slot] = nil
    local entry = info and info.entry or { item = link, npc = windowNpc, boss = roster.windowBoss, chest = roster.windowChest,
        rolls = {} }
    pendingHandouts[slot] = { slot = slot, info = info, entry = entry, link = link, name = name, mode = mode, at = GetTime() }
    ui.status(string.format(L["Giving %s to %s; waiting for loot confirmation."], link, name))
end
hooksecurefunc("GiveMasterLoot", onGiveMasterLoot)

-- onLootMessage confirms a handout once the server's loot line arrives.
local function onLootMessage(message)
    patterns.lootOther = patterns.lootOther or patternFromFormat(LOOT_ITEM)
    patterns.lootSelf = patterns.lootSelf or patternFromFormat(LOOT_ITEM_SELF)
    local name, link
    if patterns.lootOther then name, link = string.match(message or "", patterns.lootOther) end
    if not name and patterns.lootSelf then
        link = string.match(message or "", patterns.lootSelf)
        name = link and playerName()
    end
    local itemID = itemIDFromLink(link)
    if not itemID then return end
    for slot, pending in pairs(pendingHandouts) do
        if itemIDFromLink(pending.link) == itemID and lower(pending.name) == lower(name) then
            pendingHandouts[slot] = nil
            completeMasterHandout(pending)
            return
        end
    end
    for _, record in ipairs(ensureDatabase().history) do
        -- Only the recorder confirms and announces an award: another ledger in
        -- the group gets the confirmation with the shared record (two ledgers
        -- announced every item twice in the raid of 2026-10-19).
        if not record.confirmed and record.state ~= "deleted" and record.itemID == itemID
            and lower(record.holder or record.recipient) == lower(name) and lower(record.origin or playerName()) == lower(playerName()) then
            record.confirmed = true
            publish(record)
            ui.status(string.format(L["Award #%d confirmed: %s received the item."], record.id, record.recipient))
            announceAward(record)
            ui.refresh()
            ui.refreshMasterLoot()
            return
        end
    end
end

-- setRecipient corrects an award by hand, e.g. when someone else held a unique
-- item for a moment and traded it on to the winner. Without a name the
-- current player target is used. With `roll` (a re-decided roll), that roll's
-- player becomes the award's winner.
local function setRecipient(id, name, roll, raid)
    if roster.denied() then return false end
    local record = findRecord(id, raid)
    if not record then
        say(string.format(L["no award #%s."], tostring(id)))
        return false
    end
    name = trim(name)
    if name == "" then
        if not UnitExists("target") or not UnitIsPlayer("target") then
            say(L["give a name or target the recipient."])
            return false
        end
        name = UnitName("target")
    end
    record.recipient = field(name)
    if roll then record.winner, record.spec = roll.name, roll.kind end
    -- A correction names who has the item; it also closes an open award.
    record.state, record.holder = "manual", nil
    record.confirmed = true
    record.roll, record.low, record.high = roll and roll.value, roll and roll.low, roll and roll.high
    publish(record)
    ui.status(string.format(L["Award #%d now goes to %s."], record.id, record.recipient))
    -- A saved raid's correction is not news for this raid's chat.
    if not raid or raid == ensureDatabase() then announceAward(record, L["corrected"]) end
    ui.refresh()
    return true
end

local function deleteRecord(id, raid)
    if roster.denied() then return end
    local record = findRecord(id, raid)
    if not record or record.state == "deleted" then
        say(string.format(L["no award #%s."], tostring(id)))
        return
    end
    record.state = "deleted"
    publish(record)   -- stays selected in VERGABEN, where it can be restored
    ui.status(string.format(L["Award #%d removed; the export keeps it as deleted."], record.id))
    ui.refresh()
end

-- Receiving the shared ledger -------------------------------------------------
local STATES = { given = true, held = true, manual = true, deleted = true, parked = true, disenchanted = true, bank = true }
local NOTE_NAMES = { r = "re-roll", t = "not in tie-break", p = "passed", n = "not counted", l = "too late",
    f = "no focus left" }

local function split(text)
    local fields = {}
    for value in string.gmatch(text .. ";", "([^;]*);") do table.insert(fields, value) end
    return fields
end

local function inGroup(name)
    local key = lower(name)
    if GetNumRaidMembers() and GetNumRaidMembers() > 0 then
        for i = 1, GetNumRaidMembers() do
            if lower(GetRaidRosterInfo(i)) == key then return true end
        end
        return false
    end
    for i = 1, GetNumPartyMembers() do
        if lower(UnitName("party" .. i)) == key then return true end
    end
    return false
end

local function findShared(origin, id, raid)
    for _, record in ipairs((raid or ensureDatabase()).history) do
        if record.id == id and lower(record.origin or playerName()) == lower(origin) then return record end
    end
end

-- offerRaid tells the player that `sender`'s ledger holds raid `session`, which
-- is kept under HISTORY, and asks whether to make it the current raid: once per
-- raid, and again after each /ledger sync (FR-RL-022, FR-RL-026).
function saved.offer(session, sender)
    if roster.offeredRaids[session] then return end
    roster.offeredRaids[session] = true
    say(string.format(L["%s's ledger holds another raid; it is kept under HISTORY. Yours stays the current raid."], sender))
    StaticPopup_Show("RAIDLEDGER_FOLLOW_RAID", sender, nil, { session = session, sender = sender })
end

-- acceptSession returns the raid a message about raid `session` belongs in:
-- the current raid, a saved one, or nil. A ledger without awards of its own
-- follows the sender's raid (its old awards are kept under HISTORY); one with
-- its own awards keeps its raid and stores the other one beside it
-- (FR-RL-026). `closed` marks a correction of a finished raid, which only
-- ledgers holding that raid apply (FR-RL-027).
local function acceptSession(session, sender, mark)
    local db = ensureDatabase()
    if session == "" then return nil end
    if session == db.session then return db end
    local raid = saved.find(session)
    if mark == "1" then return raid end
    if mark == "2" then
        -- A finished raid shared from VERLAUF (FR-RL-030): keep it, say so
        -- once, never switch to it.
        if not raid then
            local key = lower(sender)
            saved.sharedBy[key] = saved.sharedBy[key] or {}
            local mine = saved.sharedBy[key]
            if not mine[session] then
                if (mine.n or 0) >= 5 then return nil end
                mine[session], mine.n = true, (mine.n or 0) + 1
            end
            raid = { session = session, recorder = saved.recorderOf(session) or field(sender), history = {},
                tallyAdjust = {} }
            saved.insert(raid)
            saved.trim()
            if not saved.find(session) then return nil end   -- older than every raid kept
        end
        if not saved.toldShared[session] then
            saved.toldShared[session] = true
            say(string.format(L["%s shared the raid of %s; it is kept under HISTORY."], sender, saved.label(raid)))
        end
        return raid
    end
    local own = false
    for _, record in ipairs(db.history) do
        if lower(record.origin or playerName()) == lower(playerName()) then own = true break end
    end
    if not own then
        if raid then
            saved.reopen(raid, true)
        else
            saved.close()
            db.history, db.session, db.startedAt, db.raidID, db.disenchanter, db.tallyAdjust = {}, session, nil, nil, nil, {}
        end
        return db
    end
    if not raid then
        local key = lower(sender)
        if saved.storedBy[key] and saved.storedBy[key] ~= session then return nil end
        saved.storedBy[key] = session
        raid = { session = session, recorder = saved.recorderOf(session) or field(sender), history = {}, tallyAdjust = {} }
        table.insert(db.raids, 1, raid)
        saved.trim()
    end
    saved.offer(session, sender)
    return raid
end

-- A name from another ledger (origin, recipient, winner): a character name, never an escape code
-- (Addon Forge SC-019: received text is checked and bounded before it is shown or kept).
local function receivedName(value, optional)
    if value == nil or value == "" then return optional end
    return string.len(value) <= 48 and not string.find(value, "[|;%c]")
end

local function applyRecord(f, sender)
    local id, rev = tonumber(f[4]), tonumber(f[5])
    -- With an editor list, only editors' ledgers change ours.
    if ns.trusts and not ns.trusts(sender) then return end
    if not id or not rev or f[3] == "" or table.getn(f) < 19 then return end
    -- A malformed line is dropped, never repaired (MSG-RL-1): its time and item must be numbers, its
    -- names names, its clock time HH:MM.
    local itemNumber = tonumber(f[7])
    if not tonumber(f[6]) or not itemNumber or itemNumber < 1 or itemNumber ~= math.floor(itemNumber) then return end
    if not receivedName(f[3]) or not receivedName(f[9]) or not receivedName(f[16], true) then return end
    if f[19] ~= "" and not string.find(f[19], "^%d%d?:%d%d$") then return end
    local raid = acceptSession(f[2], sender, (f[20] == "1" or f[20] == "2") and f[20] or nil)
    if not raid then return end
    local db = ensureDatabase()
    local record = findShared(f[3], id, raid)
    if record and (record.rev or 0) >= rev then return end
    local at = tonumber(f[6]) or 0
    if not record then
        record = { id = id, origin = f[3] }
        local position = table.getn(raid.history) + 1
        for i, other in ipairs(raid.history) do
            if (other.at or 0) < at then position = i break end
        end
        table.insert(raid.history, position, record)
    end
    local itemID = tonumber(f[7])
    record.rev, record.at, record.itemID, record.npc = rev, at, itemID, tonumber(f[8])
    record.item = (itemID and select(2, GetItemInfo(itemID))) or record.item or ("item:" .. (itemID or 0))
    -- Not cached yet (item 50667 in the raid of 2026-10-19): ask the server;
    -- the history shows the link once it has arrived.
    if itemID and string.sub(record.item, 1, 5) == "item:" then
        scanTip:SetOwner(WorldFrame, "ANCHOR_NONE")
        scanTip:SetHyperlink("item:" .. itemID)
        scanTip:Hide()
    end
    record.recipient, record.state, record.confirmed = f[9], STATES[f[10]] and f[10] or "manual", f[11] == "1"
    record.spec = (f[12] == "ms" or f[12] == "os" or f[12] == "boe" or f[12] == "fr") and f[12] or nil
    record.roll, record.low, record.high = tonumber(f[13]), tonumber(f[14]), tonumber(f[15])
    record.winner = f[16] ~= "" and f[16] or nil
    record.rolls, record.token = tonumber(f[17]) or 0, f[18] == "1" or nil
    record.time = f[19] ~= "" and f[19] or date("%H:%M", at)
    -- Our own awards coming back (after a crash): never reuse their numbers.
    if lower(f[3]) == lower(playerName()) then db.nextID = math.max(db.nextID, id) end
    raid.startedAt = math.min(raid.startedAt or at, at)
    ui.refresh()
end

local function applyLog(f, sender)
    local id, part, total = tonumber(f[4]), tonumber(f[5]), tonumber(f[6])
    if ns.trusts and not ns.trusts(sender) then return end
    if not (id and part and total) or total > 40 then return end
    -- A log of a saved raid (shared or corrected) joins it without a question.
    local raid = (f[2] ~= ensureDatabase().session and saved.find(f[2])) or acceptSession(f[2], sender)
    local record = raid and findShared(f[3], id, raid)
    if not record then return end
    record.logParts = record.logParts or {}
    record.logParts[part] = f[7] or ""
    for i = 1, total do
        if not record.logParts[i] then return end
    end
    local log = {}
    for i = 1, total do
        for entry in string.gmatch(record.logParts[i], "[^/]+") do
            local name, value, low, high, round, code, tally = string.match(entry,
                "^([^,]*),(%d+),(%d+),(%d+),(%d+),(%a?),(%d*)$")
            if name then
                low, high = tonumber(low), tonumber(high)
                table.insert(log, { name = name, value = tonumber(value), low = low, high = high,
                    round = tonumber(round),
                    kind = code ~= "x" and (record.spec == "boe" and "boe" or rollKind(low, high)) or nil,
                    note = code == "x" and (low .. "-" .. high) or NOTE_NAMES[code], tally = tonumber(tally) })
            end
        end
    end
    record.rollLog, record.logParts = log, nil
    ui.refresh()
end

-- openSnapshot lists the items still waiting in the roll list for wishlist
-- addons: "itemID:status:source:winner" with status o (open), r (rolling) or
-- w (won, not handed out yet) and source c (corpse) or a<award id> (an open
-- award being rolled later).
local lastOpenSnapshot = ""   -- nothing to share until items appear
local function openSnapshot()
    local parts = {}
    for _, entry in ipairs(active) do
        local itemID = itemIDFromLink(entry.item)
        if itemID then
            local status = entry.winner and "w" or (entry.endsAt and "r") or "o"
            local source = entry.later and entry.record and ("a" .. entry.record.id) or "c"
            table.insert(parts, table.concat({ itemID, status, source,
                entry.winner and field(entry.winner.name) or "" }, ":"))
        end
    end
    return table.concat(parts, ",")
end

local function shareOpenItems(force)
    if not groupChannel() then return end
    local snapshot = openSnapshot()
    if snapshot == lastOpenSnapshot and not force then return end
    lastOpenSnapshot = snapshot
    queue(table.concat({ "O", currentSession(), field(playerName()), snapshot }, ";"))
end

-- answerSync sends our own awards, and the asker's (their backup), so a
-- master looter whose client crashed gets the ledger back, and the awards of
-- ledgers that are not in the group, which cannot answer (FR-RL-029).
local function answerSync(asker)
    shareOpenItems(true)
    for _, fix in pairs(ensureDatabase().tallyAdjust or {}) do queue(roster.encodeAdjust(fix)) end
    for i = table.getn(ensureDatabase().history), 1, -1 do
        local record = ensureDatabase().history[i]
        local origin = lower(record.origin or playerName())
        if origin == lower(playerName()) or origin == lower(asker) or not inGroup(record.origin or playerName()) then
            record.origin = record.origin or playerName()
            queue(encodeRecord(record))
            for _, message in ipairs(encodeLog(record)) do queue(message) end
        end
    end
end

local function requestSync()
    queue(table.concat({ "Q", ensureDatabase().session or "-", field(playerName()) }, ";"))
end

-- requestWishlists asks the group's RaidWishlist addons for their lists.
local function requestWishlists()
    queue("WQ;" .. field(playerName()))
end

local function onAddonMessage(prefix, message, channel, sender)
    if prefix ~= SYNC_PREFIX or type(message) ~= "string" or not sender or isPlayer(sender) then return end
    if channel ~= "RAID" and channel ~= "PARTY" or not inGroup(sender) then return end
    local f = split(message)
    if ns.onMessage and ns.onMessage(f, sender) then return end   -- hellos, editors (Access.lua)
    if f[1] == "A" then
        applyRecord(f, sender)
    elseif f[1] == "L" then
        applyLog(f, sender)
    elseif f[1] == "Q" and lower(f[3] or "") == lower(sender) then
        answerSync(sender)
    elseif f[1] == "W" then
        if applyWishlist(f, sender) then ui.refresh() end
    elseif f[1] == "T" then
        roster.applyAdjust(f, sender)
    elseif f[1] == "D" then
        roster.applyDisenchanter(f, sender)
    elseif ns.moduleMessage then
        ns.moduleMessage(f, sender)   -- kinds of the modules, e.g. a mate's trade X (Modules.lua, FR-RL-060)
    end
end

---------------------------------------------------------------------------
-- Tally corrections (UI feedback 2026-10-19): editors add or take items per
-- player on top of the awards, e.g. for loot from before the ledger ran. Four
-- counters: items main/off spec (ms, os), tokens main/off spec (tms, tos).
-- Shared as "T;session;name;ms;os;tms;tos;changedAt", reset by a new raid,
-- never in the website export.
---------------------------------------------------------------------------
local ADJUST_KEYS = { "ms", "os", "tms", "tos" }

function roster.encodeAdjust(fix)
    return table.concat({ "T", currentSession(), field(fix.name), fix.ms or 0, fix.os or 0, fix.tms or 0, fix.tos or 0,
        fix.at or 0 }, ";")
end

function roster.adjustments()
    local db = ensureDatabase()
    db.tallyAdjust = db.tallyAdjust or {}
    return db.tallyAdjust
end

-- roster.adjustTally changes one counter of `name` by `delta` (or sets all to
-- 0 with counter "reset").
function roster.adjustTally(name, counter, delta)
    if roster.denied() then return false end
    name = field(trim(name))
    if name == "" then return false end
    local all = roster.adjustments()
    local fix = all[lower(name)] or { name = name, ms = 0, os = 0, tms = 0, tos = 0 }
    if counter == "reset" then
        for _, key in ipairs(ADJUST_KEYS) do fix[key] = 0 end
    else
        fix[counter] = (fix[counter] or 0) + delta
    end
    fix.at = math.max(time(), (fix.at or 0) + 1)
    all[lower(name)] = fix
    queue(roster.encodeAdjust(fix))
    ui.refresh()
    return true
end

function roster.applyAdjust(f, sender)
    if ns.trusts and not ns.trusts(sender) then return end
    local at = tonumber(f[8])
    if not at or (f[3] or "") == "" then return end
    -- A malformed correction is dropped, never read as zeros (MSG-RL-5): four whole counts and a name.
    if not receivedName(f[3]) then return end
    for i = 4, 7 do
        local count = tonumber(f[i])
        if not count or count ~= math.floor(count) or math.abs(count) > 999 then return end
    end
    local raid = acceptSession(f[2], sender)
    if not raid then return end
    raid.tallyAdjust = raid.tallyAdjust or {}
    local all = raid.tallyAdjust
    local key = lower(f[3])
    if all[key] and (all[key].at or 0) >= at then return end
    all[key] = { name = f[3], ms = tonumber(f[4]) or 0, os = tonumber(f[5]) or 0, tms = tonumber(f[6]) or 0,
        tos = tonumber(f[7]) or 0, at = at }
    ui.refresh()
end

function ns.resetTallyAdjustments()
    ensureDatabase().tallyAdjust = {}
end

local function setRaidID(value)
    ensureDatabase().raidID = tonumber(value)
    ui.refresh()
end

-- A new raid starts an empty ledger, so its loot is never exported under the
-- previous raid's ID. The finished raid is kept under HISTORY (FR-RL-023).
-- Award IDs keep counting up.
local function startNewRaid(quiet)
    if ns.testMode then
        say(L["not in test mode: end it first (/ledger test off)."])
        return
    end
    local db = ensureDatabase()
    saved.close()
    db.history = {}
    db.startedAt = nil
    db.raidID = nil
    db.session = nil   -- the next award starts a new shared ledger
    db.disenchanter = nil
    db.trades = nil
    editing = nil
    ns.resetTallyAdjustments()
    saved.shown = nil
    if not quiet then say(L["new raid: the award ledger is empty; the last raid is kept under HISTORY."]) end
    -- A reopened saved raid (quiet) keeps the item rules (FR-RL-069) and the roll mode (FR-RL-073).
    if not quiet and ns.rules and ns.rules.reset then ns.rules.reset() end
    if not quiet then db.rollMode = nil end
    if ns.refreshOptions then ns.refreshOptions() end
    ui.refresh()
end

-- saved.reopen makes a saved raid the current raid again (FR-RL-025); the
-- current raid is kept under HISTORY. Wishlists are told with
-- "R;session;origin", since they follow only newer raids by themselves; a
-- ledger that only follows another ledger's raid (`follow`) tells nobody.
function saved.reopen(raid, follow)
    local db = ensureDatabase()
    for i, other in ipairs(db.raids) do
        if other == raid then table.remove(db.raids, i) break end
    end
    startNewRaid(true)
    db.history, db.session, db.startedAt = raid.history, raid.session, raid.startedAt
    db.raidID, db.disenchanter, db.tallyAdjust = raid.raidID, raid.disenchanter, raid.tallyAdjust or {}
    db.trades = raid.trades
    if not follow then queue(table.concat({ "R", raid.session, field(playerName()) }, ";")) end
    ui.refresh()
end

-- saved.delete removes a saved raid from this ledger only (FR-RL-028).
function saved.delete(raid)
    local raids = ensureDatabase().raids
    for i, other in ipairs(raids) do
        if other == raid then
            table.remove(raids, i)
            if saved.shown == raid then saved.shown = nil end
            say(string.format(L["raid of %s deleted from your ledger."], saved.label(raid)))
            ui.refresh()
            return true
        end
    end
end

-- saved.label names a raid for lists and questions: "03.11. 19:30  Admin";
-- `short` leaves out the recorder.
function saved.label(raid, short)
    local at = raid.startedAt or tonumber(string.match(raid.session or "", "%-(%d+)$"))
    local when = at and date("%d.%m. %H:%M", at) or ""
    if short then return when end
    return (when ~= "" and when .. "  " or "") .. (raid.recorder or saved.recorderOf(raid.session) or "?")
end

function saved.setKeep(value)
    value = tonumber(value)
    if not value or value < 1 or value ~= math.floor(value) then return false end
    ensureDatabase().keepRaids = value ~= saved.DEFAULT_KEEP and value or nil
    saved.trim()
    ui.refresh()
    return true
end

-- roster.followRaid replaces this ledger with another ledger's raid (FR-RL-022)
-- and asks the group again, so that raid's awards arrive.
function roster.followRaid(data)
    if not data or not data.session then return end
    local raid = saved.find(data.session)
    if raid then
        saved.reopen(raid)
    else
        startNewRaid(true)
        ensureDatabase().session = data.session
    end
    say(string.format(L["now following %s's raid; asked the group for its awards."], data.sender or "?"))
    requestSync()
end

StaticPopupDialogs["RAIDLEDGER_FOLLOW_RAID"] = {
    text = L["%s's ledger holds another raid. Make it your current raid? Yours is kept under HISTORY."],
    button1 = YES,
    button2 = NO,
    OnAccept = function(_, data) roster.followRaid(data) end,
    timeout = 0,
    whileDead = 1,
    hideOnEscape = 1,
}

StaticPopupDialogs["RAIDLEDGER_REOPEN_RAID"] = {
    text = L["Continue the raid of %s? The current raid is kept under HISTORY."],
    button1 = YES,
    button2 = NO,
    OnAccept = function(_, raid) saved.reopen(raid) say(string.format(L["the raid of %s is the current raid again."], saved.label(raid))) end,
    timeout = 0,
    whileDead = 1,
    hideOnEscape = 1,
}

StaticPopupDialogs["RAIDLEDGER_DELETE_RAID"] = {
    text = L["Delete the raid of %s from your ledger? Other players keep their copy."],
    button1 = YES,
    button2 = NO,
    OnAccept = function(_, raid) saved.delete(raid) end,
    OnCancel = function() end,
    timeout = 0,
    whileDead = 1,
    hideOnEscape = 1,
}

StaticPopupDialogs["RAIDLEDGER_NEW_RAID"] = {
    text = L["Start a new raid? The current raid is kept under HISTORY."],
    button1 = YES,
    button2 = NO,
    OnAccept = function() startNewRaid() end,
    timeout = 0,
    whileDead = 1,
    hideOnEscape = 1,
}

local function rollPattern()
    return patternFromFormat(RANDOM_ROLL_RESULT or "%s rolls %d (%d-%d)")
end

-- roster.applyRoll counts one roll for the running roll; test mode
-- (FR-RL-041, TestMode.lua) feeds its made-up rolls through it too. Without a
-- running roll it is a late roll (FR-RL-034).
function roster.applyRoll(name, value, lo, hi)
    local low, high = lo, hi
    local kind = roster.modeKind(lo, hi)
    local entry = rollingEntry()
    if not entry then return roster.lateRoll(name, value, lo, hi, kind) end
    -- A free BoE roll takes plain /rnd 100 only.
    if entry.free then kind = (lo == 1 and hi == 100) and "boe" or nil end
    -- Ignored rolls are kept in the roll log with the reason, for disputes.
    local note
    if not kind then
        -- Only /rnd 100, /rnd 99 and enhanced main-spec ranges count (in a free
        -- roll only /rnd 100); "/rnd 1000" would otherwise win.
        note = low .. "-" .. high
    elseif entry.tieBreak and not entry.tieBreak[name] then
        -- During a tie-break only the tied players may roll.
        note = "not in tie-break"
    elseif kind == "fr" and roster.focusWon(name) >= FOCUS_ROLLS then
        note = "no focus left"   -- FR-RL-073: 2 focus wins per raid
    else
        -- The first roll counts; re-rolls are ignored.
        for _, existing in ipairs(entry.rolls) do
            if existing.name == name then note = "re-roll" end
        end
    end
    entry.rollLog = entry.rollLog or {}
    table.insert(entry.rollLog, { name = name, value = value, round = entry.round or 1, note = note,
        kind = kind, low = lo, high = hi })
    if note then return end
    table.insert(entry.rolls, { name = name, value = value, kind = kind, low = lo, high = hi,
        tally = tallyOf(tallies(isToken(entry.item), entry), name, kind) })
    table.sort(entry.rolls, ranksAbove)
    ui.refresh()
end

local function recordRoll(message)
    local name, roll, low, high = string.match(message or "", rollPattern())
    if not name or not roll then return end
    roster.applyRoll(name, tonumber(roll) or 0, tonumber(low), tonumber(high))
end

-- startSelectedRoll starts a roll for the selected item; with `free` a free
-- BoE roll for any character.
local function startSelectedRoll(free)
    if roster.denied() then return end
    local entry = selectedEntry()
    if not entry then
        ui.status(L["Select a master-loot item before starting a roll."])
        return
    end
    entry.free = (free or entry.disenchanter) and true or nil
    entry.nobody = nil
    entry.rolls = {}
    entry.rollLog = {}
    entry.round = 1
    entry.winner = nil
    entry.tieBreak = nil
    local seconds = rollSeconds()
    entry.endsAt = GetTime() + seconds
    entry.startedAt = GetTime()
    entry.reminders = reminders(seconds)
    entry.rollKey = nil
    -- Late /rnd lines go to this roll until the next one starts (FR-RL-034);
    -- not for free, disenchanter or bundle rolls.
    roster.lastRolled = not (entry.free or entry.disenchanter or (entry.count or 1) > 1) and entry or nil
    if entry.disenchanter then
        announce(string.format(L["[Loot] Disenchanter roll: /rnd 100 now, %d seconds. The winner disenchants this raid's unwanted items."], seconds), true)
        ui.status(string.format(L["%d-second disenchanter roll started."], seconds))
    elseif free then
        -- Not shared: wishlists only prompt for main- and off-spec rolls.
        announce(string.format(L["[Loot] %s - free BoE roll for any character! /rnd 100, %d seconds."], entry.item, seconds), true)
        ui.status(string.format(L["%d-second free BoE roll started."], seconds))
    else
        local item = (entry.count or 1) > 1 and (entry.count .. "x " .. entry.item) or entry.item
        announce(string.format(roster.rollStartText(), item, seconds), true)
        shareRollStart(entry, seconds)
        ui.status(string.format(L["%d-second raid roll started."], seconds))
    end
    ui.refresh()
end

-- startFreeRoll posts an item again for any character (bind on equip): the
-- popup's entry, or the selected item for /ledger free.
local function startFreeRoll(entry)
    if entry then
        if not isActive(entry) then return end
        selected, editing = entry, nil
    end
    entry = selectedEntry()
    if entry and entry.endsAt and not entry.winner then
        say(L["a roll is already running for this item."])
        return
    end
    startSelectedRoll(true)
end

StaticPopupDialogs["RAIDLEDGER_FREE_ROLL"] = {
    text = L["Nobody rolled on %s. Post it again now as a free BoE roll for any character? (Later: select it and /ledger free)"],
    button1 = L["NOW"],
    button2 = L["LATER"],
    OnAccept = function(_, entry) startFreeRoll(entry) end,
    timeout = 0,
    whileDead = 1,
    hideOnEscape = 1,
}

local function joinNames(names)
    local count = table.getn(names)
    if count == 1 then return names[1] end
    return table.concat(names, ", ", 1, count - 1) .. L[" and "] .. names[count]
end

-- Ends a roll: a single top roll wins; a shared top roll starts a tie-break in
-- which only the tied players roll again (and which can tie again).
local function finishRoll(entry)
    entry.endsAt = nil
    if entry.disenchanter and activeRollCount(entry) == 0 then
        roster.endDisenchanterRoll(entry, nil)
        return
    end
    if activeRollCount(entry) == 0 then
        entry.nobody = true
        announce(string.format(L["[Loot] %s - nobody wanted it."], entry.item))
        -- Open tokens are still with their holders: back to OPEN ITEMS (FR-RL-016),
        -- saying that nobody wanted them (FR-RL-031).
        if entry.records then
            for _, record in ipairs(entry.records) do record.nobody = true end
            for index = table.getn(active), 1, -1 do
                if active[index] == entry then table.remove(active, index) end
            end
            if selected == entry then selected = nil end
            ui.refresh()
            return
        end
        -- Nobody needs a BoE item for this character: offer it to everyone.
        if not entry.free and isBindOnEquip(entry.item) then
            local dialog = StaticPopup_Show("RAIDLEDGER_FREE_ROLL", entry.item, nil, entry)
            -- The popup may land in any StaticPopup slot: expose this one to plans.
            if dialog and ForgeTestBridge and ForgeTestBridge.RegisterFrame then
                ForgeTestBridge:RegisterFrame("RaidLedgerFreeRollNow", _G[dialog:GetName() .. "Button1"])
                ForgeTestBridge:RegisterFrame("RaidLedgerFreeRollText", _G[dialog:GetName() .. "Text"])
            end
        end
        return
    end
    -- Tallies may have changed during the roll (other awards): rank again.
    local counts = tallies(isToken(entry.item), entry)   -- tokens rank by the token tally
    for _, roll in ipairs(entry.rolls) do roll.tally = tallyOf(counts, roll.name, roll.kind) end
    table.sort(entry.rolls, ranksAbove)
    if not entry.free then roster.soleEnhanced(entry) end
    if (entry.count or 1) > 1 and not entry.free then return roster.finishBundle(entry) end
    local best = entry.rolls[1]
    local top = best.value
    local tied = {}
    for _, roll in ipairs(entry.rolls) do
        if roll.kind == best.kind and roll.tally == best.tally and roll.value == top then
            table.insert(tied, roll.name)
        end
    end
    if table.getn(tied) > 1 then
        roster.tieBreak(entry, tied, top)
        return
    end
    if entry.disenchanter then
        roster.endDisenchanterRoll(entry, best)
        return
    end
    entry.winner = entry.rolls[1]
    entry.tieBreak = nil
    ui.suggest(entry)
    if entry.free then
        announce(string.format(L["[Loot] %s - free BoE roll won by %s (%d)."], entry.item, best.name, best.value))
        return
    end
    -- A same-spec roll as high as the winner's that lost on the item count
    -- looks like a missed tie-break: say why (FR-RL-036).
    local beaten
    for _, roll in ipairs(entry.rolls) do
        if roll ~= best and roll.kind == best.kind and roll.value >= best.value
            and (roll.tally or 0) > (best.tally or 0) and (not beaten or roll.value > beaten.value) then
            beaten = roll
        end
    end
    announce(string.format(L["[Loot] %s won by %s (%d) - %s%s, %s so far."], entry.item, best.name, best.value,
        SPEC_NAMES[best.kind], best.low and best.low > 1 and (" " .. best.low .. "-" .. best.high) or "",
        ns.specCounts(counts, best.name, isToken(entry.item)))
        .. (beaten and string.format(L[" %s (%d) has more items this raid."], beaten.name, beaten.value) or "")
        .. (best.kept and string.format(L[" Only main-spec roll: %s keeps the points."], best.name) or ""))
    if entry.later then finishLaterRoll(entry, best.name) end
end

-- roster.tieBreak starts a tie-break in which only the `tied` players roll.
function roster.tieBreak(entry, tied, value)
    table.sort(tied)
    entry.tieBreak = {}
    for _, name in ipairs(tied) do entry.tieBreak[name] = true end
    entry.rolls = {}
    entry.round = (entry.round or 1) + 1
    local seconds = tieSeconds()
    entry.endsAt = GetTime() + seconds
    entry.startedAt = GetTime()
    entry.reminders = reminders(seconds)
    announce(string.format(L["[Loot] %s - tie between %s (%d)! %s: /rnd again, %d seconds."],
        entry.item, joinNames(tied), value, table.concat(tied, ", "), seconds), true)
    shareRollStart(entry, seconds, tied)
end

-- roster.shareCopies is the one place that decides who gets which copy of a
-- token bundle (FR-RL-059, chosen by the user on 2026-12-02: "reihum"). It
-- takes the rollers best first and returns one roll per copy: one each in roll
-- order, then again from the best roll. Another rule changes only this
-- function, roster.copyCut and their specs (token_bundles.spec.lua).
function roster.shareCopies(order, copies)
    local out, n = {}, table.getn(order)
    if n == 0 then return out end
    for i = 0, copies - 1 do table.insert(out, order[(i % n) + 1]) end
    return out
end

-- roster.copyCut is the place in the roll order where a tie decides a copy:
-- the last copy with more rollers than copies, else who gets one copy more
-- (0: every roller gets the same number of copies, a tie decides nothing).
function roster.copyCut(rollers, copies)
    if rollers > copies then return copies end
    return copies % rollers
end

-- roster.finishBundle decides a bundle of identical tokens (entry.count
-- copies, raid feedback 2026-10-19) with roster.shareCopies. A tie matters
-- only at roster.copyCut: the players above it keep their place
-- (entry.fixed), the players below it theirs (entry.below), while the tied
-- players roll again. Copies already handed out (entry.awarded) stay with
-- their players.
function roster.finishBundle(entry)
    local function same(a, b) return a.kind == b.kind and a.tally == b.tally and a.value == b.value end
    local fixed, below, given = entry.fixed or {}, entry.below or {}, entry.awarded or {}
    local copies = entry.count
    for _, n in pairs(given) do copies = copies + (tonumber(n) or 1) end
    local order = {}
    for _, r in ipairs(fixed) do table.insert(order, r) end
    local first = table.getn(order)
    for _, r in ipairs(entry.rolls) do table.insert(order, r) end
    local last = table.getn(order)
    for _, r in ipairs(below) do table.insert(order, r) end
    local cut = roster.copyCut(table.getn(order), copies)
    if cut > first and cut < last and same(order[cut], order[cut + 1]) then
        local tied, under, value = {}, {}, order[cut]
        for i = first + 1, last do
            local r = order[i]
            if same(r, value) then table.insert(tied, r.name)
            elseif ranksAbove(r, value) then table.insert(fixed, r)
            else table.insert(under, r) end
        end
        for _, r in ipairs(below) do table.insert(under, r) end
        entry.fixed, entry.below = fixed, under
        roster.tieBreak(entry, tied, value.value)
        return
    end
    local left, winners = {}, {}
    for name, n in pairs(given) do left[name] = tonumber(n) or 1 end
    for _, r in ipairs(roster.shareCopies(order, copies)) do
        local key = string.lower(r.name)
        if (left[key] or 0) > 0 then
            left[key] = left[key] - 1
        elseif table.getn(winners) < entry.count then
            table.insert(winners, r)
        end
    end
    entry.fixed, entry.below, entry.tieBreak = nil, nil, nil
    entry.winners, entry.winner = winners, winners[1]
    ui.suggest(entry)
    local names, seen = {}, {}
    for _, r in ipairs(winners) do
        local key = string.lower(r.name)
        if seen[key] then
            seen[key].n = seen[key].n + 1
        else
            seen[key] = { roll = r, n = 1 }
            table.insert(names, seen[key])
        end
    end
    for i, won in ipairs(names) do
        names[i] = string.format("%s (%d)", won.roll.name, won.roll.value) .. (won.n > 1 and (" x" .. won.n) or "")
    end
    announce(string.format(L["[Loot] %dx %s won by %s."], entry.count, entry.item, table.concat(names, ", ")))
    if table.getn(winners) < entry.count then
        announce(string.format(L["[Loot] %s - %d left: nobody wanted it."], entry.item, entry.count - table.getn(winners)))
    end
    if entry.records then
        local log = sortedRollLog(entry)
        for index, record in ipairs(entry.records) do
            local roll = winners[index]
            if roll then
                local holder = record.recipient
                record.rollLog, record.rolls = log, table.getn(entry.rolls or {})
                record.roll, record.spec, record.low, record.high = roll.value, roll.kind, roll.low, roll.high
                record.winner, record.recipient, record.state = field(roll.name), field(roll.name), "manual"
                record.holder = lower(holder) ~= lower(roll.name) and field(holder) or nil
                record.confirmed = true
                publish(record, true)
                announceAward({ item = record.item, recipient = record.winner, spec = record.spec },
                    record.holder and string.format(L["pick it up from %s"], record.holder) or nil)
            else
                -- A copy nobody won stays open and says so (FR-RL-031).
                record.nobody = true
            end
        end
        for index = table.getn(active), 1, -1 do
            if active[index] == entry then table.remove(active, index) end
        end
        if selected == entry then selected = nil end
        ui.refresh()
    end
end

-- Passes and recounts work on the roll log: a struck roll gets a note, a
-- recount changes the logged roll and keeps what was rolled in `was`. Once the
-- roll has ended the winner is decided again from the latest round that still
-- has counted rolls (after a tie-break: the tied players, then the earlier rolls).
-- roster.lateRoll keeps a /rnd that came after the last roll ended in that
-- roll's log as "too late" (FR-RL-034): on the item while it is still in the
-- loot list, else on its award. It counts only once it is allowed.
function roster.lateRoll(name, value, low, high, kind)
    local entry = roster.lastRolled
    if not entry or entry.endsAt then return end
    local log, record
    if isActive(entry) then
        entry.rollLog = entry.rollLog or {}
        log = entry.rollLog
    elseif entry.record and entry.record.rollLog then
        record = entry.record
        log = record.rollLog
    end
    if not log then return end
    local note = kind and "too late" or (low .. "-" .. high)
    for _, r in ipairs(log) do
        if string.lower(r.name) == string.lower(name) then note = "re-roll" end
    end
    table.insert(log, { name = name, value = value, round = 1, note = note, kind = kind, low = low, high = high })
    if record then publish(record, true) end
    if note == "too late" then
        ui.status(string.format(L["%s rolled too late (%d): right-click the roll to allow it."], name, value))
    end
    ui.refresh()
end

-- roster.late: `name`'s late rolls in a log, which ALLOW counts.
function roster.late(entry, name)
    local found = {}
    for _, r in ipairs(entry.rollLog or {}) do
        if r.kind and r.note == "too late" and string.lower(r.name) == string.lower(name) then table.insert(found, r) end
    end
    return found
end

function roster.counted(entry, name)
    local found = {}
    for _, r in ipairs(entry.rollLog or {}) do
        if r.kind and not r.note and string.lower(r.name) == string.lower(name) then table.insert(found, r) end
    end
    table.sort(found, function(a, b) return (a.round or 1) > (b.round or 1) end)
    return found
end

function roster.rank(entry, round)
    local counts = tallies(isToken(entry.item), entry)
    local rolls = {}
    for _, r in ipairs(entry.rollLog or {}) do
        if r.kind and not r.note and (r.round or 1) == round then
            table.insert(rolls, { name = r.name, value = r.value, kind = r.kind, low = r.low, high = r.high,
                tally = tallyOf(counts, r.name, r.kind) })
        end
    end
    table.sort(rolls, ranksAbove)
    return rolls
end

function roster.decide(entry)
    local round = 0
    for _, r in ipairs(entry.rollLog or {}) do
        if r.kind and not r.note and (r.round or 1) > round then round = r.round or 1 end
    end
    entry.winner, entry.winners, entry.tieBreak, entry.bundleLog = nil, nil, nil, nil
    -- A bundle keeps the copies decided before a tie-break, unless their
    -- player no longer has a counted roll.
    for _, kept in ipairs({ entry.fixed or {}, entry.below or {} }) do
        for i = table.getn(kept), 1, -1 do
            if not roster.counted(entry, kept[i].name)[1] then table.remove(kept, i) end
        end
    end
    entry.rolls = roster.rank(entry, round)
    finishRoll(entry)
end

-- roster.change strikes or recounts a player's logged rolls and announces it.
function roster.change(item, logs, how, points, free)
    local strike = how == "pass" or how == "none"
    if how == "allow" then
        for _, r in ipairs(logs) do r.note = nil end
        announce(string.format(L["[Loot] %s - %s's late roll counts (%d)."], item, logs[1].name, logs[1].value))
        return true
    end
    if free and not strike then
        say(L["a free BoE roll only takes /rnd 100; pass or none only."])
        return false
    end
    local name = logs[1].name
    for _, r in ipairs(logs) do
        if strike then
            r.note = how == "pass" and "passed" or "not counted"
        else
            -- The roll without points; enhanced main spec adds them again.
            local base = r.value - ((r.kind == "ms" and r.low and r.low > 1) and (r.low - 1) or 0)
            r.was = r.was or string.format("%d (%d-%d)", r.value, r.low or 1, r.high or 100)
            local add = how == "enh" and points or 0
            if how == "os" then
                r.kind, r.low, r.high, r.value = "os", 1, 99, base
            else
                r.kind, r.low, r.high, r.value = "ms", 1 + add, 100 + add, base + add
            end
        end
    end
    local r = logs[1]
    if how == "pass" then
        announce(string.format(L["[Loot] %s - %s passes."], item, name))
    elseif how == "none" then
        announce(string.format(L["[Loot] %s - %s's roll does not count."], item, name))
    else
        announce(string.format(L["[Loot] %s - %s's roll counts as %s (%d)."], item, name,
            SPEC_NAMES[r.kind] .. (r.low > 1 and (" " .. r.low .. "-" .. r.high) or ""), r.value))
    end
    return true
end

-- roster.apply: how = "pass", "none" (strike the roll), "ms", "os" or "enh"
-- with `points` (0-50), for `name`'s roll on the selected item, or on the
-- award `record` (its roll log in the awards tab). Without a record, the
-- award shown in the awards tab counts when that tab is open (chat commands).
function roster.apply(name, how, points, record)
    if roster.denied() then return end
    record = record or (editing and ui.tab and ui.tab() == "awards" and editing)
    if record then return roster.applyAward(record, name, how, points) end
    local entry = selectedEntry()
    local logs = entry and (how == "allow" and roster.late or roster.counted)(entry, name or "") or {}
    if not logs[1] then
        say(string.format(how == "allow" and L["%s has no late roll on the selected item."]
            or L["%s has no counted roll on the selected item."], name or "?"))
        return
    end
    if not roster.change(entry.item, logs, how, points, entry.free) then return end
    name = logs[1].name
    local strike = how == "pass" or how == "none"
    if entry.endsAt and not entry.winner then
        -- Still rolling. A tie-break with fewer than two tied players left is decided now.
        local left = 0
        if entry.tieBreak and strike then
            for tied in pairs(entry.tieBreak) do
                if string.lower(tied) == string.lower(name) then entry.tieBreak[tied] = nil end
            end
            for _ in pairs(entry.tieBreak) do left = left + 1 end
        end
        if entry.tieBreak and strike and left < 2 then
            entry.endsAt = nil
            roster.decide(entry)
        else
            entry.rolls = roster.rank(entry, entry.round or 1)
        end
    else
        roster.decide(entry)
    end
    ui.refresh()
end

-- roster.sortLog orders a roll log like sortedRollLog: by round, counted rolls
-- in winning order, then ignored rolls as they came in.
function roster.sortLog(log)
    local order = {}
    for i, r in ipairs(log) do order[r] = i end
    table.sort(log, function(a, b)
        if (a.round or 1) ~= (b.round or 1) then return (a.round or 1) < (b.round or 1) end
        if (a.note == nil) ~= (b.note == nil) then return a.note == nil end
        if a.note == nil and (a.kind ~= b.kind or a.tally ~= b.tally or a.value ~= b.value) then
            return ranksAbove(a, b)
        end
        return order[a] < order[b]
    end)
end

-- roster.applyAward: a pass or recount on a given-out award (rules of
-- 2026-10-17). If someone else now wins, the award goes to them like a manual
-- recipient change; with nobody valid left (or a tie) the master looter decides.
function roster.applyAward(record, name, how, points)
    local logs = (how == "allow" and roster.late or roster.counted)(record, name or "")
    if not logs[1] then
        say(string.format(how == "allow" and L["%s has no late roll on award #%d."]
            or L["%s has no counted roll on award #%d."], name or "?", record.id))
        return
    end
    if record.state ~= "given" and record.state ~= "held" and record.state ~= "manual" then
        say(string.format(L["award #%d is not with a player; change it by hand."], record.id))
        return
    end
    if not roster.change(record.item, logs, how, points, record.spec == "boe") then return end
    -- Rank again as if this award had not happened: its holder's tally without it.
    local round = 0
    for _, r in ipairs(record.rollLog) do
        if r.kind and not r.note and (r.round or 1) > round then round = r.round or 1 end
    end
    local counts = tallies(record.token)
    local holder = lower((record.state == "held" and record.winner) or record.recipient or "")
    local rolls = {}
    for _, r in ipairs(record.rollLog) do
        if r.kind and not r.note then
            r.tally = tallyOf(counts, r.name, r.kind)
            if lower(r.name) == holder and record.spec == r.kind then r.tally = math.max(r.tally - 1, 0) end
            if (r.round or 1) == round then table.insert(rolls, r) end
        end
    end
    table.sort(rolls, ranksAbove)
    roster.sortLog(record.rollLog)
    local best, second = rolls[1], rolls[2]
    if not best then
        ui.status(string.format(L["Award #%d: no valid roll is left; decide who gets it (DE, BANK or another recipient)."], record.id))
    elseif second and second.kind == best.kind and second.tally == best.tally and second.value == best.value then
        ui.status(string.format(L["Award #%d: %s and %s tie; decide who gets it."], record.id, best.name, second.name))
    elseif lower(best.name) ~= lower(record.recipient or "") then
        setRecipient(record.id, best.name, best)
        return
    else
        record.winner, record.spec = best.name, best.kind
        record.roll, record.low, record.high = best.value, best.low, best.high
    end
    publish(record)
    ui.refresh()
end

function roster.askPoints(name, record)
    local entry = record or selectedEntry()
    local r = entry and roster.counted(entry, name or "")[1]
    roster.points = (r and r.kind == "ms" and r.low and r.low > 1) and (r.low - 1) or 0
    StaticPopup_Show("RAIDLEDGER_POINTS", name, nil, { name = name, record = record })
end

StaticPopupDialogs["RAIDLEDGER_POINTS"] = {
    text = L["Points for %s's enhanced roll (1+X to 100+X, X 0-50; 0 = plain main spec):"],
    button1 = OKAY,
    button2 = CANCEL,
    hasEditBox = 1,
    maxLetters = 2,
    OnShow = function(self)
        local box = _G[self:GetName() .. "EditBox"]
        if box then
            box:SetText(tostring(roster.points or 0))
            box:HighlightText()
        end
    end,
    OnAccept = function(self, data)
        local box = _G[self:GetName() .. "EditBox"]
        local points = tonumber(box and box:GetText() or "")
        if points and points >= 0 and points <= 50 and points == math.floor(points) then
            roster.apply(data.name, "enh", points, data.record)
        else
            say(L["usage: /ledger count <name> ms|os|none|allow|enh <0-50>"])
        end
    end,
    EditBoxOnEnterPressed = function(self)
        local dialog = self:GetParent()
        StaticPopupDialogs["RAIDLEDGER_POINTS"].OnAccept(dialog, dialog.data)
        dialog:Hide()
    end,
    EditBoxOnEscapePressed = function(self) self:GetParent():Hide() end,
    timeout = 0,
    whileDead = 1,
    hideOnEscape = 1,
}

-- The window shows whole seconds (math.ceil), so it is redrawn only when one
-- of them changes, not on every 0.25 s tick (a full redraw of a busy loot
-- list each tick ran out of the offline instruction budget, 2026-12-07).
local shownSeconds
local function updateRollTimers()
    local running = false
    local seconds = 0
    for _, entry in ipairs(active) do
        if entry.endsAt and not entry.winner then
            running = true
            local remaining = entry.endsAt - GetTime()
            seconds = seconds + math.ceil(remaining)
            if remaining <= 0 then
                finishRoll(entry)
                ui.refresh()
            else
                -- One message even if a slow frame passed both reminders.
                local left
                while entry.reminders and entry.reminders[1] and remaining <= entry.reminders[1] do
                    left = table.remove(entry.reminders, 1)
                end
                if left then announce(string.format(L["[Loot] %s - %d seconds left."], entry.item, left)) end
            end
        end
    end
    -- Keep the countdown in the window ticking between rolls.
    if not running then
        shownSeconds = nil
    elseif seconds ~= shownSeconds and ui.shown() then
        shownSeconds = seconds
        ui.refresh()
    end
end

-- The disenchanter roll (raid of 2026-10-26): once per raid everyone may roll
-- /rnd 100 to become the raid's disenchanter, who then gets every item marked
-- DE. It runs as a loot-list entry, so it has the usual timer, reminders and
-- tie-breaks, and counts in no tally. Shared as "D;session;name".
function roster.startDisenchanterRoll()
    if roster.denied() then return false end
    -- /rnd results go to the latest roll: never take them from a running one.
    local running = rollingEntry()
    if running and not running.disenchanter then
        say(L["finish the running roll first."])
        return false
    end
    for _, entry in ipairs(active) do
        if entry.disenchanter then
            selected, editing = entry, nil
            if entry.endsAt then
                say(L["a disenchanter roll is already running."])
                ui.refresh()
                return false
            end
            startSelectedRoll()
            return true
        end
    end
    local entry = { item = L["Disenchanter roll"], disenchanter = true, rolls = {} }
    table.insert(active, 1, entry)
    while table.getn(active) > MAX_ACTIVE do table.remove(active) end
    selected, editing = entry, nil
    ui.show("loot")
    startSelectedRoll()
    return true
end

function roster.endDisenchanterRoll(entry, best)
    for index = table.getn(active), 1, -1 do
        if active[index] == entry then table.remove(active, index) end
    end
    if selected == entry then selected = active[1] end   -- back to the loot
    if not best then
        announce(L["[Loot] Nobody rolled to disenchant; DE gives items to the name in the box."])
        ui.refresh()
        return
    end
    ensureDatabase().disenchanter = field(best.name)
    announce(string.format(L["[Loot] %s is the disenchanter for this raid (%d)."], best.name, best.value))
    ui.status(string.format(L["%s disenchants this raid: DE gives items to them."], best.name))
    if groupChannel() then queue(table.concat({ "D", currentSession(), field(best.name) }, ";")) end
    ui.refresh()
end

-- roster.setDisenchanter chooses the raid's disenchanter by hand (FR-RL-011).
function roster.setDisenchanter(name)
    if roster.denied() then return false end
    name = trim(name)
    if name == "" or string.find(name, "[%s;|]") or string.len(name) > 24 then
        say(L["usage: /ledger de <name>"])
        return false
    end
    ensureDatabase().disenchanter = field(name)
    announce(string.format(L["[Loot] %s is the disenchanter for this raid."], name))
    ui.status(string.format(L["%s disenchants this raid: DE gives items to them."], name))
    if groupChannel() then queue(table.concat({ "D", currentSession(), field(name) }, ";")) end
    ui.refresh()
    return true
end

function roster.applyDisenchanter(f, sender)
    if ns.trusts and not ns.trusts(sender) then return end
    if not f[3] or not string.match(f[3], "^[^%s;|]+$") or string.len(f[3]) > 24 then return end
    local raid = acceptSession(f[2], sender)
    if not raid then return end
    raid.disenchanter = f[3]
    ui.refresh()
end

function roster.disenchanter() return ensureDatabase().disenchanter end

-- startLaterRoll rolls an open award (parked, or held without a roll): the
-- item joins the roll list, the roll runs as usual, and its result is written
-- onto the same award.
local function startLaterRoll(record)
    record.nobody = nil
    for _, entry in ipairs(active) do
        if entry.record == record and entry.later then
            selected = entry
            editing = nil
            startSelectedRoll()
            return
        end
    end
    local entry = { item = record.item, npc = record.npc, boss = record.boss, chest = record.chest, rolls = {}, record = record,
        later = true }
    table.insert(active, 1, entry)
    while table.getn(active) > MAX_ACTIVE do table.remove(active) end
    selected = entry
    ui.show("loot")
    startSelectedRoll()
end

-- startLaterBundle rolls matching open tokens together. Their physical copies
-- are already held by raiders, so the winning records change together.
local function startLaterBundle(records)
    if table.getn(records) < 2 then return startLaterRoll(records[1]) end
    for _, record in ipairs(records) do record.nobody = nil end
    local first = records[1]
    local entry = { item = first.item, npc = first.npc, boss = first.boss, chest = first.chest, rolls = {}, records = records,
        later = true, count = table.getn(records) }
    table.insert(active, 1, entry)
    while table.getn(active) > MAX_ACTIVE do table.remove(active) end
    selected = entry
    ui.show("loot")
    startSelectedRoll()
end

-- Rolls on items in the bags (raider feedback 2026-10-18): Alt+click a bag
-- item, or /ledger roll <item link>. The item is in the roller's bags, so it
-- is an award held by them: an open one for that item is rolled, otherwise a
-- new held award is recorded first. The roll then runs like any later roll,
-- and the winner is the recipient at once.
local function mayStartRolls()
    if ns.hasEditors and ns.hasEditors() then return ns.mayEdit() end   -- the editor list decides
    local raid, party = GetNumRaidMembers() or 0, GetNumPartyMembers() or 0
    if raid == 0 and party == 0 then return true end
    local method, partyMaster, raidMaster = GetLootMethod()
    if method == "master" then
        if raid > 0 and raidMaster and isPlayer(UnitName("raid" .. raidMaster)) then return true end
        if raid == 0 and partyMaster == 0 then return true end
    end
    if raid > 0 then return (IsRaidLeader() or IsRaidOfficer()) and true or false end
    return IsPartyLeader("player") and true or false
end

-- bagLink finds an item ID's link in the bags (for /ledger roll <itemID>).
local function bagLink(itemID)
    for bag = 0, NUM_BAG_SLOTS or 4 do
        for slot = 1, GetContainerNumSlots(bag) or 0 do
            local link = GetContainerItemLink(bag, slot)
            if itemIDFromLink(link) == itemID then return link end
        end
    end
end

local function rollBagItem(link)
    link = trim(link)
    if string.match(link, "^%d+$") then
        local found = bagLink(tonumber(link))
        if not found then
            say(string.format(L["item %s is not in your bags."], link))
            return
        end
        link = found
    end
    local itemID = itemIDFromLink(link)
    if not itemID then
        say(L["usage: /ledger roll <item link> (or Alt+click the item in your bags)"])
        return
    end
    if not mayStartRolls() then
        say(ns.hasEditors and ns.hasEditors() and ns.deniedText() or L["only the master looter or the raid lead can start rolls."])
        return
    end
    ui.show("loot")
    for _, entry in ipairs(active) do
        if entry.later and entry.record and entry.record.itemID == itemID and entry.endsAt and not entry.winner then
            selected, editing = entry, nil
            ui.refresh()
            ui.status(string.format(L["%s is already being rolled."], entry.item))
            return
        end
    end
    local record
    for _, r in ipairs(ensureDatabase().history) do
        if r.itemID == itemID and isOpenAward(r) and isPlayer(r.recipient) then
            record = r
            break
        end
    end
    record = record or recordAward({ item = link, rolls = {} }, playerName(), "held", true)
    startLaterRoll(record)
end
ns.rollBagItem = rollBagItem

if ContainerFrameItemButton_OnModifiedClick then
    hooksecurefunc("ContainerFrameItemButton_OnModifiedClick", function(self, button)
        if button ~= "LeftButton" or not IsAltKeyDown() or IsShiftKeyDown() or IsControlKeyDown() then return end
        rollBagItem(GetContainerItemLink(self:GetParent():GetID(), self:GetID()))
    end)
end

-- finishLaterRoll records the winner of a later roll: the winner becomes the
-- recipient at once, and chat tells them who currently holds the item.
finishLaterRoll = function(entry, recipient)
    local record = entry.record
    local holder = record.recipient
    local roll = findRoll(entry, recipient)
    record.rollLog = sortedRollLog(entry)
    record.rolls = table.getn(entry.rolls or {})
    record.roll, record.spec = roll and roll.value, roll and roll.kind
    record.low, record.high = roll and roll.low, roll and roll.high
    record.winner = field(recipient)
    record.confirmed, record.nobody = true, nil
    local how
    record.recipient, record.state = field(recipient), "manual"
    if lower(holder) ~= lower(recipient) then
        record.holder = holder
        how = string.format(L["pick it up from %s"], holder)
    end
    for index = table.getn(active), 1, -1 do
        if active[index] == entry then table.remove(active, index) end
    end
    if selected == entry then selected = nil end
    publish(record, true)
    announceAward({ item = record.item, recipient = record.winner, spec = record.spec }, how)
    if how then ui.status(string.format(L["Award #%d goes to %s (%s)."], record.id, record.winner, how))
    else ui.status(string.format(L["Award #%d recorded for %s."], record.id, record.winner)) end
    ui.refresh()
end

-- Actions on loot and awards. The window passes the name from its box; every
-- action returns true when it did something, so the window can clear the box.

-- handOut gives the selected loot item to `holder` as `state` ("given",
-- "parked", "disenchanted", "bank"): through the master-loot window when the
-- item is still in it (the GiveMasterLoot hook records it), else recorded by hand.
local function handOut(holder, state)
    local entry = selectedEntry()
    if not entry or entry.disenchanter then
        ui.status(L["Select a loot item first."])
        return false
    end
    if entry.later then
        -- An open item: a won roll goes to its winner; anything else changes
        -- its award directly (FR-RL-007).
        if state == "given" and entry.rollLog and entry.rollLog[1] then
            finishLaterRoll(entry, holder)
            return true
        end
        for index = table.getn(active), 1, -1 do
            if active[index] == entry then table.remove(active, index) end
        end
        if selected == entry then selected = nil end
        return roster.handOutRecord(entry.record, state, holder)
    end
    local slot = lootSlotOf(entry)
    if slot then
        local index = candidateIndex(holder)
        if not index then
            ui.status(string.format(L["%s cannot receive this item (not a master-loot candidate)."], holder))
            return false
        end
        if state ~= "given" then parkSlots[slot] = state end
        GiveMasterLoot(slot, index)
        return true
    end
    local record = recordAward(entry, holder, state == "given" and "manual" or state, true)
    announceAward(record)
    if state == "parked" then
        ui.status(string.format(L["Award #%d is open, held by %s until it is rolled."], record.id, holder))
    elseif NO_TALLY[state] then
        ui.status(string.format(L["Award #%d: %s (%s)."], record.id, stateLabels[state], holder))
    else
        ui.status(string.format(L["Award #%d recorded for %s."], record.id, holder))
    end
    ui.suggest(entry)   -- a bundle's next winner
    ui.refresh()
    return true
end

-- roster.handOutRecord hands out an open item without a roll (FR-RL-007):
-- to a player ("given"), for disenchanting or the bank, or parked with
-- another holder. Chat names the raider from whom to pick it up.
function roster.handOutRecord(record, state, name)
    if roster.denied() then return false end
    name = trim(name)
    if state == "disenchanted" and ensureDatabase().disenchanter then name = ensureDatabase().disenchanter end
    if name == "" then
        if state == "given" then
            ui.status(L["Choose or enter a recipient name."])
            return false
        end
        name = record.recipient or playerName()   -- it stays with whoever holds it
    end
    local holder = record.holder or record.recipient
    record.recipient = field(name)
    record.holder = (holder and lower(holder) ~= lower(name)) and field(holder) or nil
    record.state = (state == "given") and "manual" or state
    record.winner, record.roll, record.spec, record.low, record.high = nil, nil, nil, nil, nil
    record.confirmed, record.nobody = true, nil
    publish(record)
    announceAward(record)
    if state == "parked" then
        ui.status(string.format(L["Award #%d is open, held by %s until it is rolled."], record.id, record.recipient))
    elseif NO_TALLY[state] then
        ui.status(string.format(L["Award #%d: %s (%s)."], record.id, stateLabels[state], record.recipient))
    else
        ui.status(string.format(L["Award #%d recorded for %s."], record.id, record.recipient))
    end
    ui.refresh()
    return true
end

-- roster.giveSelected: GIVE + RECORD for the selected loot item.
function roster.giveSelected(name)
    if roster.denied() then return false end
    name = trim(name)
    if not selectedEntry() then
        ui.status(L["Select a loot roll before recording an award."])
        return false
    end
    if name == "" then
        ui.status(L["Choose or enter a recipient name."])
        return false
    end
    return handOut(name, "given")
end

-- roster.parkSelected / roster.giveAwaySelected: PARK, DE and BANK for the
-- selected loot item; without a name the item stays with you.
function roster.parkSelected(name)
    if roster.denied() then return false end
    name = trim(name)
    return handOut(name ~= "" and name or playerName(), "parked")
end

function roster.giveAwaySelected(state, name)
    if roster.denied() then return false end
    name = trim(name)
    -- The raid's disenchanter gets every DE item, whatever the box holds.
    if state == "disenchanted" and ensureDatabase().disenchanter then name = ensureDatabase().disenchanter end
    return handOut(name ~= "" and name or playerName(), state)
end

-- roster.parkRecord marks a recorded award as parked with `name` (else its
-- current holder) until it is rolled; an open award is rolled instead.
function roster.parkRecord(record, name)
    if roster.denied() then return false end
    if isOpenAward(record) then
        startLaterRoll(record)
        return true
    end
    if record.state == "deleted" then
        ui.status(L["Restore the award before parking it."])
        return false
    end
    name = trim(name)
    record.recipient = field(name ~= "" and name or record.holder or record.recipient)
    record.holder = nil
    record.state, record.winner, record.spec, record.roll = "parked", nil, nil, nil
    record.low, record.high, record.confirmed = nil, nil, true
    publish(record)
    announceAward(record)
    ui.status(string.format(L["Award #%d is open, held by %s until it is rolled."], record.id, record.recipient))
    ui.refresh()
    return true
end

-- roster.addOpenItem adds raid loot RaidLedger never saw on a corpse (for
-- example tokens that reached a raider without a master-loot window) as an
-- open item held by `holder`, one copy per call (FR-RL-033). The text must be
-- a real item link; the stored link is the client's own when it knows the item.
function roster.addOpenItem(text, holder)
    if roster.denied() then return false end
    text = trim(text or "")
    local link = string.match(text, "^|c%x%x%x%x%x%x%x%x|Hitem:[%d:%-]+|h%[[^%]|]+%]|h|r$")
    local itemID = link and itemIDFromLink(link)
    if not itemID then
        ui.status(L["Shift-click an item into the item box first."])
        return false
    end
    link = select(2, GetItemInfo(itemID)) or link
    holder = trim(holder or "")
    if holder == "" then holder = playerName() end
    if not isPlayer(holder) and not inGroup(holder) then
        ui.status(string.format(L["%s is not in the raid."], field(holder)))
        return false
    end
    -- Keep the roster's spelling of a typed name ("bob" is Bob).
    for _, member in ipairs(roster.members()) do
        if lower(member.name) == lower(holder) then holder = member.name end
    end
    local record = recordAward({ item = link, rolls = {} }, holder, "parked", true)
    ui.status(string.format(L["Award #%d is open, held by %s until it is rolled."], record.id, record.recipient))
    ui.refresh()
    return true
end

-- roster.giveAwayRecord marks a recorded award for disenchanting or the bank.
function roster.giveAwayRecord(record, state, name)
    if roster.denied() then return false end
    name = trim(name)
    record.recipient = field(name ~= "" and name or record.recipient)
    record.state, record.winner, record.confirmed = state, nil, true
    record.roll, record.spec, record.low, record.high = nil, nil, nil, nil
    publish(record)
    announceAward(record)
    ui.status(string.format(L["Award #%d: %s (%s)."], record.id, stateLabels[state], record.recipient))
    ui.refresh()
    return true
end

-- roster.changeRecipient gives a recorded (or removed) award to `name`.
function roster.changeRecipient(record, name)
    name = trim(name)
    if name == "" then
        ui.status(L["Enter the new recipient's name."])
        return false
    end
    return setRecipient(record.id, name, nil, saved.raidOf(record)) and true or false
end

-- roster.setSpec moves an award to the main- or off-spec tally, or out of it.
function roster.setSpec(record, spec)
    if roster.denied() then return false end
    record.spec = (spec == "ms" or spec == "os") and spec or nil
    publish(record)
    ui.status(string.format(L["award #%d counts for %s."], record.id, record.spec and SPEC_NAMES[record.spec] or L["no tally"]))
    ui.refresh()
    return true
end

Ledger:RegisterEvent("PLAYER_LOGIN")
Ledger:RegisterEvent("LOOT_OPENED")
Ledger:RegisterEvent("LOOT_CLOSED")
Ledger:RegisterEvent("CHAT_MSG_SYSTEM")
Ledger:RegisterEvent("CHAT_MSG_LOOT")
Ledger:RegisterEvent("RAID_ROSTER_UPDATE")
Ledger:RegisterEvent("PARTY_MEMBERS_CHANGED")
Ledger:RegisterEvent("COMBAT_LOG_EVENT_UNFILTERED")
Ledger:RegisterEvent("CHAT_MSG_ADDON")
Ledger:SetScript("OnEvent", function(self, event, ...)
    if event == "COMBAT_LOG_EVENT_UNFILTERED" then
        local _, subEvent, _, _, _, destGUID, destName = ...
        if subEvent == "UNIT_DIED" then
            local npc = npcFromGUID(destGUID)
            if npc then lastKill = { guid = destGUID, npc = npc, name = destName } end
        end
    elseif event == "PLAYER_LOGIN" then
        ensureDatabase()
        syncAt = GetTime() + 8
        ui.refresh()
    elseif event == "LOOT_OPENED" then
        captureMasterLoot()
        if ns.rules then ns.rules.onLootOpened() end   -- FR-RL-038
        ui.refresh()
        ui.showMasterLoot()
    elseif event == "LOOT_CLOSED" then
        lootSlots, handedSlots, pendingHandouts = {}, {}, {}
        windowKey, windowNpc = nil, nil
        if ns.rules then ns.rules.onLootClosed() end
        ui.hideMasterLoot()
        ui.refresh()
    elseif event == "CHAT_MSG_SYSTEM" then
        recordRoll(...)
    elseif event == "CHAT_MSG_LOOT" then
        onLootMessage(...)
    elseif event == "CHAT_MSG_ADDON" then
        onAddonMessage(...)
    else
        -- New raiders bring their wishlists; ask once the group has settled.
        local size = math.max(GetNumRaidMembers() or 0, GetNumPartyMembers() or 0)
        if size > groupSize and not syncAt then wishAskAt = GetTime() + 5 end
        groupSize = size
        ui.refresh()
    end
end)
-- Timers run on a separate, always-shown frame: WoW only fires OnUpdate for
-- visible frames, so hiding the ledger must not freeze a running roll.
local ticker = CreateFrame("Frame")
local tickElapsed = 0
ticker:SetScript("OnUpdate", function(_, elapsed)
    tickElapsed = tickElapsed + elapsed
    if tickElapsed >= 0.25 then
        tickElapsed = 0
        if LootFrame and LootFrame:IsShown() and captureMasterLoot() then
            ui.refresh()
            ui.refreshMasterLoot()
        end
        -- Rules and the collector act once the candidates have arrived (FR-RL-038/048).
        if LootFrame and LootFrame:IsShown() and ns.rules then ns.rules.onLootOpened() end
        updateRollTimers()
        shareOpenItems()
        -- Shared ledger: at most four addon messages per second.
        if outbox[1] then
            local channel = groupChannel()
            if channel then SendAddonMessage(SYNC_PREFIX, table.remove(outbox, 1), channel) else outbox = {} end
        end
        if syncAt and GetTime() >= syncAt then
            syncAt = nil
            if groupChannel() then
                requestSync()
                requestWishlists()
            end
        end
        if wishAskAt and GetTime() >= wishAskAt then
            wishAskAt = nil
            if groupChannel() then requestWishlists() end
        end
    end
end)

-- roster.clearActive discards unfinished loot work, including open awards.
function roster.clearActive()
    for i = table.getn(active), 1, -1 do table.remove(active, i) end
    local history = ensureDatabase().history
    for i = table.getn(history), 1, -1 do
        if isOpenAward(history[i]) then table.remove(history, i) end
    end
    selected = nil
    drops, lootSlots, pendingHandouts = {}, {}, {}
    ui.refresh()
end

-- roster.setTimers sets the roll and tie-break lengths for new rolls (nil keeps
-- one, "reset" both); false when a length is outside its limits.
function roster.setTimers(roll, tie)
    local db = ensureDatabase()
    if roll == "reset" then
        db.rollSeconds, db.tieSeconds = nil, nil
        return true
    end
    if (roll and (roll ~= math.floor(roll) or roll < ROLL_LIMITS[1] or roll > ROLL_LIMITS[2]))
        or (tie and (tie ~= math.floor(tie) or tie < TIE_LIMITS[1] or tie > TIE_LIMITS[2])) then
        return false
    end
    if roll then db.rollSeconds = roll ~= ROLL_SECONDS and roll or nil end
    if tie then db.tieSeconds = tie ~= TIE_SECONDS and tie or nil end
    return true
end

-- Shared helpers for the window (UI.lua and the tabs), Raid.lua and Access.lua.
ns.ensureDatabase, ns.say, ns.field, ns.trim, ns.lower = ensureDatabase, say, field, trim, lower
ns.playerName, ns.isPlayer, ns.patternFromFormat = playerName, isPlayer, patternFromFormat
ns.setStatus = function(text) ui.status(text) end
ns.raidID = function() return ensureDatabase().raidID end
ns.setRaidID = setRaidID
ns.historyCount = function() return table.getn(ensureDatabase().history) end
ns.queue, ns.groupChannel, ns.members = queue, groupChannel, roster.members
ns.commands = {}   -- chat commands of the other files: /ledger <name> ...
ns.help = {}

-- Item rules (FR-RL-038, Rules.lua) read the open loot window's slots.
ns.ruleHooks = {
    slots = function() return lootSlots end,
    announce = function(text) announce(text) end,   -- the group's chat (FR-RL-065)
    candidateIndex = candidateIndex,
    pending = function(slot) return pendingHandouts[slot] or handedSlots[slot] end,
    -- The collector (FR-RL-065): the next hand-out of `slot` is parked, an open item.
    park = function(slot) parkSlots[slot] = "parked" end,
    -- The server sends the master-loot candidates after LOOT_OPENED (live, 2026-12-02).
    hasCandidates = function()
        for i = 1, 40 do
            if GetMasterLootCandidate(i) then return true end
        end
        return false
    end,
    -- One hand-out at a time: busy while one waits for its answer (FR-RL-065).
    busy = function(seconds)
        for _, pending in pairs(pendingHandouts) do
            if GetTime() - (pending.at or 0) < seconds then return true end
        end
        return false
    end,
    drop = function(slot) pendingHandouts[slot] = nil end,   -- an unanswered hand-out, tried again
    isMasterLooter = function()
        local method, partyLooter = GetLootMethod()
        return method == "master" and partyLooter == 0
    end,
}

-- Test mode (FR-RL-041, TestMode.lua): the current raid's data is put aside
-- while it runs and comes back unchanged; test awards count on from the real
-- award numbers, which come back afterwards too.
local TEST_KEYS = { "history", "nextID", "session", "startedAt", "tallyAdjust", "disenchanter", "modules" }
ns.testHooks = {
    applyRoll = function(name, value, lo, hi) roster.applyRoll(name, value, lo, hi) end,
    rolling = function() return rollingEntry() end,
    swap = function(on)
        local db = ensureDatabase()
        for i = table.getn(active), 1, -1 do table.remove(active, i) end
        selected, editing, saved.shown = nil, nil, nil
        drops, lootSlots, pendingHandouts = {}, {}, {}
        roster.lastRolled = nil   -- a late /rnd must never reach a test item, nor a test /rnd a real one (FR-RL-034)
        if on then
            roster.testBackup = {}
            for _, key in ipairs(TEST_KEYS) do roster.testBackup[key] = db[key] end
            db.history, db.session, db.startedAt, db.tallyAdjust, db.disenchanter = {}, nil, nil, {}, nil
            db.modules = {}   -- the modules' data too (FR-RL-060)
        elseif roster.testBackup then
            for _, key in ipairs(TEST_KEYS) do db[key] = roster.testBackup[key] end
            roster.testBackup = nil
        end
        ui.refresh()
    end,
    addItem = function(link)
        local entry = { item = link, rolls = {}, test = true }
        table.insert(active, entry)
        if not selectedEntry() then selected = entry end
        ui.refresh()
        return entry
    end,
}

-- ns.core: what the window reads and does. State stays here; the window only
-- draws it and passes names typed or clicked.
ns.core = {
    roster = roster, L = L, SPEC_NAMES = SPEC_NAMES, stateLabels = stateLabels, NO_TALLY = NO_TALLY,
    ROLL_LIMITS = ROLL_LIMITS, TIE_LIMITS = TIE_LIMITS, MAX_ACTIVE = MAX_ACTIVE, EXPORT_FORMAT = EXPORT_FORMAT,
    active = function() return active end,
    history = function() return ensureDatabase().history end,
    selectedEntry = selectedEntry,
    editing = function() return editing end,
    select = function(entry) selected = entry end,
    edit = function(record) editing = record end,
    openRecords = openRecords, lootSlotOf = lootSlotOf, activeRollCount = activeRollCount,
    isMasterLooter = function()
        local method, partyLooter = GetLootMethod()
        return method == "master" and partyLooter == 0
    end,
    sortedRollLog = sortedRollLog, tallies = tallies, tallyOf = tallyOf, isToken = isToken,
    rollLabel = rollLabel, itemCount = itemCount, ranksAbove = ranksAbove, winningRoll = winningRoll,
    wishersOf = wishersOf, wishOf = wishOf, knowsWishlists = knowsWishlists, summaryLine = summaryLine,
    isOpenAward = isOpenAward, itemIDFromLink = itemIDFromLink, findRecord = findRecord, isActive = isActive,
    rollSeconds = rollSeconds, tieSeconds = tieSeconds,
    startRoll = function(free) if free then startFreeRoll() else startSelectedRoll() end end,
    startLaterRoll = function(record) if not roster.denied() then startLaterRoll(record) end end,
    startLaterBundle = function(records) if not roster.denied() then startLaterBundle(records) end end,
    isBindOnEquip = isBindOnEquip,
    deleteRecord = deleteRecord,
    newRaid = function() startNewRaid() end,
    -- Raid history (HistoryTab.lua); the awards tab shows `shownRaid`.
    raids = function() return ensureDatabase().raids end,
    current = function() return ensureDatabase() end,
    shownRaid = function()
        local raid = saved.shown
        if raid then
            for _, other in ipairs(ensureDatabase().raids) do
                if other == raid then return raid end
            end
            saved.shown = nil
        end
        return ensureDatabase()
    end,
    showRaid = function(raid) saved.shown = raid editing = nil end,
    raidLabel = saved.label, keepRaids = saved.keep, setKeepRaids = saved.setKeep,
    askReopen = function(raid)
        if roster.denied() then return end
        if ns.testMode then return say(L["not in test mode: end it first (/ledger test off)."]) end
        StaticPopup_Show("RAIDLEDGER_REOPEN_RAID", saved.label(raid), nil, raid)
    end,
    askDelete = function(raid)
        if ns.testMode then return say(L["not in test mode: end it first (/ledger test off)."]) end
        StaticPopup_Show("RAIDLEDGER_DELETE_RAID", saved.label(raid), nil, raid)
    end,
    -- shareRaid sends a saved raid's awards and logs, marked "2" (FR-RL-030).
    shareRaid = function(raid)
        if not groupChannel() then
            say(L["not in a group: nothing to share."])
            return 0
        end
        local count = 0
        for i = table.getn(raid.history), 1, -1 do
            local record = raid.history[i]
            record.origin = record.origin or playerName()
            queue(encodeRecord(record, raid.session, "2"))
            for _, message in ipairs(encodeLog(record, raid.session)) do queue(message) end
            count = count + 1
        end
        say(string.format(L["sharing the raid of %s: %d awards, about %d seconds."], saved.label(raid), count,
            math.ceil(table.getn(outbox) / 4)))
        return count
    end,
    -- Shared awards of items this client had not cached yet (item 50667 in the
    -- raid of 2026-10-19) get their link once the item is known.
    refreshLinks = function()
        for _, record in ipairs(ensureDatabase().history) do
            if string.sub(record.item or "", 1, 5) == "item:" then
                record.item = select(2, GetItemInfo(record.itemID or 0)) or record.item
            end
        end
    end,
    sync = function()
        if not groupChannel() then
            say(L["not in a group: nothing to sync."])
            return
        end
        roster.syncAskedAt, roster.offeredRaids = GetTime(), {}
        requestSync()
        say(L["asked the group's ledgers for this raid's awards."])
    end,
    export = function(raid)
        if ns.testMode then return nil end   -- FR-RL-041: test awards never reach the website
        local db = ensureDatabase()
        raid = raid or db
        if not raid.raidID then return nil end
        return buildExport(raid.raidID, raid == db and playerName() or raid.recorder or playerName(), raid.startedAt,
            time(), raid.history)
    end,
}

local HELP = {
    L["/ledger - show or hide the ledger"],
    L["/ledger start - start a %d s /rnd roll for the selected item"],
    L["/ledger timer [seconds] [tie-break seconds] - roll lengths for new rolls; /ledger timer reset"],
    L["/ledger free - post the selected item again: free BoE roll for any character (/rnd 100)"],
    L["/ledger roll <item link or ID> - roll an item from your bags (or Alt+click it in your bags)"],
    L["/ledger set <#> [name] - change the recipient of award #, or to your target"],
    L["/ledger del <#> - remove award # (exported as deleted)"],
    L["/ledger spec <#> ms|os|none - set which tally award # counts for"],
    L["/ledger pass <name> - the player passes: the next-best roll wins"],
    L["/ledger count <name> ms|os|none|allow|enh <0-50> - change how a roll on the selected item counts (allow: a late roll)"],
    L["/ledger tally - items per player this raid (main spec / off spec)"],
    L["/ledger deroll - roll the raid's disenchanter (/rnd 100); DE then gives items to them"],
    L["/ledger de <name> - make <name> the raid's disenchanter without a roll"],
    L["/ledger raid <id> - set the website raid ID"],
    L["/ledger export - show the website export"],
    L["/ledger sync - ask the group's other ledgers for this raid's awards"],
    L["/ledger newraid (or CLEAR) - start the next raid, the last one is kept under HISTORY; add confirm to skip the question"],
    L["/ledger keep <number> - how many finished raids HISTORY keeps"],
    L["/ledger clear - drop all active rolls;  /ledger reset - the window back to the middle, normal size and scale"],
}

SLASH_RAIDLEDGER1 = "/ledger"
SLASH_RAIDLEDGER2 = "/raidledger"
SlashCmdList["RAIDLEDGER"] = function(message)
    local command, rest = trim(message):match("^(%S*)%s*(.-)$")
    command = string.lower(command or "")
    if command == "reset" then
        ui.resetPosition()
    elseif command == "clear" then
        roster.clearActive()
    elseif command == "start" then
        startSelectedRoll()
    elseif command == "roll" then
        rollBagItem(rest)
    elseif command == "free" then
        startFreeRoll()
    elseif command == "deroll" then
        roster.startDisenchanterRoll()
    elseif command == "de" then
        roster.setDisenchanter(rest)
    elseif command == "pass" then
        local name = rest:match("^(%S+)$")
        if name then roster.apply(name, "pass") else say(L["usage: /ledger pass <name>"]) end
    elseif command == "count" then
        local name, how, points = rest:match("^(%S+)%s+(%a+)%s*(%d*)$")
        how, points = how and string.lower(how), tonumber(points)
        if name and (how == "ms" or how == "os" or how == "none" or how == "allow") and not points then
            roster.apply(name, how)
        elseif name and how == "enh" and points and points <= 50 then
            roster.apply(name, "enh", points)
        else
            say(L["usage: /ledger count <name> ms|os|none|allow|enh <0-50>"])
        end
    elseif command == "timer" then
        -- /ledger timer [roll] [tie], /ledger timer tie <s>, /ledger timer reset.
        -- Applies to rolls started afterwards; a running roll keeps its time.
        local db = ensureDatabase()
        local args = {}
        for word in string.gmatch(string.lower(rest), "%S+") do table.insert(args, word) end
        local roll, tie
        if args[1] == "reset" and not args[2] then
            db.rollSeconds, db.tieSeconds = nil, nil
        elseif args[1] == "tie" and args[2] and not args[3] then
            tie = tonumber(args[2])
            if not tie then args.bad = true end
        elseif args[1] then
            roll, tie = tonumber(args[1]), args[2] and tonumber(args[2])
            if not roll or (args[2] and not tie) or args[3] then args.bad = true end
        end
        if args.bad or (roll and (roll ~= math.floor(roll) or roll < ROLL_LIMITS[1] or roll > ROLL_LIMITS[2]))
            or (tie and (tie ~= math.floor(tie) or tie < TIE_LIMITS[1] or tie > TIE_LIMITS[2])) then
            say(string.format(L["usage: /ledger timer [seconds] [tie-break seconds] (roll %d-%d, tie-break %d-%d), or /ledger timer reset"],
                ROLL_LIMITS[1], ROLL_LIMITS[2], TIE_LIMITS[1], TIE_LIMITS[2]))
        else
            if roll then db.rollSeconds = roll ~= ROLL_SECONDS and roll or nil end
            if tie then db.tieSeconds = tie ~= TIE_SECONDS and tie or nil end
            say(string.format(L["roll timer: %d seconds, tie-break: %d seconds."], rollSeconds(), tieSeconds()))
        end
    elseif command == "set" then
        local id, name = rest:match("^#?(%d+)%s*(.-)$")
        if id then setRecipient(tonumber(id), name) else say(L["usage: /ledger set <#> [name]"]) end
    elseif command == "del" then
        local id = rest:match("^#?(%d+)$")
        if id then deleteRecord(tonumber(id)) else say(L["usage: /ledger del <#>"]) end
    elseif command == "spec" then
        if roster.denied() then return end
        local id, spec = rest:match("^#?(%d+)%s+(%a+)$")
        spec = spec and string.lower(spec)
        local record = id and findRecord(tonumber(id))
        if not record or (spec ~= "ms" and spec ~= "os" and spec ~= "none") then
            say(L["usage: /ledger spec <#> ms|os|none"])
        else
            record.spec = spec ~= "none" and spec or nil
            publish(record)
            say(string.format(L["award #%d counts for %s."], record.id, record.spec and SPEC_NAMES[record.spec] or L["no tally"]))
            ui.refresh()
        end
    elseif command == "sync" then
        ns.core.sync()
    elseif command == "tally" then
        -- Two separate lists: items, then tokens.
        for _, tokens in ipairs({ false, true }) do
            local names, counts = {}, tallies(tokens)
            local known = {}
            for _, record in ipairs(ensureDatabase().history) do
                table.insert(known, (record.state == "held" and record.winner) or record.recipient)
            end
            for _, fix in pairs(roster.adjustments()) do table.insert(known, fix.name) end   -- corrected only
            for _, name in ipairs(known) do
                if counts[lower(name)] and not names[lower(name)] then
                    names[lower(name)] = true
                    table.insert(names, name)
                end
            end
            table.sort(names, function(a, b) return lower(a) < lower(b) end)
            if tokens and table.getn(names) > 0 then say(L["tokens this raid:"]) end
            if not tokens and table.getn(names) == 0 then say(L["no items counted this raid yet."]) end
            for _, name in ipairs(names) do
                say(string.format(L["%s: %d main spec, %d off spec%s"], name, tallyOf(counts, name, "ms"),
                    tallyOf(counts, name, "os"), tokens and L[" (tokens)"] or ""))
            end
        end
    elseif command == "raid" then
        local id = rest:match("^(%d+)$")
        if id then
            setRaidID(id)
            say(string.format(L["raid ID %s."], id))
        else
            say(L["usage: /ledger raid <id>"])
        end
    elseif command == "export" then
        ui.show("export")
    elseif command == "keep" then
        if saved.setKeep(rest) then say(string.format(L["HISTORY keeps the last %d raids."], saved.keep()))
        else say(L["usage: /ledger keep <number> (at least 1)"]) end
    elseif command == "newraid" then
        if string.lower(rest) == "confirm" then startNewRaid() else StaticPopup_Show("RAIDLEDGER_NEW_RAID") end
    elseif command == "" or command == "toggle" then
        ui.toggle()
    elseif ns.commands[command] then
        ns.commands[command](rest)
    else
        for _, line in ipairs(HELP) do say(string.format(line, rollSeconds())) end
        for _, line in ipairs(ns.help) do say(line) end
    end
end

