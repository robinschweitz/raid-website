# 130 – Einzelaktionen statt Sammelrechte

Owner 2026-11-26, Umrechnung bestätigt 2026-12-13. Ergänzt ADR 122 und 124.

## Entscheidung

Getrennte fachliche Aktionen erhalten eigene Rechte (FR-1.15). Ein Raidassistent kann zum Beispiel
Loot vergeben dürfen, ohne Loot zurückziehen zu dürfen. Kontorechte, Serienregeln (ADR 124) und
Vertretungen für einen Termin arbeiten mit denselben Einzelaktionen.

Die vier bisherigen Aufgabengruppen bleiben als Überschriften in der Oberfläche. Ihre Bits behalten
je eine Aktion: 1 Absagen für andere eintragen, 2 Absagenotizen lesen, 4 Loot vergeben,
8 Raid bearbeiten und Serie planen.

Migration 093 rechnet gespeicherte Kontorechte und Vertretungen um: Jede Gruppe wird genau zu den
Aktionen, deren Routen sie vorher geprüft hat (`raidpermission.GroupRoster`, `GroupLootEP`,
`GroupPlanning`). Damit wird kein bestehendes Recht erweitert und keines entzogen. Der Rückweg der
Migration behält eine Gruppe nur, wenn alle ihre Aktionen erlaubt sind.

Eine neue Staff-Route unter `/api/v1/raids/{id}` braucht einen Eintrag in `raidOperations`; ohne ihn
ist sie für Raidassistenten und Raidleiter gesperrt.

Die Zentrale dient der Vergabe und benötigt keine aufklappbare Begründungstabelle. Bestehende
Rollengrenzen für Konto- und Sicherheitsverwaltung werden durch Raidrechte nicht aufgehoben (OQ-18).
