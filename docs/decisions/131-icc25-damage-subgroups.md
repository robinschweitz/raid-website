# ADR 131: ICC-25 damage subgroups and replacement compatibility

Status: Accepted

## Context

The ICC-25 roster has four separate operational groups: Tanks, Heiler, melee damage (MDD) and ranged damage (RDD). The raid's damage split is not fixed to one ratio. The owner uses these common 25-player compositions:

- 2 Tanks, 5 Heiler, 8 MDD, 10 RDD;
- 2 Tanks, 4 Heiler, 9 MDD, 10 RDD;
- 2 Tanks, 4 Heiler, 8 MDD, 11 RDD.

A generic DD role is not sufficient for replacement selection: a ranged damage character must not be suggested for a melee seat, or vice versa.

## Decision

The roster board always renders separate Tanks, Heiler, MDD and RDD groups, plus a clearly labelled unknown group when class/spec data cannot be classified safely. MDD/RDD classification uses the stored WotLK 3.3.5a class and specialization:

- **MDD:** Death Knight damage specs, Warrior damage specs, Retribution Paladin, Rogue specs, Feral Cat Druid, Enhancement Shaman.
- **RDD:** Hunter, Mage, Warlock, Shadow Priest, Balance Druid, Elemental Shaman.

Tank and healing roles remain their own groups. Unknown or incomplete damage specs are not silently assigned to MDD or RDD.

The raid roster is displayed dynamically from the actual attendance rows. It MUST NOT enforce one fixed MDD/RDD split. The three owner-defined compositions above are selectable presets in the isolated demo, and all sum to 25 active players.

When a raid seat is selected for replacement, the server derives its MDD/RDD subgroup from the target's stored class/spec. Candidate search filters every source (bench, open signup and manual directory) to the same subgroup. Request creation, candidate acceptance, NEXT selection and manual assignment revalidate the same subgroup in the write transaction. The client cannot override this rule.

## Consequences

- Raidlead sees MDD and RDD as separate groups, and counts reflect the actual roster.
- A vacant MDD seat only receives MDD candidates; a vacant RDD seat only receives RDD candidates.
- The same rule is enforced server-side even if a client modifies the request.
- Unclassifiable specs fail closed and need their character data corrected instead of receiving a potentially wrong recommendation.
- No migration is required: classification derives from the existing attendance class/spec snapshot.
