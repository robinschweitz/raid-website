-- HANDEL tab and trade log (FR-RL-032, raid feedback 2026-11-17): each
-- RaidLedger writes down the trades of raid loot it makes - who gave which
-- item to whom, and when - and shares them with everyone in the raid who runs
-- RaidLedger, so the raid lead also sees what a mate traded. The log only
-- records: it never changes an award, a tally or an open item (FR-RL-003).
-- Only items in the current raid's ledger count, and only trades with a
-- raid member. The client shows only the player's own side of a trade, so a
-- ledger logs the items it gives; the partner's ledger logs the other side.
--
-- Shared as "X;session;receiver;itemID;at". The giver is the message's
-- sender (never a payload field), so nobody can log a trade for someone else.
local _, ns = ...
local L = ns.L
local core, ui = ns.core, ns.ui
local MAX_TRADES = 200
local TRADE_GRACE = 5   -- seconds a closed trade window may still report "Trade complete."

local trade               -- { partner, items, accepted, closedAt } of the open or just closed trade
local tradeOffset = 0
local contentHeight = ns.CONTENT_HEIGHT

local function db() return ns.ensureDatabase() end
local function lower(name) return ns.lower(name or "") end

local function trades()
    local d = db()
    d.trades = d.trades or {}
    return d.trades
end

local function inRaid(name)
    for _, member in ipairs(ns.members()) do
        if lower(member.name) == lower(name) then return member.name end
    end
end

-- isRaidLoot: the item is in the current raid's ledger (an award, an open or
-- a parked item) or in the loot list.
local function isRaidLoot(itemID)
    for _, record in ipairs(core.history()) do
        if record.itemID == itemID and record.state ~= "deleted" then return true end
    end
    for _, entry in ipairs(core.active()) do
        if core.itemIDFromLink(entry.item) == itemID then return true end
    end
    return false
end

local function itemLink(itemID)
    return (select(2, GetItemInfo(itemID))) or ("item:" .. itemID)
end

-- addTrade stores one entry unless the same one is already there.
local function addTrade(giver, receiver, itemID, at)
    local list = trades()
    for _, t in ipairs(list) do
        if lower(t.giver) == lower(giver) and lower(t.receiver) == lower(receiver) and t.itemID == itemID and t.at == at then
            return false
        end
    end
    local position = table.getn(list) + 1
    for i, t in ipairs(list) do
        if (t.at or 0) < at then position = i break end
    end
    table.insert(list, position, { giver = giver, receiver = receiver, itemID = itemID, item = itemLink(itemID), at = at })
    while table.getn(list) > MAX_TRADES do table.remove(list) end
    return true
end

local function tradeItems()
    local items = {}
    for slot = 1, 6 do
        local itemID = core.itemIDFromLink(GetTradePlayerItemLink(slot))
        if itemID then table.insert(items, itemID) end
    end
    return items
end

local function snapshot()
    if not trade or trade.closedAt then return end
    trade.partner = trade.partner or UnitName("NPC")
    trade.items = tradeItems()
end

-- The items offered when the player accepts are what the trade hands over:
-- any later change unaccepts it, and on completion the slots empty.
hooksecurefunc("AcceptTrade", function()
    if not trade or trade.closedAt then return end
    trade.partner = trade.partner or UnitName("NPC")
    trade.accepted = tradeItems()
end)

local function onTradeComplete()
    local done = trade
    trade = nil
    if not done or not done.partner or (done.closedAt and GetTime() - done.closedAt > TRADE_GRACE) then return end
    local receiver = inRaid(done.partner)
    if not receiver then return end
    local giver = ns.playerName()
    local session = db().session
    local logged = 0
    for _, itemID in ipairs(done.accepted or done.items or {}) do
        if isRaidLoot(itemID) then
            local at = time()
            if addTrade(giver, receiver, itemID, at) then
                logged = logged + 1
                if session then ns.queue(table.concat({ "X", session, ns.field(receiver), itemID, at }, ";")) end
            end
        end
    end
    if logged > 0 then ui.refresh() end
end

-- applyTrade takes a mate's trade: "X;session;receiver;itemID;at" from
-- `sender`, who is the giver. Only for the current raid; malformed lines drop.
local function applyTrade(f, sender)
    local session = db().session
    if not session or f[2] ~= session or table.getn(f) ~= 5 then return end
    local receiver = f[3] or ""
    -- A character name: letters only (UTF-8 bytes for umlauts), 2-24 bytes.
    if string.find(receiver, "[^A-Za-z\128-\255]") or string.len(receiver) < 2 or string.len(receiver) > 24 then return end
    local itemID, at = tonumber(f[4]), tonumber(f[5])
    if not itemID or itemID < 1 or itemID > 999999 or itemID ~= math.floor(itemID) then return end
    if not at or at < 0 or at ~= math.floor(at) then return end
    if addTrade(sender, receiver, itemID, at) then ui.refresh() end
end

---------------------------------------------------------------------------
-- Trade the winner (FR-RL-066, raid feedback 2026-12-04, taken over from
-- AutoInvite): HANDELN on an award the player holds for its winner opens a
-- trade with the winner, and every trade window with a raider puts all items
-- the player holds for that raider into the window (at most 6). It only fills
-- the window: the player still accepts, and no award changes (FR-RL-003).
---------------------------------------------------------------------------
local TRADE_SLOTS = 6

-- ns.heldFor: the awards of the current raid that the player holds for `name`
-- and has not traded to them yet (by the trade log), oldest first.
function ns.heldFor(name)
    local me, list = lower(ns.playerName()), {}
    if not name or lower(name) == me then return list end
    local traded = {}
    for _, t in ipairs(trades()) do
        if lower(t.giver) == me and lower(t.receiver) == lower(name) then
            traded[t.itemID] = (traded[t.itemID] or 0) + 1
        end
    end
    local history = core.history()
    for i = table.getn(history), 1, -1 do
        local record = history[i]
        if record.itemID and record.state ~= "deleted" and not core.isOpenAward(record)
            and lower(record.holder) == me and lower(record.recipient) == lower(name) then
            if (traded[record.itemID] or 0) > 0 then
                traded[record.itemID] = traded[record.itemID] - 1
            else
                table.insert(list, record)
            end
        end
    end
    -- core.history() is newest first, so the loop above lists the oldest first.
    return list
end

local function unitOf(name)
    if lower(UnitName("target")) == lower(name) then return "target" end
    local prefix, count = "raid", GetNumRaidMembers() or 0
    if count == 0 then prefix, count = "party", GetNumPartyMembers() or 0 end
    for i = 1, count do
        if lower(UnitName(prefix .. i)) == lower(name) then return prefix .. i end
    end
end

-- ns.tradeWith opens a trade with `name`; TRADE_SHOW then fills the window.
function ns.tradeWith(name)
    name = ns.trim(name or "")
    if name == "" then return end
    if ns.isPlayer(name) then
        ui.status(L["You hold this item yourself: nothing to trade."])
        return
    end
    if table.getn(ns.heldFor(name)) == 0 then
        ui.status(string.format(L["You hold no won items for %s."], name))
        return
    end
    local unit = unitOf(name)
    if not unit then
        ui.status(string.format(L["%s is not in your group."], name))
        return
    end
    if CheckInteractDistance(unit, 2) ~= 1 then
        ui.status(string.format(L["%s is too far away to trade."], name))
        return
    end
    InitiateTrade(unit)
end

-- fillTrade puts the items the player holds for the trade partner into the
-- window, each from its own bag slot.
-- fillTrade puts the won copies into the trade window (FR-RL-066; 2026-12-07):
-- per award link the owed count, bag items with that exact link before ones that
-- only share the item ID, and from a stack only what is owed (SplitContainerItem),
-- never the player's whole stack. Two copies with one link cannot be told apart
-- in a 3.3.5a client, so the "won copy" is a copy with the won link.
local function fillTrade()
    local partner = UnitName("NPC")
    if not partner or not inRaid(partner) then return end
    local held = ns.heldFor(partner)
    if table.getn(held) == 0 then return end
    local wants, order = {}, {}            -- link -> { link, id, count }, oldest award first
    for _, record in ipairs(held) do
        local link = record.item
        if not wants[link] then
            wants[link] = { link = link, id = record.itemID, count = 0 }
            table.insert(order, wants[link])
        end
        wants[link].count = wants[link].count + 1
    end
    local taken, placed, missing = {}, 0, 0   -- taken: bag*100+slot -> copies already used
    local function stackOf(bag, slot)
        local _, count = GetContainerItemInfo(bag, slot)
        return count or 1
    end
    -- find: a bag slot with copies left, the exact link first, else the item ID.
    local function find(want, exact)
        for bag = 0, 4 do
            for slot = 1, GetContainerNumSlots(bag) or 0 do
                local key, link = bag * 100 + slot, GetContainerItemLink(bag, slot)
                local left = link and (stackOf(bag, slot) - (taken[key] or 0)) or 0
                if left > 0 and (exact and link == want.link
                    or not exact and core.itemIDFromLink(link) == want.id) then
                    return bag, slot, key, left
                end
            end
        end
    end
    for _, want in ipairs(order) do
        while want.count > 0 and placed < TRADE_SLOTS do
            local bag, slot, key, left = find(want, true)
            if not bag then bag, slot, key, left = find(want, false) end
            if not bag then break end
            local take = math.min(left, want.count)
            ClearCursor()
            if take < stackOf(bag, slot) then
                SplitContainerItem(bag, slot, take)
            else
                PickupContainerItem(bag, slot)
            end
            placed = placed + 1
            ClickTradeButton(placed)
            taken[key] = (taken[key] or 0) + take
            want.count = want.count - take
        end
        missing = missing + want.count
    end
    ClearCursor()
    if placed > 0 then
        ui.status(string.format(L["%d won items for %s are in the trade window: check them and accept."], table.getn(held) - missing, partner))
    end
    if missing > 0 then
        if placed >= TRADE_SLOTS then
            ns.say(string.format(L["%s won more than 6 items from you: trade again for the rest."], partner))
        else
            ns.say(string.format(L["%d items for %s are not in your bags: put them in by hand."], missing, partner))
        end
    end
end

ns.commands.trade = function(rest)
    rest = ns.trim(rest or "")
    ns.tradeWith(rest ~= "" and rest or UnitName("target"))
end
table.insert(ns.help, L["/ledger trade [name] - trade a winner the items you hold for them"])

local events = CreateFrame("Frame")
for _, event in ipairs({ "TRADE_SHOW", "TRADE_PLAYER_ITEM_CHANGED", "TRADE_ACCEPT_UPDATE", "TRADE_CLOSED", "UI_INFO_MESSAGE" }) do
    events:RegisterEvent(event)
end
events:SetScript("OnEvent", function(_, event, message)
    if event == "TRADE_SHOW" then
        trade = { partner = UnitName("NPC"), items = {} }
        fillTrade()
    elseif event == "TRADE_PLAYER_ITEM_CHANGED" or event == "TRADE_ACCEPT_UPDATE" then
        snapshot()
    elseif event == "TRADE_CLOSED" then
        if trade and not trade.closedAt then trade.closedAt = GetTime() end
    elseif message == ERR_TRADE_COMPLETE then
        onTradeComplete()
    elseif message == ERR_TRADE_CANCELLED then
        trade = nil
    end
end)

-- ns.deliveries (FR-RL-072): for each award of `raid` whether its recipient
-- has the item ("has") or another player still holds it for them ("waiting").
-- No holder means the recipient has it; otherwise a logged trade of that item
-- from the holder to the recipient answers one award, oldest award first.
-- Open items, disenchanted, guild-bank and removed awards are left out.
local DELIVERED = { given = true, manual = true, held = true }
function ns.deliveries(raid)
    local traded, result = {}, {}
    for _, t in ipairs(raid.trades or {}) do
        local key = lower(t.giver) .. ";" .. lower(t.receiver) .. ";" .. tostring(t.itemID)
        traded[key] = (traded[key] or 0) + 1
    end
    local history = raid.history or {}
    for i = table.getn(history), 1, -1 do   -- newest first, so this goes oldest first
        local record = history[i]
        if DELIVERED[record.state] and not core.isOpenAward(record) and record.recipient then
            local holder = record.holder
            if not holder or holder == "" or lower(holder) == lower(record.recipient) then
                result[record] = "has"
            else
                local key = lower(holder) .. ";" .. lower(record.recipient) .. ";" .. tostring(record.itemID)
                if (traded[key] or 0) > 0 then
                    traded[key] = traded[key] - 1
                    result[record] = "has"
                else
                    result[record] = "waiting"
                end
            end
        end
    end
    return result
end

---------------------------------------------------------------------------
-- HANDEL tab: the raid's trades, newest first
---------------------------------------------------------------------------
local panel = CreateFrame("Frame", "RaidLedgerTradesTab")
local list = ns.pane(panel, 0, 0, nil, nil, "RaidLedgerTradePane")
local emptyText = ns.label(list, "GameFontNormalSmall", 11, {0.42, 0.61, 0.70})
emptyText:SetPoint("LEFT", list, "LEFT", 16, 0)
emptyText:SetPoint("RIGHT", list, "RIGHT", -16, 0)
emptyText:SetText(L["No trades of raid loot yet. Every RaidLedger in the raid shares the trades it makes."])

local rows = ns.rowList(function(i)
    local row = ns.listRow(list, 0, { 40 }, "RaidLedgerTradeRow" .. i)
    row:SetPoint("TOPLEFT", list, "TOPLEFT", 10, -30 - (i - 1) * ns.ROW_HEIGHT)
    row:SetPoint("RIGHT", list, "RIGHT", -10, 0)
    row:SetScript("OnEnter", function(self)
        if not self.trade then return end
        ns.itemTooltip(self, self.trade.item)
        GameTooltip:AddLine(string.format(L["%s gave it to %s at %s."], self.trade.giver, self.trade.receiver,
            date("%H:%M", self.trade.at)), 0.8, 0.8, 0.8, true)
        GameTooltip:Show()
    end)
    row:SetScript("OnLeave", function() GameTooltip:Hide() end)
    -- Rows are made when the tab is first drawn: register the first for live plans then.
    if i == 1 and ForgeTestBridge and ForgeTestBridge.RegisterFrame then
        ForgeTestBridge:RegisterFrame("RaidLedgerTradeRow1", row)
    end
    return row
end)

ns.onResize(function(_, height) contentHeight = height end)

local function draw()
    local list_ = trades()
    local count = table.getn(list_)
    tradeOffset = math.max(0, math.min(tradeOffset, count - table.getn(rows)))
    list.heading:SetText(count > table.getn(rows) and string.format(L["TRADES OF THIS RAID (%d, SCROLL)"], count)
        or string.format(L["TRADES OF THIS RAID (%d)"], count))
    if count == 0 then emptyText:Show() else emptyText:Hide() end
    for i, row in ipairs(rows) do
        local t = list_[i + tradeOffset]
        row.trade = t
        if t then
            row:SetText(string.format("%s -> %s  %s", t.giver, t.receiver, t.item or itemLink(t.itemID)))
            row.columns[1]:SetText(date("%H:%M", t.at))
            ns.highlight(row, nil)
            row:Show()
        else
            row:Hide()
        end
    end
end

local function refresh()
    rows.fit(ns.rowsFit(contentHeight, 30, 16))
    draw()
end

local tab = ns.addTab("trades", function() return string.format(L["TRADES (%d)"], table.getn(trades())) end, panel,
    refresh, "RaidLedgerTabButtonTrades")
ns.tip(tab.button, L["Who traded which raid loot to whom: yours and your raid mates' trades (it changes no award)"])
ns.scrollable(list, function() return tradeOffset end, function(v) tradeOffset = v end, draw)

RaidLedger:RegisterModule("Trades", { messages = { X = applyTrade } })   -- FR-RL-032, FR-RL-060
