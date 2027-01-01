# 131 – Schadensgruppe bei der Ersatzsuche bevorzugen

Owner 2026-12-31. Ergänzt ADR 129.

## Kontext

Für einen Nahkampfplatz passt meist ein Nahkämpfer besser als ein Fernkämpfer. Eine feste Trennung
würde das Raidteam aber blockieren, wenn sich in der eigenen Gruppe niemand findet.

## Entscheidung

Die Ersatzsuche zeigt bei Schadensplätzen zuerst Kandidaten derselben Gruppe (Nahkampf oder
Fernkampf). Kandidaten der anderen Gruppe stehen darunter, tragen einen Hinweis und bleiben
anfragbar (FR-13.17). Der Server lehnt sie nicht ab.

Die Gruppe folgt aus Klasse und Spec wie in der Aufstellung (FR-13.9). Druiden und Schamanen werden
nach ihrer Spec eingeordnet. Hat der Platz keine erkennbare Gruppe, gibt es keine Bevorzugung.

## Folgen

- Eine Raidgröße oder ein festes Verhältnis von Nahkampf zu Fernkampf gibt das System nicht vor.
- Es ist keine Migration nötig; die Gruppe wird bei jeder Suche berechnet.
