-- RaidLedger raid setup, taken over from RaidSync: read the raid website's
-- invite list, invite everyone (and retry the missing), sort raid groups by
-- role, and export who was really in the raid for the website's roster import.
-- Text formats, ";"-separated like every RaidLedger export (a WoW edit box
-- treats "|" as the start of an escape sequence):
--   invite list (website -> addon): RS2;INV;<raidID>;<raidName>;<size>[;<YYYY-MM-DD>;<HH:MM>]
--                                   (date and start in realm time, for the calendar event)
--                                   <name>;<TANK|HEAL|DD>;<class>;<bench 0/1>[;<SIGNUP|TENTATIVE|DECLINED>]
--                                   (the fifth field marks a player without a roster slot who
--                                   answered on the website: only invited to the calendar event)
--   attendance (addon -> website):  RS2;ROSTER;<raidID>;<recorder>;<exportUnix>
--                                   <name>;<classToken or ->;<firstSeenUnix>
--   calendar answers (addon -> website): RS2;CAL;<raidID>;<recorder>;<exportUnix>
--                                   <name>;<invited|accepted|declined|confirmed|out|standby|signedup|notsignedup|tentative>
local _, ns = ...
local L = ns.L
local FORMAT = "RS2"
local INVITE_DELAY = 0.3    -- seconds between invites
local INVITE_EXPIRY = 65    -- an unanswered invite stops reserving a party slot
local MEMBER_HEIGHT = 15   -- the member list's row height
local WHISPER_WORD = "inv"  -- the whisper that asks for an invite, unless the raid lead chose another
local MAX_RAID = 40         -- a full raid invites nobody (FR-RL-037)
local FULL_ANSWER_DELAY = 60   -- "the raid is full" goes to one sender at most once a minute

local STATUS_LABELS = {
    open = L["open"], invited = L["invited"], joined = L["in raid"], declined = L["declined"],
    notfound = L["not found"], othergroup = L["in another group"], offline = L["offline"],
    noanswer = L["no answer"], bench = L["bench"],
    signup = L["signed up"], tentative = L["unsure"], absent = L["can't come"],
}
local STATUS_COLORS = {
    open = {0.85, 0.85, 0.85}, invited = {1.00, 0.85, 0.30}, joined = {0.45, 0.85, 0.55},
    declined = {1.00, 0.40, 0.40}, notfound = {1.00, 0.40, 0.40}, othergroup = {1.00, 0.60, 0.25},
    offline = {0.55, 0.55, 0.55}, noanswer = {1.00, 0.60, 0.25}, bench = {0.55, 0.55, 0.55},
    signup = {0.55, 0.78, 1.00}, tentative = {1.00, 0.75, 0.30}, absent = {0.70, 0.45, 0.45},
}
-- Website answers of players without a roster slot (fifth field of an invite
-- line): their list status. They are never invited into the raid group.
local ANSWER_STATUS = { SIGNUP = "signup", TENTATIVE = "tentative", DECLINED = "absent" }
local ROLE_LABELS = { TANK = "Tank", HEAL = "Heal", DD = "DD" }
local ROLE_ORDER = { TANK = 1, HEAL = 2, DD = 3 }

local CALENDAR_MAX_INVITES = 100   -- the client's limit per event, the creator included
local CALENDAR_TITLE_BYTES = 31
local MAX_CONVERT_TRIES = 3  -- a party below level 10 cannot become a raid
local queue, inviting, inviteDelay = {}, false, 0
local fullAnswered = {}     -- lower(name) -> when that sender may get "the raid is full" again
local convertTries, convertFailed = 0, false
local memberOffset = 0
local patterns

local function setup()
    local db = ns.ensureDatabase()
    db.setup = db.setup or { members = {}, seen = {} }
    db.setup.members = db.setup.members or {}
    db.setup.seen = db.setup.seen or {}
    return db.setup
end

local function split(line, separator)
    local fields, start = {}, 1
    while true do
        local i = string.find(line, separator, start, true)
        if not i then
            table.insert(fields, string.sub(line, start))
            return fields
        end
        table.insert(fields, string.sub(line, start, i - 1))
        start = i + 1
    end
end

-- parseInvite reads the website's invite list.
local function parseInvite(text)
    text = text or ""
    local lines = {}
    for line in string.gmatch(string.gsub(text, "\r", "") .. "\n", "([^\n]*)\n") do
        line = ns.trim(line)
        if line ~= "" then table.insert(lines, line) end
    end
    if table.getn(lines) == 0 then return nil, L["Paste the website's invite list first."] end
    local header = split(lines[1], ";")
    local fields = table.getn(header)
    if (fields ~= 5 and fields ~= 7) or header[1] ~= FORMAT or header[2] ~= "INV" or not tonumber(header[3]) then
        return nil, L["That is not the website's invite list."]
    end
    local raid = { id = tonumber(header[3]), name = header[4], size = tonumber(header[5]) }
    if fields == 7 then
        local year, month, day = string.match(header[6], "^(%d%d%d%d)%-(%d%d)%-(%d%d)$")
        local hour, minute = string.match(header[7], "^(%d%d?):(%d%d)$")
        year, month, day, hour, minute = tonumber(year), tonumber(month), tonumber(day), tonumber(hour), tonumber(minute)
        if not (year and hour and month >= 1 and month <= 12 and day >= 1 and day <= 31 and hour <= 23 and minute <= 59) then
            return nil, L["The invite list's date or time is not valid (YYYY-MM-DD;HH:MM)."]
        end
        raid.year, raid.month, raid.day, raid.hour, raid.minute = year, month, day, hour, minute
    end
    local members, bad = {}, {}
    for i = 2, table.getn(lines) do
        local f = split(lines[i], ";")
        local count = table.getn(f)
        if count == 4 and f[1] ~= "" then
            table.insert(members, { name = f[1], role = f[2], class = f[3], bench = f[4] == "1", status = "open", base = "open" })
        elseif count == 5 and f[1] ~= "" and ANSWER_STATUS[f[5]] then
            local status = ANSWER_STATUS[f[5]]
            table.insert(members, { name = f[1], role = f[2], class = f[3], bench = false, answer = status, status = status, base = status })
        else
            table.insert(bad, lines[i])
        end
    end
    return raid, nil, members, bad
end

-- buildRoster lists everyone seen in the raid, earliest first.
local function buildRoster(raidID, recorder, exportedAt, seen)
    local list = {}
    for _, entry in pairs(seen) do table.insert(list, entry) end
    table.sort(list, function(a, b)
        if a.first ~= b.first then return a.first < b.first end
        return ns.lower(a.name) < ns.lower(b.name)
    end)
    local lines = { table.concat({ FORMAT, "ROSTER", tostring(raidID), ns.field(recorder), tostring(exportedAt) }, ";") }
    for _, entry in ipairs(list) do
        table.insert(lines, table.concat({ ns.field(entry.name), ns.field(entry.class or "-"), tostring(entry.first) }, ";"))
    end
    return table.concat(lines, "\n")
end

-- groupTargets sorts names by role (tanks, healers, the rest, then by name)
-- and returns the subgroup each should be in.
local function groupTargets(names, roleOf)
    local sorted = {}
    for _, name in ipairs(names) do table.insert(sorted, name) end
    table.sort(sorted, function(a, b)
        local pa, pb = ROLE_ORDER[roleOf[ns.lower(a)] or ""] or 4, ROLE_ORDER[roleOf[ns.lower(b)] or ""] or 4
        if pa ~= pb then return pa < pb end
        return ns.lower(a) < ns.lower(b)
    end)
    local targets = {}
    for i, name in ipairs(sorted) do targets[name] = math.floor((i - 1) / 5) + 1 end
    return targets
end

local function groupNames()
    local names = { [ns.lower(ns.playerName())] = true }
    if (GetNumRaidMembers() or 0) > 0 then
        for i = 1, GetNumRaidMembers() do
            local name = GetRaidRosterInfo(i)
            if name then names[ns.lower(name)] = true end
        end
    else
        for i = 1, GetNumPartyMembers() or 0 do
            local name = UnitName("party" .. i)
            if name then names[ns.lower(name)] = true end
        end
    end
    return names
end

-- guildOnline only knows the members the guild roster lists right now.
local function guildOnline()
    local online = {}
    if not IsInGuild() then return online end
    for i = 1, GetNumGuildMembers() or 0 do
        local name, _, _, _, _, _, _, _, isOnline = GetGuildRosterInfo(i)
        if name then online[ns.lower(name)] = isOnline and true or false end
    end
    return online
end

local function canManageGroup()
    if (GetNumRaidMembers() or 0) > 0 then return IsRaidLeader() or IsRaidOfficer() end
    if (GetNumPartyMembers() or 0) > 0 then return IsPartyLeader("player") end
    return true
end

local function pendingInvites()
    local count, now = 0, GetTime()
    for _, member in ipairs(setup().members) do
        if member.status == "invited" then
            if now - (member.invitedAt or now) > INVITE_EXPIRY then
                member.status = "noanswer"
            else
                count = count + 1
            end
        end
    end
    return count
end

---------------------------------------------------------------------------
-- Panel
---------------------------------------------------------------------------
-- The RAID tab (the window's tab bar shows it; the tab redraws the panel).
local panel = CreateFrame("Frame", "RaidLedgerRaidPanel")
ns.makeBackdrop(panel, 0.035, 0.070, 0.105, 0.97)
local raidTab = ns.addTab("raid", L["RAID"], panel, function() if ns.updateRaidPanel then ns.updateRaidPanel() end end,
    "RaidLedgerRaidButton")
local raidButton = raidTab.button

local heading = ns.label(panel, "GameFontNormal", 11, {1.00, 0.80, 0.32})
heading:SetPoint("TOPLEFT", panel, "TOPLEFT", 12, -11)
heading:SetText(L["RAID SETUP"])

local hint = ns.label(panel, "GameFontNormalSmall", 9, {0.55, 0.72, 0.80})
hint:SetPoint("TOPLEFT", panel, "TOPLEFT", 12, -34)
hint:SetWidth(300)
hint:SetJustifyH("LEFT")
hint:SetText(L["Paste the website's invite list (Raid > Aufstellung > Einladungen für Addon):"])

-- textArea: a framed multi-line edit box; without a height it reaches down to
-- the panel's bottom (back.fit(height) sizes the edit box then).
local function textArea(name, top, height)
    local back = CreateFrame("Frame", nil, panel)
    back:SetPoint("TOPLEFT", panel, "TOPLEFT", 12, top)
    back:SetWidth(300)
    if height then back:SetHeight(height) else back:SetPoint("BOTTOM", panel, "BOTTOM", 0, 12) end
    ns.makeBackdrop(back, 0.01, 0.02, 0.03, 0.98)
    local scroll = CreateFrame("ScrollFrame", nil, back)
    scroll:SetPoint("TOPLEFT", back, "TOPLEFT", 6, -6)
    scroll:SetPoint("BOTTOMRIGHT", back, "BOTTOMRIGHT", -6, 6)
    scroll:EnableMouseWheel(true)
    local edit = CreateFrame("EditBox", name, scroll)
    edit:SetMultiLine(true)
    edit:SetAutoFocus(false)
    edit:SetFontObject(ChatFontNormal)
    edit:SetWidth(286)
    edit:SetHeight((height or 86) - 12)
    scroll:SetScrollChild(edit)
    scroll:SetScript("OnMouseWheel", function(self, delta)
        local range = self:GetVerticalScrollRange() or 0
        self:SetVerticalScroll(math.max(0, math.min(range, self:GetVerticalScroll() - delta * 28)))
    end)
    edit:SetScript("OnEscapePressed", function(self) self:ClearFocus() end)
    -- A multi-line edit box is only as tall as its text: the whole area takes
    -- the click, so typing works wherever the field is clicked.
    local function focus()
        edit:SetFocus()
        edit:SetCursorPosition(string.len(edit:GetText() or ""))
    end
    back:EnableMouse(true)
    back:SetScript("OnMouseDown", focus)
    scroll:EnableMouse(true)
    scroll:SetScript("OnMouseDown", focus)
    return edit, back
end

local inviteText = textArea("RaidLedgerInviteText", -60, 84)

local readButton = ns.flatButton(panel, L["READ"], 64)
readButton:SetPoint("TOPLEFT", panel, "TOPLEFT", 12, -152)
local inviteButton = ns.flatButton(panel, L["INVITE ALL"], 104)
inviteButton:SetPoint("LEFT", readButton, "RIGHT", 6, 0)
local retryButton = ns.flatButton(panel, L["RETRY MISSING"], 120)
retryButton:SetPoint("LEFT", inviteButton, "RIGHT", 6, 0)
local benchButton = ns.flatButton(panel, L["BENCH: NO"], 140)
benchButton:SetHeight(20)
benchButton:SetPoint("TOPLEFT", readButton, "BOTTOMLEFT", 0, -6)
-- A real frame name: key bindings (CLICK RaidLedgerCalendar:LeftButton) find
-- the button by it, and CalendarAddEvent needs such a hardware click.
local calendarButton = ns.flatButton(panel, L["CALENDAR EVENT"], 154, "RaidLedgerCalendar")
calendarButton:SetHeight(20)
calendarButton:SetPoint("LEFT", benchButton, "RIGHT", 6, 0)
local whisperButton = ns.flatButton(panel, L["WHISPER INVITES: OFF"], 170, "RaidLedgerWhisperInvites")
whisperButton:SetHeight(20)
whisperButton:SetPoint("TOPLEFT", benchButton, "BOTTOMLEFT", 0, -4)
local whisperBox = CreateFrame("EditBox", "RaidLedgerWhisperWord", panel, "InputBoxTemplate")
whisperBox:SetPoint("LEFT", whisperButton, "RIGHT", 12, 0)
whisperBox:SetWidth(118)
whisperBox:SetHeight(20)
whisperBox:SetAutoFocus(false)
whisperBox:SetMaxLetters(20)

local attendanceHeading = ns.label(panel, "GameFontNormal", 10, {1.00, 0.80, 0.32})
attendanceHeading:SetPoint("TOPLEFT", panel, "TOPLEFT", 12, -236)
attendanceHeading:SetText(L["ATTENDANCE FOR THE WEBSITE"])
local attendanceButton = ns.flatButton(panel, L["EXPORT"], 70)
_G.RaidLedgerAttendance = attendanceButton
attendanceButton:SetHeight(20)
attendanceButton:SetPoint("TOPRIGHT", panel, "TOPLEFT", 312, -230)
local ROSTER_TOP = -258
local rosterText = textArea("RaidLedgerRosterText", ROSTER_TOP)
rosterText:SetScript("OnEditFocusGained", function(self) self:HighlightText() end)
-- Read-only: typing restores the generated text.
rosterText:SetScript("OnTextChanged", function(self, userInput)
    if userInput and self.generated and self:GetText() ~= self.generated then self:SetText(self.generated) end
end)

-- The invite list fills the rest of the tab, beside the left column. Under it
-- come the calendar sync and SORT GROUPS, level with the attendance field.
local LIST_TOP, LIST_BOTTOM = -34, 84
local listBack = CreateFrame("Frame", "RaidLedgerRaidMembers", panel)
listBack:SetPoint("TOPLEFT", panel, "TOPLEFT", 324, LIST_TOP)
listBack:SetPoint("BOTTOMRIGHT", panel, "BOTTOMRIGHT", -12, LIST_BOTTOM)
ns.makeBackdrop(listBack, 0.02, 0.045, 0.07, 0.98)
listBack:EnableMouseWheel(true)

local listHeading = ns.label(listBack, "GameFontNormalSmall", 9, {0.55, 0.72, 0.80})
listHeading:SetPoint("TOPLEFT", listBack, "TOPLEFT", 8, -8)
listHeading:SetPoint("TOPRIGHT", listBack, "TOPRIGHT", -8, -8)
listHeading:SetJustifyH("LEFT")
listHeading:SetWordWrap(false)

local memberRows = ns.rowList(function(i)
    local row = CreateFrame("Frame", "RaidLedgerRaidMember" .. i, listBack)
    row:SetPoint("TOPLEFT", listBack, "TOPLEFT", 8, -22 - (i - 1) * MEMBER_HEIGHT)
    row:SetPoint("TOPRIGHT", listBack, "TOPRIGHT", -8, -22 - (i - 1) * MEMBER_HEIGHT)
    row:SetHeight(14)
    row.text = ns.label(row, "GameFontNormalSmall", 10, {0.82, 0.91, 0.96})
    row.text:SetPoint("LEFT", row, "LEFT", 0, 0)
    row.text:SetPoint("RIGHT", row, "RIGHT", -184, 0)
    row.text:SetJustifyH("LEFT")
    row.text:SetWordWrap(false)
    row.state = ns.label(row, "GameFontNormalSmall", 9)
    row.state:SetPoint("RIGHT", row, "RIGHT", 0, 0)
    row.state:SetJustifyH("RIGHT")
    row.class = ns.label(row, "GameFontNormalSmall", 9, {0.55, 0.72, 0.80})
    row.class:SetPoint("RIGHT", row, "RIGHT", -96, 0)
    row.class:SetWidth(84)
    row.class:SetJustifyH("LEFT")
    row.class:SetWordWrap(false)
    return row
end)

local sortButton = ns.flatButton(panel, L["SORT GROUPS"], 140)
sortButton:SetPoint("BOTTOMRIGHT", panel, "BOTTOMRIGHT", -12, 12)

-- A larger window: more invite rows and a taller attendance field.
ns.onResize(function(_, height)
    local listHeight = height + LIST_TOP - LIST_BOTTOM
    memberRows.fit(math.max(1, math.floor((listHeight - 30) / MEMBER_HEIGHT)))
    rosterText:SetHeight(height + ROSTER_TOP - 12 - 12)
end)

-- Calendar sync (ADR 134 of the website), between the invite list and SORT
-- GROUPS: sync the existing calendar event with the website's list, and export
-- the calendar answers into the text field for the website.
local calendarInfo = ns.label(panel, "GameFontNormalSmall", 9, {0.55, 0.72, 0.80})
calendarInfo:SetPoint("TOPLEFT", listBack, "BOTTOMLEFT", 0, -5)
calendarInfo:SetPoint("TOPRIGHT", listBack, "BOTTOMRIGHT", 0, -5)
calendarInfo:SetJustifyH("LEFT")
calendarInfo:SetWordWrap(false)
calendarInfo:SetText(L["Calendar: SYNC invites the missing, then sets the statuses."])
local calendarSyncButton = ns.flatButton(panel, L["SYNC"], 190, "RaidLedgerCalendarSync")
calendarSyncButton:SetHeight(20)
calendarSyncButton:SetPoint("BOTTOMLEFT", panel, "BOTTOMLEFT", 324, 42)
local calendarExportButton = ns.flatButton(panel, L["ANSWERS FOR THE WEBSITE"], 190, "RaidLedgerCalendarExport")
calendarExportButton:SetHeight(20)
calendarExportButton:SetPoint("BOTTOMRIGHT", panel, "BOTTOMRIGHT", -12, 42)

local function updatePanel()
    local data = setup()
    local members = data.members
    local joined, rostered = 0, 0
    for _, member in ipairs(members) do
        if member.status == "joined" then joined = joined + 1 end
        if not member.answer then rostered = rostered + 1 end
    end
    local head = data.raid and string.format(L["Raid #%d %s: %d / %d in the raid"], data.raid.id, data.raid.name or "",
        joined, rostered) or L["No invite list read yet."]
    if inviting then head = head .. L["  inviting..."] end
    listHeading:SetText(head)
    memberOffset = math.max(0, math.min(memberOffset, table.getn(members) - table.getn(memberRows)))
    for i, row in ipairs(memberRows) do
        local member = members[i + memberOffset]
        if member then
            row.text:SetText(string.format("%s  %s", member.name, ROLE_LABELS[member.role] or member.role or ""))
            -- Players who only whispered (FR-RL-037) are not from the website's list.
            if member.extra then row.text:SetTextColor(0.55, 0.55, 0.55) else row.text:SetTextColor(0.82, 0.91, 0.96) end
            row.class:SetText(member.class or "")
            row.state:SetText(STATUS_LABELS[member.status] or member.status)
            local color = STATUS_COLORS[member.status] or STATUS_COLORS.open
            row.state:SetTextColor(color[1], color[2], color[3])
            row:Show()
        else
            row:Hide()
        end
    end
    benchButton:SetText(data.includeBench and L["BENCH: YES"] or L["BENCH: NO"])
    whisperButton:SetText(not data.whisperInvites and L["WHISPER INVITES: OFF"]
        or data.whisperOpen and L["WHISPER INVITES: ALL"] or L["WHISPER INVITES: LIST"])
    if not whisperBox:HasFocus() then whisperBox:SetText(data.whisperWord or WHISPER_WORD) end
end

listBack:SetScript("OnMouseWheel", function(_, delta)
    memberOffset = memberOffset - delta
    updatePanel()
end)

---------------------------------------------------------------------------
-- Invites
---------------------------------------------------------------------------
local function readInvites()
    local raid, err, members, bad = parseInvite(inviteText:GetText())
    if not raid then
        ns.say(err)
        return
    end
    for _, line in ipairs(bad) do ns.say(string.format(L["skipped line: %s"], line)) end
    local data = setup()
    if not data.raid or data.raid.id ~= raid.id then data.seen = {} end   -- a new raid's attendance
    data.raid, data.members = raid, members
    -- The loot export uses the same raid unless awards for another raid exist.
    if not ns.raidID() or ns.historyCount() == 0 then ns.setRaidID(raid.id) end
    local inGroup = groupNames()
    for _, member in ipairs(members) do
        if inGroup[ns.lower(member.name)] then
            member.status = "joined"
        elseif member.bench and not data.includeBench then
            member.status = "bench"
        end
    end
    memberOffset = 0
    ns.say(string.format(L["%d characters read for raid #%d."], table.getn(members), raid.id))
    updatePanel()
end

local function startInvites(retryMissing)
    if ns.testMode then return ns.say(L["not in test mode: end it first (/ledger test off)."]) end   -- FR-RL-041
    local data = setup()
    if table.getn(data.members) == 0 then
        ns.say(L["Read the website's invite list first."])
        return
    end
    if not canManageGroup() then
        ns.say(L["Only the raid lead or an assistant can invite."])
        return
    end
    local inGroup, online = groupNames(), guildOnline()
    queue = {}
    for _, member in ipairs(data.members) do
        local key = ns.lower(member.name)
        if inGroup[key] then
            member.status = "joined"
        elseif member.answer then
            member.status = member.answer       -- answered on the website without a roster slot: calendar only
        elseif member.bench and not data.includeBench then
            member.status = "bench"
        elseif online[key] == false then
            member.status = "offline"
        elseif member.status == "open" or member.status == "bench"
            or (retryMissing and member.status ~= "invited") then
            table.insert(queue, member)
        end
    end
    if table.getn(queue) == 0 then
        ns.say(L["Nobody left to invite."])
        updatePanel()
        return
    end
    inviting, inviteDelay = true, 0
    convertTries, convertFailed = 0, false
    ns.say(string.format(L["Inviting %d characters."], table.getn(queue)))
    updatePanel()
end

local function inviteStep()
    if (GetNumRaidMembers() or 0) == 0 then
        if (GetNumPartyMembers() or 0) > 0 and IsPartyLeader("player") and not convertFailed then
            -- More than five players need a raid; convert once someone joined.
            -- The server ignores it while someone is below level 10: then keep
            -- inviting into the party as long as there is room.
            convertTries = convertTries + 1
            if convertTries <= MAX_CONVERT_TRIES then
                ConvertToRaid()
                inviteDelay = 1
                return
            end
            convertFailed = true
            ns.say(L["The group did not become a raid: everyone must be level 10 or higher."])
        end
        if (GetNumPartyMembers() or 0) + pendingInvites() >= 4 then
            inviteDelay = 0.5
            return
        end
    end
    local member = table.remove(queue, 1)
    if not member then
        inviting = false
        ns.say(L["All invites sent."])
        updatePanel()
        return
    end
    member.status, member.invitedAt = "invited", GetTime()
    InviteUnit(member.name)
    inviteDelay = INVITE_DELAY
    updatePanel()
end

-- An emptied box means the default word again.
local function whisperWord()
    local word = ns.lower(ns.trim(setup().whisperWord or ""))
    return word ~= "" and word or WHISPER_WORD
end

-- onWhisper invites a player who asks with the exact word: with LIST only a
-- listed one (FR-RL-020), with ALL anyone (FR-RL-037), who then joins the
-- member list as not from the website. The sender comes from the event (SC-019).
-- Every other whisper is ignored without an answer; only ALL tells a sender,
-- at most once a minute, that the raid is full.
local function onWhisper(text, sender)
    if ns.testMode then return end   -- FR-RL-041: test mode invites nobody
    local data = setup()
    if not data.whisperInvites or ns.lower(ns.trim(text or "")) ~= whisperWord() or not canManageGroup() then return end
    local name = ns.field(ns.trim(sender or ""))
    local key = ns.lower(name)
    if key == "" or groupNames()[key] then return end
    if (GetNumRaidMembers() or 0) >= MAX_RAID then
        if data.whisperOpen and GetTime() >= (fullAnswered[key] or 0) then
            fullAnswered[key] = GetTime() + FULL_ANSWER_DELAY
            SendChatMessage(L["The raid is full."], "WHISPER", nil, name)
        end
        return
    end
    pendingInvites()    -- an invite that ran out may be asked for again
    local member
    for _, listed in ipairs(data.members) do
        if ns.lower(listed.name) == key then member = listed break end
    end
    if not member then
        if not data.whisperOpen then return end
        member = { name = name, role = "?", class = "", status = "open", extra = true }
        table.insert(data.members, member)
    end
    -- Without a roster slot they are only on the list for the calendar event.
    if member.answer and not data.whisperOpen then return end
    if member.status == "invited" or (member.bench and not data.includeBench) then return end
    for _, queued in ipairs(queue) do
        if queued == member then return end
    end
    table.insert(queue, member)
    if not inviting then
        inviting, inviteDelay = true, 0
        convertTries, convertFailed = 0, false
    end
    updatePanel()
end

-- setWhisperMode: "off", "list" (FR-RL-020) or "open" (FR-RL-037).
local function setWhisperMode(mode)
    local data = setup()
    data.whisperInvites = (mode == "list" or mode == "open") or nil
    data.whisperOpen = mode == "open" or nil
    updatePanel()
end

-- recordAttendance remembers everyone in the raid and since when, so late
-- additions (e.g. from the world chat) reach the website too.
local function recordAttendance()
    if (GetNumRaidMembers() or 0) == 0 then return end
    local seen = setup().seen
    for i = 1, GetNumRaidMembers() do
        local name, _, _, _, _, classToken = GetRaidRosterInfo(i)
        if name and not seen[ns.lower(name)] then
            seen[ns.lower(name)] = { name = name, class = classToken, first = time() }
        end
    end
end

local function exportAttendance()
    local data = setup()
    local raidID = (data.raid and data.raid.id) or ns.raidID()
    if not raidID then
        ns.say(L["Read the invite list or set the raid ID first."])
        return
    end
    recordAttendance()
    if not next(data.seen) then
        ns.say(L["Nobody seen in the raid yet."])
        return
    end
    attendanceHeading:SetText(L["ATTENDANCE FOR THE WEBSITE"])
    rosterText.generated = buildRoster(raidID, ns.playerName(), time(), data.seen)
    rosterText:SetText(rosterText.generated)
    rosterText:SetFocus()
    rosterText:HighlightText()
    ns.setStatus(L["Attendance selected: press Ctrl+C and paste it into the raid website's roster import."])
end

local function updateGroupStatus()
    recordAttendance()
    local inGroup = groupNames()
    for _, member in ipairs(setup().members) do
        if inGroup[ns.lower(member.name)] then
            member.status = "joined"
        elseif member.status == "joined" then
            member.status = member.base or "open"
        end
    end
    updatePanel()
end

local function sortGroups()
    if (GetNumRaidMembers() or 0) == 0 or not (IsRaidLeader() or IsRaidOfficer()) then
        ns.say(L["Sorting groups only works in a raid, as raid lead or assistant."])
        return
    end
    local roleOf, names, index, group, counts = {}, {}, {}, {}, {}
    for _, member in ipairs(setup().members) do roleOf[ns.lower(member.name)] = member.role end
    for i = 1, GetNumRaidMembers() do
        local name, _, subgroup = GetRaidRosterInfo(i)
        if name then
            table.insert(names, name)
            index[name], group[name] = i, subgroup
            counts[subgroup] = (counts[subgroup] or 0) + 1
        end
    end
    local targets = groupTargets(names, roleOf)
    local moves = 0
    for _, name in ipairs(names) do
        local target = targets[name]
        if group[name] ~= target then
            local swapWith
            for _, other in ipairs(names) do
                if group[other] == target and targets[other] ~= target then
                    swapWith = other
                    break
                end
            end
            if swapWith then
                SwapRaidSubgroup(index[name], index[swapWith])
                group[name], group[swapWith] = target, group[name]
                moves = moves + 1
            elseif (counts[target] or 0) < 5 then
                counts[group[name]] = counts[group[name]] - 1
                counts[target] = (counts[target] or 0) + 1
                SetRaidSubgroup(index[name], target)
                group[name] = target
                moves = moves + 1
            end
        end
    end
    ns.say(moves > 0 and string.format(L["%d players moved (tanks, healers, the rest)."], moves)
        or L["Groups are already sorted."])
end

---------------------------------------------------------------------------
-- Calendar event (raider feedback 2026-10-18): the website's invite list
-- carries the raid's date and start; CALENDAR EVENT creates the raid event in
-- the game calendar and invites everyone on the list (the bench too: they
-- signed up).
---------------------------------------------------------------------------
local function calendarTitle(name)
    local title = ns.trim(name or "")
    if title == "" then title = "Raid" end
    if string.len(title) <= CALENDAR_TITLE_BYTES then return title end
    title = string.sub(title, 1, CALENDAR_TITLE_BYTES)
    -- Do not cut a UTF-8 character (umlauts) in half.
    while string.len(title) > 0 do
        local last = string.byte(title, string.len(title))
        if last < 128 then break end
        title = string.sub(title, 1, string.len(title) - 1)
        if last >= 192 then break end      -- dropped a lead byte: the character is gone
    end
    return title
end

local function dateKey(year, month, day, hour, minute)
    return (((year * 100 + month) * 100 + day) * 100 + hour) * 100 + minute
end

-- The server resolves each invite of a new event (name -> character) before
-- the client lists it, so invites go out one at a time. Once all are listed
-- (or a few seconds after the last answer) the button reads CREATE EVENT: the
-- client adds an event only from a real click or key press (live run
-- 08455f4dff39: ADDON_ACTION_BLOCKED from a timer).
-- The check afterwards polls: CalendarSetAbsMonth itself fires
-- CALENDAR_UPDATE_EVENT_LIST, so reading the list on that event recursed.
-- The 3.3.5 client sends at most one calendar invite about every 2 seconds and
-- refuses the others with CALENDAR_ERROR_INVITE_THROTTLED (live run on a local
-- AzerothCore realm, website ADR 134: 0.5, 1 and 1.5 s lost the second invite,
-- 2 s did not), so invites go out a little slower than that. A refused invite
-- goes back into the queue (inviteThrottled).
local CALENDAR_INVITE_DELAY = 2.2
local CALENDAR_INVITE_RETRIES = 3
local CALENDAR_SETTLE = 6
local CALENDAR_CONFIRM = 20   -- seconds to wait for the event in the server's calendar
local calendarJob    -- { names, next, before, lastAt, wait, title, when, left }
local calendarCheck  -- the added event, until it shows up in the calendar
local startCalendarSync   -- defined with the calendar sync below

-- Invite statuses of the 3.3.5 calendar (CalendarEventGetInvite,
-- CalendarEventSetStatus). "tentative" only exists in later clients.
local CAL = {
    invited = CALENDAR_INVITESTATUS_INVITED or 1, accepted = CALENDAR_INVITESTATUS_ACCEPTED or 2,
    declined = CALENDAR_INVITESTATUS_DECLINED or 3, confirmed = CALENDAR_INVITESTATUS_CONFIRMED or 4,
    out = CALENDAR_INVITESTATUS_OUT or 5, standby = CALENDAR_INVITESTATUS_STANDBY or 6,
    signedup = CALENDAR_INVITESTATUS_SIGNEDUP or 7, notsignedup = CALENDAR_INVITESTATUS_NOT_SIGNEDUP or 8,
    tentative = CALENDAR_INVITESTATUS_TENTATIVE,
}
local CAL_NAMES = {}
for key, value in pairs(CAL) do CAL_NAMES[value] = key end

-- wantedStatus is the calendar status the website list asks for: roster
-- confirmed, bench standby, website answers as answered. nil leaves it alone
-- (an unsure answer: the 3.3.5 calendar has no "tentative").
local function wantedStatus(member)
    if member.extra then return nil end     -- only whispered (FR-RL-037), not on the website's list
    if member.answer == "signup" then return CAL.accepted end
    if member.answer == "absent" then return CAL.declined end
    if member.answer == "tentative" then return CAL.tentative end
    if member.bench then return CAL.standby end
    return CAL.confirmed
end

-- mayOverwrite never replaces a player's own answer in the calendar: website
-- answers only fill in "no answer yet", and a roster slot never hides a
-- refusal. Refusals go to the website through the answers export instead.
local function mayOverwrite(member, current)
    if current == CAL.invited or current == CAL.notsignedup then return true end
    if member.answer then return false end
    return current == CAL.accepted or current == CAL.signedup or current == CAL.confirmed or current == CAL.standby
end

local function memberByName()
    local byName = {}
    for _, member in ipairs(setup().members) do byName[ns.lower(member.name)] = member end
    return byName
end

local function inviteIndex(name)
    for i = 1, CalendarEventGetNumInvites() or 0 do
        if ns.lower(CalendarEventGetInvite(i) or "") == ns.lower(name) then return i end
    end
end

-- planStatuses lists the status changes the website list asks for in the open
-- (or new) event, and who refused in game.
local function planStatuses()
    local byName, changes, refused = memberByName(), {}, {}
    for i = 1, CalendarEventGetNumInvites() or 0 do
        local name, _, _, _, current = CalendarEventGetInvite(i)
        local member = name and byName[ns.lower(name)]
        if member then
            local want = wantedStatus(member)
            if want and current ~= want and mayOverwrite(member, current) then
                table.insert(changes, { name = name, status = want })
            elseif not member.answer and (current == CAL.declined or current == CAL.out or (CAL.tentative and current == CAL.tentative)) then
                table.insert(refused, name)
            end
        end
    end
    return changes, refused
end

-- applyStatuses sets the planned statuses. It must run from a click: the
-- client may block calendar changes from a timer (live run 08455f4dff39 for
-- CalendarAddEvent), and a blocked call raises no Lua error, so pcall only
-- guards against real errors. Success is checked afterwards (verifyStatuses).
local function applyStatuses(changes)
    -- A status change may re-sort the list: look each name up again.
    for _, change in ipairs(changes) do
        local index = inviteIndex(change.name)
        if index then pcall(CalendarEventSetStatus, index, change.status) end
    end
end

-- verifyStatuses counts the planned changes the event's invite list now shows.
local function verifyStatuses(changes)
    local done = 0
    for _, change in ipairs(changes) do
        local index = inviteIndex(change.name)
        if index and select(5, CalendarEventGetInvite(index)) == change.status then done = done + 1 end
    end
    return done
end

-- confirmCalendarEvent looks for the added event in the calendar the server
-- sent back, and saves the result (setup.calendar) for the raid lead.
local function countMatches(event)
    CalendarSetAbsMonth(event.month, event.year)
    local count = 0
    for i = 1, CalendarGetNumDayEvents(0, event.day) or 0 do
        local title, hour, minute = CalendarGetDayEvent(0, event.day, i)
        if title == event.title and hour == event.hour and minute == event.minute then count = count + 1 end
    end
    return count
end

-- An older event with the same title and time does not count: one more
-- than before the add must show up.
local function confirmCalendarEvent()
    local check = calendarCheck
    if not check then return end
    if countMatches(check) > check.before then
        calendarCheck = nil
        setup().calendar = { raid = check.raid, title = check.title, confirmed = true, invites = check.invites }
        ns.say(L["The calendar event is in the calendar: confirmed by the server."])
        startCalendarSync("sync")      -- make sure the server has every status
        return
    end
    if GetTime() >= check.deadline then
        calendarCheck = nil
        setup().calendar = { raid = check.raid, title = check.title, confirmed = false, invites = check.invites }
        ns.say(L["The calendar event did not show up in the calendar; check it with the calendar button."])
    end
end

local function setCalendarButton(text)
    calendarButton:SetText(text or L["CALENDAR EVENT"])
end

local function finishCalendarEvent()
    local job = calendarJob
    calendarJob = nil
    setCalendarButton()
    local added = math.max(0, (CalendarEventGetNumInvites() or 0) - job.before)
    applyStatuses((planStatuses()))     -- from the click; SYNC checks them afterwards
    local before = countMatches(job)
    CalendarAddEvent()
    calendarCheck = { before = before, raid = job.raid, title = job.title, year = job.year, month = job.month, day = job.day,
        hour = job.hour, minute = job.minute, invites = added, deadline = GetTime() + CALENDAR_CONFIRM, nextAt = GetTime() + 1 }
    OpenCalendar()      -- asks the server for the calendar, with the new event
    ns.say(string.format(L["Calendar event \"%s\" on %s created with %d invites."], job.title, job.when, added))
    local missing = table.getn(job.names) - added
    if missing > 0 then ns.say(string.format(L["%d characters could not be invited (not found?)."], missing)) end
    if job.left > 0 then ns.say(string.format(L["%d characters not invited: the calendar takes 100 per event."], job.left)) end
end

local function calendarStep(elapsed)
    if calendarCheck and GetTime() >= calendarCheck.nextAt then
        calendarCheck.nextAt = GetTime() + 1
        confirmCalendarEvent()
    end
    local job = calendarJob
    if not job then return end
    job.wait = job.wait - elapsed
    if job.wait > 0 then return end
    if job.next <= table.getn(job.names) then
        job.lastName = job.names[job.next]
        CalendarEventInvite(job.lastName)
        job.next, job.wait, job.lastAt = job.next + 1, CALENDAR_INVITE_DELAY, GetTime()
        setCalendarButton(string.format(L["INVITING %d/%d..."], job.next - 1, table.getn(job.names)))
        return
    end
    if job.ready then return end
    local listed = (CalendarEventGetNumInvites() or 0) - job.before
    if listed >= table.getn(job.names) or GetTime() - job.lastAt >= CALENDAR_SETTLE then
        job.ready = true
        setCalendarButton(string.format(L["CREATE EVENT (%d)"], math.max(0, listed)))
        ns.say(string.format(L["%d invites ready: click CREATE EVENT (or /ledger calendar again) to add the event."], math.max(0, listed)))
    else
        job.wait = 0.2
    end
end

local function createCalendarEvent()
    if ns.testMode then return ns.say(L["not in test mode: end it first (/ledger test off)."]) end   -- FR-RL-041
    if calendarJob and calendarJob.ready then
        finishCalendarEvent()       -- this click or slash command is the key press the client wants
        return
    end
    if calendarJob then
        ns.say(L["The calendar event is still being created."])
        return
    end
    local data = setup()
    local raid = data.raid
    if not raid or table.getn(data.members) == 0 then
        ns.say(L["Read the website's invite list first."])
        return
    end
    if not raid.year then
        ns.say(L["This invite list has no date: export it again on the website."])
        return
    end
    local _, month, day, year = CalendarGetDate()
    local hour, minute = GetGameTime()
    if dateKey(raid.year, raid.month, raid.day, raid.hour, raid.minute) <= dateKey(year, month, day, hour, minute) then
        ns.say(string.format(L["The raid on %s is already over; the calendar only takes future events."],
            string.format("%02d.%02d.%04d %02d:%02d", raid.day, raid.month, raid.year, raid.hour, raid.minute)))
        return
    end
    local title = calendarTitle(raid.name)
    OpenCalendar()      -- the calendar as it is, to tell the new event from older ones
    CalendarCloseEvent()
    CalendarNewEvent()
    CalendarEventSetType(CALENDAR_EVENTTYPE_RAID)
    CalendarEventSetTitle(title)
    CalendarEventSetDescription(string.format(L["Raid #%d - invites from RaidLedger"], raid.id))
    CalendarEventSetDate(raid.month, raid.day, raid.year)
    CalendarEventSetTime(raid.hour, raid.minute)
    local me, names, left = ns.lower(ns.playerName()), {}, 0
    for _, member in ipairs(data.members) do
        if ns.lower(member.name) ~= me then
            if table.getn(names) < CALENDAR_MAX_INVITES - 1 then table.insert(names, member.name) else left = left + 1 end
        end
    end
    calendarJob = { names = names, next = 1, before = CalendarEventGetNumInvites() or 0, lastAt = GetTime(), wait = 0,
        title = title, when = string.format("%02d.%02d. %02d:%02d", raid.day, raid.month, raid.hour, raid.minute), left = left,
        raid = raid.id, year = raid.year, month = raid.month, day = raid.day, hour = raid.hour, minute = raid.minute }
    ns.say(string.format(L["Creating the calendar event: inviting %d characters (about %d seconds)..."], table.getn(names),
        math.ceil(table.getn(names) * CALENDAR_INVITE_DELAY)))
end


---------------------------------------------------------------------------
-- Calendar sync (website ADR 134). SYNC opens the list's existing event,
-- invites whoever on the website list is missing and sets each status from the
-- website list (mayOverwrite). ANSWERS FOR THE WEBSITE reads the event's
-- invites with their answers into the RS2;CAL export for the website's
-- calendar import. Both run step by step: the calendar answers the server's
-- way, a little later, and invites of an existing event go out one by one.
-- Statuses are set only when the raid lead clicks SET STATUSES (n), then
-- checked: the client may block calendar changes that do not come from a click.
---------------------------------------------------------------------------
local SYNC_FIND = 8        -- seconds to wait for the calendar and the event
local SYNC_READ = 1.5      -- let the opened event's invite list arrive
local SYNC_STATUS_DELAY = 0.2
local SYNC_VERIFY = 2      -- let the server answer the status changes
local calendarSync         -- { mode, phase, raid, title, deadline, wait, queue, changes, ... }

local function calendarInfoText(text)
    calendarInfo:SetText(text)
end

local function stopSync(message)
    calendarSync = nil
    calendarSyncButton:SetText(L["SYNC"])
    if message then
        ns.say(message)
        calendarInfoText(message)
    end
end

local function findEventIndex(sync)
    CalendarSetAbsMonth(sync.raid.month, sync.raid.year)
    local found
    for i = 1, CalendarGetNumDayEvents(0, sync.raid.day) or 0 do
        local title, hour, minute = CalendarGetDayEvent(0, sync.raid.day, i)
        if title == sync.title and hour == sync.raid.hour and minute == sync.raid.minute then found = i end
    end
    return found
end

local function listedInvites()
    local listed = {}
    for i = 1, CalendarEventGetNumInvites() or 0 do
        local name, _, _, _, status = CalendarEventGetInvite(i)
        if name then listed[ns.lower(name)] = { index = i, name = name, status = status } end
    end
    return listed
end

-- buildCalendarExport lists every invite of the open event with its answer.
local function buildCalendarExport(raidID)
    local lines = { table.concat({ FORMAT, "CAL", tostring(raidID), ns.field(ns.playerName()), tostring(time()) }, ";") }
    local rows = {}
    for _, invite in pairs(listedInvites()) do table.insert(rows, invite) end
    table.sort(rows, function(a, b) return ns.lower(a.name) < ns.lower(b.name) end)
    for _, invite in ipairs(rows) do
        table.insert(lines, table.concat({ ns.field(invite.name), CAL_NAMES[invite.status] or "invited" }, ";"))
    end
    return table.concat(lines, "\n"), table.getn(rows)
end

local function showCalendarExport(sync)
    local text, count = buildCalendarExport(sync.raid.id)
    attendanceHeading:SetText(L["ANSWERS FOR THE WEBSITE"])
    rosterText.generated = text
    rosterText:SetText(text)
    rosterText:SetFocus()
    rosterText:HighlightText()
    local answers = { accepted = 0, declined = 0 }
    for _, invite in pairs(listedInvites()) do
        if invite.status == CAL.accepted or invite.status == CAL.signedup then answers.accepted = answers.accepted + 1 end
        if invite.status == CAL.declined or invite.status == CAL.out then answers.declined = answers.declined + 1 end
    end
    stopSync(string.format(L["%d invites, %d accepted, %d declined: Ctrl+C and paste into the website's calendar import."],
        count, answers.accepted, answers.declined))
    ns.setStatus(L["Calendar answers selected: press Ctrl+C and paste them into the raid website's calendar import."])
end

-- After opening: export, or queue the missing invites.
local function startSyncInvites(sync)
    if CalendarEventCanEdit and not CalendarEventCanEdit() then
        stopSync(L["You may not change this calendar event: ask its creator to make you a moderator."])
        return
    end
    local listed, me = listedInvites(), ns.lower(ns.playerName())
    local total = CalendarEventGetNumInvites() or 0
    sync.queue = {}
    for _, member in ipairs(setup().members) do
        local key = ns.lower(member.name)
        if key ~= me and not member.extra and not listed[key] then
            if total + table.getn(sync.queue) < CALENDAR_MAX_INVITES then
                table.insert(sync.queue, member.name)
            else
                sync.left = (sync.left or 0) + 1
            end
        end
    end
    sync.invited, sync.phase, sync.wait = table.getn(sync.queue), "invite", 0
end

-- syncNotes adds who refused in game and who did not fit into the event.
local function syncNotes(sync, message)
    if table.getn(sync.refused or {}) > 0 then
        message = message .. " " .. string.format(L["Declined in game: %s (export the answers for the website)."], table.concat(sync.refused, ", "))
    end
    if (sync.left or 0) > 0 then
        message = message .. " " .. string.format(L["%d characters not invited: the calendar takes 100 per event."], sync.left)
    end
    return message
end

-- planSync ends the invites: without changes SYNC is done, otherwise it
-- waits for the raid lead's click on SET STATUSES (n).
local function planSync(sync)
    sync.changes, sync.refused = planStatuses()
    local count = table.getn(sync.changes)
    if count == 0 then
        stopSync(syncNotes(sync, string.format(L["Calendar synced: %d invited, no status to set."], sync.invited or 0)))
        return
    end
    sync.phase = "ready"
    calendarSyncButton:SetText(string.format(L["SET STATUSES (%d)"], count))
    local message = string.format(L["%d invited. Click SET STATUSES (%d) to set the statuses in the calendar event."], sync.invited or 0, count)
    ns.say(message)
    calendarInfoText(message)
end

-- setSyncStatuses runs from the click on SET STATUSES (n).
local function setSyncStatuses(sync)
    if CalendarGetEventInfo() ~= sync.title then
        stopSync(L["The calendar event is no longer open: click SYNC again."])
        return
    end
    -- "verify" first: the client reports a blocked call while it is made.
    sync.blocked, sync.phase, sync.wait = false, "verify", SYNC_VERIFY
    applyStatuses(sync.changes)
    calendarSyncButton:SetText(L["SYNCING..."])
    calendarInfoText(L["Checking the statuses..."])
end

local function verifySync(sync)
    local count = table.getn(sync.changes)
    local done = verifyStatuses(sync.changes)
    local message = string.format(L["Calendar synced: %d invited, %d of %d statuses set."], sync.invited or 0, done, count)
    if sync.blocked then
        message = message .. " " .. L["The game client blocked setting statuses: set them by hand in the calendar."]
    elseif done < count then
        message = message .. " " .. L["Check the missing ones in the calendar and set them by hand if needed."]
    end
    stopSync(syncNotes(sync, message))
end

local function syncStep(elapsed)
    local sync = calendarSync
    if not sync then return end
    sync.wait = sync.wait - elapsed
    if sync.wait > 0 then return end
    local now = GetTime()
    if sync.phase == "find" then
        local index = findEventIndex(sync)
        if index then
            sync.opened = false
            CalendarOpenEvent(0, sync.raid.day, index)
            sync.phase, sync.deadline, sync.wait = "open", now + SYNC_FIND, 0.5
        elseif now >= sync.deadline then
            stopSync(L["No calendar event for this list found: create it with CALENDAR EVENT first."])
        else
            sync.wait = 0.5
        end
    elseif sync.phase == "open" then
        if sync.opened or CalendarGetEventInfo() == sync.title then
            sync.phase, sync.wait = "read", SYNC_READ
        elseif now >= sync.deadline then
            stopSync(L["The calendar event did not open; try again."])
        else
            sync.wait = 0.3
        end
    elseif sync.phase == "read" then
        if sync.mode == "export" then
            showCalendarExport(sync)
        else
            startSyncInvites(sync)
        end
    elseif sync.phase == "invite" then
        local name = table.remove(sync.queue, 1)
        if name then
            sync.lastName = name   -- before the call: a refusal may arrive while it runs
            CalendarEventInvite(name)
            sync.wait, sync.lastAt = CALENDAR_INVITE_DELAY, now
            calendarInfoText(string.format(L["Inviting %s..."], name))
        else
            sync.phase, sync.wait = "status", sync.invited > 0 and CALENDAR_SETTLE or SYNC_STATUS_DELAY
        end
    elseif sync.phase == "status" then
        planSync(sync)
    elseif sync.phase == "verify" then
        verifySync(sync)
    end
end

-- startCalendarSync runs SYNC (mode "sync") or the answers export ("export").
startCalendarSync = function(mode)
    if ns.testMode then return ns.say(L["not in test mode: end it first (/ledger test off)."]) end   -- FR-RL-041
    if calendarSync and calendarSync.phase == "ready" then
        stopSync()      -- a new run replaces statuses still waiting for the click
    end
    if calendarSync then
        ns.say(L["The calendar is still being synced."])
        return
    end
    if calendarJob then
        ns.say(L["The calendar event is still being created."])
        return
    end
    local data = setup()
    local raid = data.raid
    if not raid or table.getn(data.members) == 0 then
        ns.say(L["Read the website's invite list first."])
        return
    end
    if not raid.year then
        ns.say(L["This invite list has no date: export it again on the website."])
        return
    end
    OpenCalendar()
    calendarSync = { mode = mode, phase = "find", raid = raid, title = calendarTitle(raid.name),
        deadline = GetTime() + SYNC_FIND, wait = 0.5 }
    calendarSyncButton:SetText(L["SYNCING..."])
    calendarInfoText(L["Looking for the calendar event..."])
end

-- inviteThrottled puts an invite the client refused as too soon (see
-- CALENDAR_INVITE_DELAY) back into its queue, at most CALENDAR_INVITE_RETRIES
-- times per character; other calendar errors (unknown character, ...) keep
-- their old handling.
local function inviteThrottled(message)
    if not CALENDAR_ERROR_INVITE_THROTTLED or message ~= CALENDAR_ERROR_INVITE_THROTTLED then return end
    local job, sync = calendarJob, calendarSync
    if job and not job.ready and job.lastName and job.next > 1 and job.names[job.next - 1] == job.lastName then
        job.retries = job.retries or {}
        local tries = (job.retries[job.lastName] or 0) + 1
        if tries <= CALENDAR_INVITE_RETRIES then
            job.retries[job.lastName] = tries
            job.next, job.wait, job.lastAt = job.next - 1, CALENDAR_INVITE_DELAY, GetTime()
        end
    elseif sync and sync.lastName and (sync.phase == "invite" or sync.phase == "status") then
        sync.retries = sync.retries or {}
        local tries = (sync.retries[sync.lastName] or 0) + 1
        if tries <= CALENDAR_INVITE_RETRIES then
            sync.retries[sync.lastName] = tries
            table.insert(sync.queue, 1, sync.lastName)
            sync.phase, sync.wait, sync.lastName = "invite", CALENDAR_INVITE_DELAY, nil
        end
    end
end

---------------------------------------------------------------------------
-- Buttons, events, commands
---------------------------------------------------------------------------
ns.updateRaidPanel = updatePanel
-- Opening the tab loads the saved invite list into the box.
raidTab.view = function() inviteText:SetText(setup().text or "") end
panel:SetScript("OnHide", function()
    inviteText:ClearFocus()
    rosterText:ClearFocus()
    whisperBox:ClearFocus()
end)
local function showPanel() ns.ui.show("raid") end
inviteText:SetScript("OnTextChanged", function(self) setup().text = self:GetText() end)
readButton:SetScript("OnClick", readInvites)
inviteButton:SetScript("OnClick", function() startInvites(false) end)
retryButton:SetScript("OnClick", function() startInvites(true) end)
benchButton:SetScript("OnClick", function()
    local data = setup()
    data.includeBench = not data.includeBench or nil
    for _, member in ipairs(data.members) do
        if member.bench and member.status == "bench" and data.includeBench then member.status = "open" end
        if member.bench and member.status == "open" and not data.includeBench then member.status = "bench" end
    end
    updatePanel()
end)
-- One click each: OFF -> LIST -> ALL -> OFF.
whisperButton:SetScript("OnClick", function()
    local data = setup()
    setWhisperMode(not data.whisperInvites and "list" or not data.whisperOpen and "open" or "off")
end)
whisperBox:SetScript("OnTextChanged", function(self)
    local word = ns.trim(self:GetText() or "")
    setup().whisperWord = word ~= "" and word or nil
end)
whisperBox:SetScript("OnEnterPressed", function(self) self:ClearFocus() end)
whisperBox:SetScript("OnEscapePressed", function(self) self:ClearFocus() end)
whisperBox:SetScript("OnEditFocusLost", updatePanel)
attendanceButton:SetScript("OnClick", exportAttendance)
sortButton:SetScript("OnClick", sortGroups)
calendarButton:SetScript("OnClick", createCalendarEvent)
calendarSyncButton:SetScript("OnClick", function()
    if calendarSync and calendarSync.phase == "ready" then
        setSyncStatuses(calendarSync)
    else
        startCalendarSync("sync")
    end
end)
calendarExportButton:SetScript("OnClick", function() startCalendarSync("export") end)

-- System messages tell what became of an invite.
local function buildPatterns()
    patterns = {}
    for _, entry in ipairs({
        { ERR_BAD_PLAYER_NAME_S, "notfound" }, { ERR_ALREADY_IN_GROUP_S, "othergroup" },
        { ERR_DECLINE_GROUP_S, "declined" }, { ERR_JOINED_GROUP_S, "joined" },
        { ERR_RAID_MEMBER_ADDED_S, "joined" }, { ERR_INVITE_PLAYER_S, "invited" },
    }) do
        local pattern = ns.patternFromFormat(entry[1])
        if pattern then table.insert(patterns, { pattern = pattern, status = entry[2] }) end
    end
end

local function onSystemMessage(message)
    if not patterns then buildPatterns() end
    for _, entry in ipairs(patterns) do
        local name = string.match(message or "", entry.pattern)
        if name then
            name = string.match(name, "|Hplayer:([^:|]+)") or name   -- linked names
            for _, member in ipairs(setup().members) do
                if ns.lower(member.name) == ns.lower(name) then
                    -- The invite confirmation keeps the time the invite was sent.
                    if entry.status ~= "invited" or member.status ~= "invited" then member.status = entry.status end
                    updatePanel()
                end
            end
            return
        end
    end
end

local function currentMasterLooterName()
    local method, partyMaster, raidMaster = GetLootMethod()
    if method ~= "master" then return end
    if (GetNumRaidMembers() or 0) > 0 and raidMaster then return UnitName("raid" .. raidMaster) end
    if (GetNumPartyMembers() or 0) > 0 and partyMaster ~= nil then
        return UnitName(partyMaster == 0 and "player" or "party" .. partyMaster)
    end
end
ns.masterLooterName = currentMasterLooterName   -- TELL THE RAID (FR-RL-071)

---------------------------------------------------------------------------
-- Loot method button (FR-RL-019, FR-RL-021): the leader's reminder and
-- one-click switch, shown only while the method does not fit: master loot in
-- a boss fight, anything else outside one.
---------------------------------------------------------------------------
local lootButton = ns.flatButton(UIParent, L["LOOT: GROUP"], 240, "RaidLedgerLootMethod")
lootButton:SetHeight(22)
lootButton:SetPoint("TOP", UIParent, "TOP", 0, -60)
lootButton:SetMovable(true)
lootButton:SetClampedToScreen(true)
lootButton:RegisterForDrag("LeftButton")
lootButton:SetScript("OnDragStart", function(self) self:StartMoving() end)
lootButton:SetScript("OnDragStop", function(self) self:StopMovingOrSizing() end)
lootButton:Hide()
local inBossFight, lootForced
-- After a boss fight in an instance the button stays quiet about master loot
-- while the boss is looted: until the next fight starts, at most LOOT_QUIET
-- seconds (raid feedback 2026-12-04). In a trash fight it shows again.
local LOOT_QUIET = 300
local bossFightEndedAt

local function isGroupLeader()
    if (GetNumRaidMembers() or 0) > 0 then return IsRaidLeader() end
    return (GetNumPartyMembers() or 0) > 0 and IsPartyLeader("player")
end

-- A boss fight is a boss unit, or combat while the player or a group member
-- targets a boss. It lasts until combat ends, so turning to an add keeps it.
local function isBoss(unit)
    if ns.isBossUnit then return ns.isBossUnit(unit) end
    return UnitClassification(unit) == "worldboss"
end

local function bossTargeted()
    if isBoss("target") then return true end
    local prefix, count = "raid", GetNumRaidMembers() or 0
    if count == 0 then prefix, count = "party", GetNumPartyMembers() or 0 end
    for i = 1, count do
        if isBoss(prefix .. i .. "target") then return true end
    end
    return false
end

local function readBossFight()
    local was = inBossFight
    local inCombat = UnitAffectingCombat("player")
    if inCombat then bossFightEndedAt = nil end
    for i = 1, 4 do
        if UnitExists("boss" .. i) then
            inBossFight = true
            return
        end
    end
    if not inCombat then
        inBossFight = false
        if was and IsInInstance() then bossFightEndedAt = GetTime() end
    elseif bossTargeted() then
        inBossFight = true
    end
end

-- lootQuiet: a boss fight ended a moment ago and no new fight has started.
local function lootQuiet()
    if bossFightEndedAt and GetTime() - bossFightEndedAt >= LOOT_QUIET then bossFightEndedAt = nil end
    return bossFightEndedAt ~= nil
end

local LOOT_TEXTS = { group = L["LOOT: GROUP"], master = L["LOOT: MASTER"] }
local LOOT_CHANGES = {
    group = L["! LOOT: GROUP > MASTER"], master = L["! LOOT: MASTER > GROUP"], other = L["! LOOT: OTHER > MASTER"],
}

-- The button shows only while the method does not fit. Its text and
-- its hiding come from the client, so it never claims a change the server
-- refused.
local function updateLootButton()
    readBossFight()
    local method = GetLootMethod()
    local wrong = IsInInstance() and (inBossFight and method ~= "master"
        or not inBossFight and method == "master" and not lootQuiet())
    if ns.ensureDatabase().lootButtonHidden or not isGroupLeader() or not (wrong or lootForced) then
        lootButton:Hide()
        return
    end
    if wrong then
        lootButton:SetText(LOOT_CHANGES[method] or LOOT_CHANGES.other)
        lootButton:SetBackdropColor(0.55, 0.10, 0.08, 0.98)
    else
        local master = method == "master" and currentMasterLooterName()
        lootButton:SetText((master and not ns.isPlayer(master)) and string.format(L["LOOT: MASTER (%s)"], master)
            or LOOT_TEXTS[method] or L["LOOT: OTHER"])
        local c = lootButton.baseColor
        lootButton:SetBackdropColor(c[1], c[2], c[3], 0.98)
    end
    lootButton:Show()
end

-- The master looter is named: the client reads the argument as a player name,
-- so "player" would not work (live run 62c8ab7d3742).
lootButton:SetScript("OnClick", function()
    if GetLootMethod() == "master" then
        SetLootMethod("group")
    else
        SetLootMethod("master", UnitName("player"))
    end
end)

local events = CreateFrame("Frame")
events:RegisterEvent("PLAYER_LOGIN")
events:RegisterEvent("CHAT_MSG_SYSTEM")
events:RegisterEvent("RAID_ROSTER_UPDATE")
events:RegisterEvent("PARTY_MEMBERS_CHANGED")
events:RegisterEvent("CALENDAR_OPEN_EVENT")
events:RegisterEvent("ADDON_ACTION_BLOCKED")
events:RegisterEvent("ADDON_ACTION_FORBIDDEN")
events:RegisterEvent("CALENDAR_UPDATE_ERROR")
events:RegisterEvent("PARTY_LOOT_METHOD_CHANGED")
events:RegisterEvent("PARTY_LEADER_CHANGED")
events:RegisterEvent("PLAYER_ENTERING_WORLD")
events:RegisterEvent("PLAYER_TARGET_CHANGED")
events:RegisterEvent("PLAYER_REGEN_ENABLED")
events:RegisterEvent("PLAYER_REGEN_DISABLED")
events:RegisterEvent("UNIT_TARGET")
events:RegisterEvent("INSTANCE_ENCOUNTER_ENGAGE_UNIT")
events:RegisterEvent("CHAT_MSG_WHISPER")
events:SetScript("OnEvent", function(_, event, ...)
    if event == "PLAYER_LOGIN" then
        setup()
        updatePanel()
        updateLootButton()
        if ForgeTestBridge and ForgeTestBridge.RegisterFrame then
            ForgeTestBridge:RegisterFrame("RaidLedgerRaidButton", raidButton)
            ForgeTestBridge:RegisterFrame("RaidLedgerRaidPanel", panel)
            ForgeTestBridge:RegisterFrame("RaidLedgerInviteText", inviteText)
            ForgeTestBridge:RegisterFrame("RaidLedgerRead", readButton)
            ForgeTestBridge:RegisterFrame("RaidLedgerInviteAll", inviteButton)
            ForgeTestBridge:RegisterFrame("RaidLedgerCalendar", calendarButton)
            ForgeTestBridge:RegisterFrame("RaidLedgerCalendarSync", calendarSyncButton)
            ForgeTestBridge:RegisterFrame("RaidLedgerCalendarExport", calendarExportButton)
            ForgeTestBridge:RegisterFrame("RaidLedgerAttendance", attendanceButton)
            ForgeTestBridge:RegisterFrame("RaidLedgerRosterText", rosterText)
            ForgeTestBridge:RegisterFrame("RaidLedgerRaidStatus", listHeading)
            ForgeTestBridge:RegisterFrame("RaidLedgerRaidMember1", memberRows[1].state)
            ForgeTestBridge:RegisterFrame("RaidLedgerLootMethod", lootButton)
        end
    elseif event == "CHAT_MSG_SYSTEM" then
        onSystemMessage(...)
    elseif event == "CALENDAR_OPEN_EVENT" then
        if calendarSync and calendarSync.phase == "open" then calendarSync.opened = true end
    elseif event == "ADDON_ACTION_BLOCKED" or event == "ADDON_ACTION_FORBIDDEN" then
        -- (addon, function): the client refused a protected call (see applyStatuses).
        local _, blockedFunction = ...
        if calendarSync and calendarSync.phase == "verify" and tostring(blockedFunction or ""):find("CalendarEventSetStatus", 1, true) then
            calendarSync.blocked = true
        end
    elseif event == "CALENDAR_UPDATE_ERROR" then
        inviteThrottled(...)
    elseif event == "CHAT_MSG_WHISPER" then
        onWhisper(...)
    elseif event == "PARTY_LOOT_METHOD_CHANGED" or event == "PARTY_LEADER_CHANGED"
        or event == "PLAYER_ENTERING_WORLD" or event == "PLAYER_TARGET_CHANGED"
        or event == "PLAYER_REGEN_ENABLED" or event == "PLAYER_REGEN_DISABLED"
        or event == "INSTANCE_ENCOUNTER_ENGAGE_UNIT" then
        updateLootButton()
    elseif event == "UNIT_TARGET" then
        if UnitAffectingCombat("player") then updateLootButton() end
    else
        updateGroupStatus()
        updateLootButton()
    end
end)
events:SetScript("OnUpdate", function(_, elapsed)
    calendarStep(elapsed)
    syncStep(elapsed)
    if bossFightEndedAt and GetTime() - bossFightEndedAt >= LOOT_QUIET then updateLootButton() end
    if not inviting then return end
    inviteDelay = inviteDelay - elapsed
    if inviteDelay <= 0 then inviteStep() end
end)

-- Tooltips on every control (raid feedback 2026-10-19).
ns.tip(raidButton, L["Raid setup: the website's invite list, invites, raid groups and attendance"])
ns.tip(inviteText, L["Paste the website's invite list here (Ctrl+V), then READ"])
ns.tip(readButton, L["Read the pasted invite list"])
ns.tip(inviteButton, L["Invite everyone on the list who is not in the raid yet"])
ns.tip(retryButton, L["Invite again whoever was offline, declined or did not answer"])
ns.tip(benchButton, L["Also invite the players the website put on the bench"])
ns.tip(calendarButton, L["Create a calendar raid event for the list's date and time, everyone on it invited"])
ns.tip(whisperButton, L["Whisper invites: OFF, LIST (players on the invite list) or ALL (everyone who whispers the word in the box)"])
ns.tip(whisperBox, L["The word players whisper you for an invite (empty: inv)"])
ns.tip(lootButton, L["Click to switch between master loot and group loot; drag to move"])
ns.tip(attendanceButton, L["Who was in the raid, for the website's roster import"])
ns.tip(rosterText, L["Ctrl+C copies the text; paste it into the website"])
ns.tip(sortButton, L["Sort the raid groups: tanks, healers, then the rest"])
ns.tip(calendarSyncButton, L["Invite the missing and set every status in the existing calendar event from the website list"])
ns.tip(calendarExportButton, L["Who answered what in the calendar event, for the website's calendar import"])

local commands, help = {}, {}   -- registered at the end (FR-RL-060)
commands.setup = function() showPanel(true) end
commands.invite = function(rest) startInvites(ns.lower(rest) == "missing") end
commands.groups = sortGroups
commands.lootbutton = function(rest)
    rest = ns.lower(ns.trim(rest or ""))
    if rest == "show" then
        lootForced = true
    elseif rest == "on" or rest == "off" then
        lootForced = nil
        ns.ensureDatabase().lootButtonHidden = rest == "off" or nil
    else
        ns.say(L["usage: /ledger lootbutton on|off|show"])
        return
    end
    updateLootButton()
    ns.refreshOptions()
end
commands.calendar = function(rest)
    rest = ns.lower(ns.trim(rest or ""))
    if rest == "sync" then
        startCalendarSync("sync")
    elseif rest == "export" then
        showPanel(true)
        startCalendarSync("export")
    else
        createCalendarEvent()
    end
end
commands.whisper = function(rest)
    local command, word = ns.trim(rest or ""):match("^(%S*)%s*(.-)$")
    command = ns.lower(command or "")
    if command == "off" or command == "list" or command == "open" then
        setWhisperMode(command)
        ns.say(whisperButton:GetText())
    elseif command == "word" and ns.trim(word) ~= "" then
        setup().whisperWord = ns.trim(word)
        whisperBox:ClearFocus()
        whisperBox:SetText(setup().whisperWord)
        updatePanel()
        ns.say(string.format(L["whisper word: %s"], whisperWord()))
    else
        ns.say(L["usage: /ledger whisper off|list|open  or  /ledger whisper word <word>"])
    end
end
commands.attendance = function()
    showPanel(true)
    exportAttendance()
end
table.insert(help, L["/ledger setup - invites, groups and attendance (RAID button)"])
table.insert(help, L["/ledger invite [missing] - invite the website's list (or retry the missing)"])
table.insert(help, L["/ledger groups - sort raid groups: tanks, healers, the rest"])
table.insert(help, L["/ledger calendar - calendar raid event from the invite list, everyone on it invited"])
table.insert(help, L["/ledger calendar sync - invite the missing and set statuses in the existing calendar event"])
table.insert(help, L["/ledger calendar export - the calendar answers for the website"])
table.insert(help, L["/ledger attendance - export who was in the raid for the website"])
table.insert(help, L["/ledger lootbutton on|off|show - the loot method button"])
table.insert(help, L["/ledger whisper off|list|open, /ledger whisper word <word> - whisper invites"])

RaidLedger:RegisterModule("RaidSetup", { commands = commands, help = help })   -- FR-RL-060
