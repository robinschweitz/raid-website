# ADR 128: WotLK 3.3.5a raid-effect coverage

Status: Accepted

## Context

A replacement candidate should be useful not only because the class and role fit, but also because the character may add a raid buff or debuff that the remaining non-bench roster does not currently provide. WotLK 3.3.5a effects often have equivalent providers and do not stack within their category. Counting providers by class name would therefore overstate coverage.

## Decision

Candidate coverage is derived from the character's class and selected specialization. It is a statement about potential capability only. The website does not inspect talents, glyphs, pet presence, chosen totems, active auras, encounter uptime or the player's current build.

The search computes the effect groups of every non-bench roster row except the seat being replaced. The candidate's groups are compared against that set. A group already supplied by any remaining roster member adds nothing. Each previously uncovered group counts once, regardless of how many equivalent providers the candidate can supply.

The initial catalog uses stable group keys for:

- primary statistics, strength/agility, stamina, maximum health, spirit and intellect;
- flat and percentage attack power;
- physical critical strike, spell critical strike, melee haste and spell haste;
- spell power, spell damage, raid damage and replenishment;
- mana regeneration and raid damage reduction;
- major and minor armor reduction, physical damage taken and bleed damage taken;
- target attack-power reduction, attack-speed slow and healing reduction;
- target spell damage taken, spell hit, spell critical strike and cast-speed slow.

Equivalent providers share a group key. Coverage is a ranking signal after role and fit stage, and before recent-attendance fairness. It never makes an incompatible role or class/spec fit outrank a compatible earlier stage.

## Consequences

- Candidate results explain the effects the class/spec may provide and which groups are new to the raid.
- The result is a potential-effect comparison, not a live buff checker.
- The catalog can be corrected as WotLK 3.3.5a equivalence evidence improves without changing request lifecycle semantics.
- Class/spec coverage and current roster state are read-only; they do not alter signup, attendance, EP or audit data.

The initial equivalence mapping is cross-checked against the WotLK 3.3.5a raid-effect overview at [WotLK Helper](https://wotlkhelper.com/category/other_guides/raid-buffs-and-debuffs-in-wotlk-335a), with [Icy Veins](https://www.icy-veins.com/wotlk-classic/raid-buffs-and-debuffs) and [Wowhead](https://www.wowhead.com/wotlk/guide/raids/buffs-and-debuffs) as independent cross-checks. The mapping deliberately favours conservative group keys over trying to represent every spell rank or talent condition.
