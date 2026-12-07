-- RaidLedger name menu (FR-RL-061) and raid picker (FR-RL-062): a small drop-down list of the group's
-- members for every box that takes a player name - the recipient in BEUTE
-- and VERGABEN, the holder of an item added by hand, and an item rule's
-- player. A ▼ button inside the box's right edge opens it below the box; a
-- click on a name writes it into the box. Typing still works, so players
-- outside the group can be named too.
-- Blizzard's UIDropDownMenu is not used: it holds at most 32 entries (a raid
-- has 40) and the offline emulator does not model it.
-- The raid picker shows the whole raid by group, like ALLE and WÄHLEN in
-- BEUTE, for the boxes outside BEUTE (a second button beside the ▼).
local _, ns = ...
local L = ns.L

local ROWS, ROW_HEIGHT, WIDTH = 12, 16, 160

-- Above the ledger and all its windows (raid feedback 2026-12-04: the list
-- was hidden behind ITEM RULES, also with FULLSCREEN_DIALOG). bringToFront
-- sets it again on every open, since the client may move a frame's level.
local menu = CreateFrame("Frame", "RaidLedgerNameMenu", UIParent)
local function bringToFront(frame)
    frame:SetFrameStrata("TOOLTIP")
    frame:SetFrameLevel(100)
    frame:Raise()
end
bringToFront(menu)
menu:SetWidth(WIDTH)
menu:SetClampedToScreen(true)
ns.makeBackdrop(menu, 0.025, 0.052, 0.078, 0.99)
menu:EnableMouse(true)
menu:EnableMouseWheel(true)
menu:Hide()

local names, offset = {}, 0

local rows = {}
for i = 1, ROWS do
    local row = CreateFrame("Button", "RaidLedgerNameMenu" .. i, menu)
    row:SetHeight(ROW_HEIGHT)
    row:SetPoint("TOPLEFT", menu, "TOPLEFT", 4, -4 - (i - 1) * ROW_HEIGHT)
    row:SetPoint("RIGHT", menu, "RIGHT", -4, 0)
    row:SetHighlightTexture("Interface\\QuestFrame\\UI-QuestTitleHighlight")
    row.text = ns.label(row, "GameFontNormalSmall", 10, nil, "RaidLedgerNameMenu" .. i .. "Text")
    row.text:SetPoint("LEFT", row, "LEFT", 4, 0)
    row.text:SetPoint("RIGHT", row, "RIGHT", -4, 0)
    row.text:SetJustifyH("LEFT")
    row.text:SetWordWrap(false)
    row:SetScript("OnClick", function(self)
        local box = menu.box
        menu:Hide()
        if box and self.name then
            box:SetText(self.name)
            box:ClearFocus()
        end
    end)
    rows[i] = row
end

local empty = ns.label(menu, "GameFontNormalSmall", 10, {0.55, 0.55, 0.55}, "RaidLedgerNameMenuEmpty")
empty:SetPoint("TOPLEFT", menu, "TOPLEFT", 8, -6)
empty:SetText(L["Nobody in the group."])

local function draw()
    offset = math.max(0, math.min(offset, table.getn(names) - ROWS))
    for i, row in ipairs(rows) do
        local member = names[i + offset]
        row.name = member and member.name
        if member then
            row.text:SetText(member.name)
            local color = member.class and RAID_CLASS_COLORS and RAID_CLASS_COLORS[member.class]
            if color then row.text:SetTextColor(color.r, color.g, color.b) else row.text:SetTextColor(0.82, 0.91, 0.96) end
            row:Show()
        else
            row:Hide()
        end
    end
    local shown = math.max(1, math.min(ROWS, table.getn(names)))
    menu:SetHeight(shown * ROW_HEIGHT + 8)
    if names[1] then empty:Hide() else empty:Show() end
end

menu:SetScript("OnMouseWheel", function(_, delta)
    offset = offset - delta
    draw()
end)

local picker   -- the raid picker (below); only one of the two is open at a time

-- ns.openNameMenu shows the group's members below `box` (a second click on
-- the same box's button closes it again).
function ns.openNameMenu(box)
    picker:Hide()
    if menu:IsShown() and menu.box == box then
        menu:Hide()
        return
    end
    names = {}
    for _, member in ipairs(ns.members()) do table.insert(names, member) end
    table.sort(names, function(a, b) return ns.lower(a.name) < ns.lower(b.name) end)
    offset = 0
    menu.box = box
    menu:ClearAllPoints()
    menu:SetPoint("TOPLEFT", box, "BOTTOMLEFT", -6, -2)
    draw()
    menu:Show()
    bringToFront(menu)
end

---------------------------------------------------------------------------
-- Raid picker (FR-RL-062): one column per raid group that has members.
---------------------------------------------------------------------------
local GROUPS, PER_GROUP, COLUMN, CELL = 8, 5, 96, 16
picker = CreateFrame("Frame", "RaidLedgerRaidPicker", UIParent)
bringToFront(picker)
picker:SetClampedToScreen(true)
ns.makeBackdrop(picker, 0.025, 0.052, 0.078, 0.99)
picker:EnableMouse(true)
picker:Hide()
local caption = ns.label(picker, "GameFontNormalSmall", 10, {0.94, 0.97, 1.00}, "RaidLedgerRaidPickerCaption")
caption:SetPoint("TOPLEFT", picker, "TOPLEFT", 8, -6)
caption:SetText(L["Pick a player:"])
local columns = {}
for g = 1, GROUPS do
    local column = { cells = {} }
    column.heading = ns.label(picker, "GameFontNormalSmall", 9, {1.00, 0.80, 0.32}, "RaidLedgerRaidPickerGroup" .. g)
    column.heading:SetText(string.format(L["GROUP %d"], g))
    for r = 1, PER_GROUP do
        local cell = CreateFrame("Button", "RaidLedgerRaidPicker" .. g .. "_" .. r, picker)
        cell:SetWidth(COLUMN - 6)
        cell:SetHeight(CELL)
        cell:SetHighlightTexture("Interface\\QuestFrame\\UI-QuestTitleHighlight")
        cell.text = ns.label(cell, "GameFontNormalSmall", 10, nil, "RaidLedgerRaidPicker" .. g .. "_" .. r .. "Text")
        cell.text:SetPoint("LEFT", cell, "LEFT", 2, 0)
        cell.text:SetPoint("RIGHT", cell, "RIGHT", -2, 0)
        cell.text:SetJustifyH("LEFT")
        cell.text:SetWordWrap(false)
        cell:SetScript("OnClick", function(self)
            local box = picker.box
            picker:Hide()
            if box and self.name then
                box:SetText(self.name)
                box:ClearFocus()
            end
        end)
        column.cells[r] = cell
    end
    columns[g] = column
end

-- ns.openRaidPicker shows the raid by group below `box` (a second click on
-- the same box's button closes it again).
function ns.openRaidPicker(box)
    menu:Hide()
    if picker:IsShown() and picker.box == box then
        picker:Hide()
        return
    end
    local byGroup = {}
    for _, member in ipairs(ns.members()) do
        local g = math.max(1, math.min(GROUPS, member.group or 1))
        byGroup[g] = byGroup[g] or {}
        table.insert(byGroup[g], member)
    end
    local x, rows = 8, 1
    for g, column in ipairs(columns) do
        local members = byGroup[g]
        if members then
            column.heading:ClearAllPoints()
            column.heading:SetPoint("TOPLEFT", picker, "TOPLEFT", x + 2, -22)
            column.heading:Show()
            rows = math.max(rows, math.min(PER_GROUP, table.getn(members)))
        else
            column.heading:Hide()
        end
        for r, cell in ipairs(column.cells) do
            local member = members and members[r]
            cell.name = member and member.name
            if member then
                cell:ClearAllPoints()
                cell:SetPoint("TOPLEFT", picker, "TOPLEFT", x, -36 - (r - 1) * CELL)
                cell.text:SetText(member.name)
                local color = member.class and RAID_CLASS_COLORS and RAID_CLASS_COLORS[member.class]
                if color then cell.text:SetTextColor(color.r, color.g, color.b) else cell.text:SetTextColor(0.82, 0.91, 0.96) end
                cell:Show()
            else
                cell:Hide()
            end
        end
        if members then x = x + COLUMN end
    end
    picker:SetWidth(math.max(160, x + 2))
    picker:SetHeight(44 + rows * CELL)
    picker.box = box
    picker:ClearAllPoints()
    picker:SetPoint("TOPLEFT", box, "BOTTOMLEFT", -6, -2)
    picker:Show()
    bringToFront(picker)
end

-- ns.attachNameMenu puts the ▼ button into the right edge of a name box, and
-- with `raidName` the raid picker's button left of it (FR-RL-062).
local attached = {}   -- name -> button, for the test bridge below

function ns.attachNameMenu(box, name, raidName)
    local button = CreateFrame("Button", name, box)
    attached[name] = button
    button:SetWidth(16)
    button:SetHeight(16)
    button:SetPoint("RIGHT", box, "RIGHT", -2, 0)
    button:SetNormalTexture("Interface\\ChatFrame\\UI-ChatIcon-ScrollDown-Up")
    button:SetPushedTexture("Interface\\ChatFrame\\UI-ChatIcon-ScrollDown-Down")
    button:SetHighlightTexture("Interface\\Buttons\\UI-Common-MouseHilight")
    button:SetScript("OnClick", function() ns.openNameMenu(box) end)
    box:SetTextInsets(0, raidName and 36 or 18, 0, 0)   -- typed names stop before the buttons
    box:HookScript("OnHide", function()
        if menu.box == box then menu:Hide() end
        if picker.box == box then picker:Hide() end
    end)
    ns.tip(button, L["Pick a member of your group (or type any name)"])
    if raidName then
        local raid = CreateFrame("Button", raidName, box)
        raid:SetWidth(16)
        raid:SetHeight(16)
        raid:SetPoint("RIGHT", button, "LEFT", -2, 0)
        raid:SetNormalTexture("Interface\\Icons\\Spell_Holy_PrayerofSpirit")
        raid:SetHighlightTexture("Interface\\Buttons\\UI-Common-MouseHilight")
        raid:SetScript("OnClick", function() ns.openRaidPicker(box) end)
        attached[raidName] = raid
        ns.tip(raid, L["Pick a player from the whole raid, by group"])
    end
    return button
end

-- Addon Forge's test bridge (test client only) may click the menus and read
-- their rows, so live plans can pick a name from them (FR-RL-061, FR-RL-062).
local bridgeEvents = CreateFrame("Frame")
bridgeEvents:RegisterEvent("PLAYER_LOGIN")
bridgeEvents:SetScript("OnEvent", function()
    if not (ForgeTestBridge and ForgeTestBridge.RegisterFrame) then return end
    ForgeTestBridge:RegisterFrame("RaidLedgerNameMenu", menu)
    for i, row in ipairs(rows) do
        ForgeTestBridge:RegisterFrame("RaidLedgerNameMenu" .. i, row)
        if row.text then ForgeTestBridge:RegisterFrame("RaidLedgerNameMenu" .. i .. "Text", row.text) end
    end
    for name, button in pairs(attached) do ForgeTestBridge:RegisterFrame(name, button) end
end)
