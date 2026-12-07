-- RaidLedger test mode (FR-RL-041): try rolls without a raid. While it runs,
-- the current raid's awards and tallies are put aside (RaidLedger.lua,
-- ns.testHooks) and come back unchanged when it ends; BEUTE lists three test
-- items, and + TEST ROLLS adds made-up rolls that go through the real roll
-- rules. It runs only outside a group, so nothing reaches raid chat, other
-- addons or master loot; joining a group, /reload and logout end it.
local _, ns = ...
local L = ns.L

local TEST_ITEMS = {
    { id = 50363, name = "Deathbringer's Will" },
    { id = 50415, name = "Bryntroll, the Bone Arbiter" },
    { id = 50365, name = "Phylactery of the Nameless Lich" },
}
-- Made-up rollers with fixed results, so a test roll always ends the same:
-- plain main spec, off spec, an enhanced roll (20 EP) that wins, two more
-- main-spec rolls, and a re-roll, which the rules ignore.
local TEST_ROLLS = {
    { name = "Testalpha", value = 57, lo = 1, hi = 100 },
    { name = "Testbravo", value = 88, lo = 1, hi = 99 },
    { name = "Testcharlie", value = 104, lo = 21, hi = 120 },
    { name = "Testdelta", value = 31, lo = 1, hi = 100 },
    { name = "Testecho", value = 72, lo = 1, hi = 100 },
    { name = "Testalpha", value = 99, lo = 1, hi = 100 },
}

local testMode = {}
ns.testModeUI = testMode

local function inGroup()
    return (GetNumRaidMembers() or 0) > 0 or (GetNumPartyMembers() or 0) > 0
end

local function itemLink(item)
    local _, link = GetItemInfo(item.id)
    return link or string.format("|cffa335ee|Hitem:%d:0:0:0:0:0:0:0:80|h[%s]|h|r", item.id, item.name)
end

-- The header shows TEST MODE and the button for made-up rolls while it runs.
local label = ns.label(ns.Ledger, "GameFontNormal", 12, {1.00, 0.35, 0.30}, "RaidLedgerTestMode")
label:SetPoint("TOPLEFT", ns.Ledger, "TOPLEFT", 150, -19)
label:SetText(L["TEST MODE"])
label:Hide()
local rollsButton = ns.flatButton(ns.Ledger, L["+ TEST ROLLS"], 120, "RaidLedgerTestRolls")
rollsButton:SetHeight(20)
rollsButton:SetPoint("LEFT", label, "RIGHT", 10, 0)
rollsButton:Hide()
ns.tip(rollsButton, L["Add made-up rolls to the running test roll (start it with ROLL)"])

local function show(on)
    if on then label:Show() rollsButton:Show() else label:Hide() rollsButton:Hide() end
end

function testMode.start()
    if ns.testMode then
        ns.say(L["test mode is already on (/ledger test off ends it)."])
        return false
    end
    if ns.mayEdit and not ns.mayEdit() then
        ns.say(L["only editors can use test mode."])
        return false
    end
    if inGroup() then
        ns.say(L["test mode works only outside a group."])
        return false
    end
    if ns.testHooks.rolling() or table.getn(ns.core.active()) > 0 then
        ns.say(L["clear the loot list first (CLEAR), then start test mode."])
        return false
    end
    ns.testMode = true
    ns.testHooks.swap(true)
    for _, item in ipairs(TEST_ITEMS) do ns.testHooks.addItem(itemLink(item)) end
    show(true)
    ns.ui.show("loot")
    ns.say(L["test mode on: nothing is shared or exported; /ledger test off brings your raid back."])
    return true
end

function testMode.stop(quiet)
    if not ns.testMode then
        if not quiet then ns.say(L["test mode is not on."]) end
        return false
    end
    ns.testHooks.swap(false)
    ns.testMode = nil
    show(false)
    ns.say(L["test mode off: your raid's awards are back."])
    return true
end

-- testMode.addRolls: one made-up roll per test roller for the running roll.
function testMode.addRolls()
    if not ns.testMode then return false end
    if not ns.testHooks.rolling() then
        ns.setStatus(L["Start a roll first (ROLL), then add test rolls."])
        return false
    end
    for _, roll in ipairs(TEST_ROLLS) do
        ns.testHooks.applyRoll(roll.name, roll.value, roll.lo, roll.hi)
    end
    return true
end

rollsButton:SetScript("OnClick", function() testMode.addRolls() end)

local commands, help = {}, {}   -- registered at the end (FR-RL-060)
commands.test = function(rest)
    rest = ns.lower(ns.trim(rest or ""))
    if rest == "off" then
        testMode.stop()
    elseif rest == "rolls" then
        testMode.addRolls()
    elseif rest == "" or rest == "on" then
        testMode.start()
    else
        ns.say(L["usage: /ledger test [on|off|rolls]"])
    end
end
table.insert(help, L["/ledger test [on|off|rolls] - test mode: try rolls without a raid"])

local events = CreateFrame("Frame")
events:RegisterEvent("PLAYER_LOGIN")
events:RegisterEvent("PLAYER_LOGOUT")
events:RegisterEvent("PARTY_MEMBERS_CHANGED")
events:RegisterEvent("RAID_ROSTER_UPDATE")
events:SetScript("OnEvent", function(_, event)
    if event == "PLAYER_LOGIN" then
        -- Addon Forge's test bridge (test client only) may observe the header and click the button.
        if ForgeTestBridge and ForgeTestBridge.RegisterFrame then
            ForgeTestBridge:RegisterFrame("RaidLedgerTestMode", label)
            ForgeTestBridge:RegisterFrame("RaidLedgerTestRolls", rollsButton)
        end
        return
    end
    if not ns.testMode then return end
    if event == "PLAYER_LOGOUT" then
        testMode.stop(true)   -- the real raid is saved, never the test
    elseif inGroup() then
        testMode.stop(true)
        ns.say(L["test mode ended: you joined a group."])
    end
end)

RaidLedger:RegisterModule("TestMode", { commands = commands, help = help })   -- FR-RL-060
