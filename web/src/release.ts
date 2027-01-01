export const appVersion = '1.0.115'

export const changelog = [
  {
    version: appVersion,
    title: 'Raidserien laufen nach Absagen weiter',
    changes: [
      'Wird ein Raid einer Serie abgesagt, legt die Website dafür den nächsten Termin an. Die Serie läuft nicht mehr leer.',
      'Admins beenden eine Raidserie jetzt beim Bearbeiten mit „Serie beendet“ und können sie dort auch fortsetzen.',
    ],
  },
  {
    version: '1.0.114',
    title: 'Loot-Import: Fokus und freie BoE-Würfe',
    changes: [
      'Der Loot-Import liest jetzt Fokus-Würfe (101–200) aus RaidLedger. Sie zählen als Main-Spec und kosten keine EP.',
      'Freie BoE-Würfe werden als BoE übernommen.',
    ],
  },
  {
    version: '1.0.113',
    title: 'Loot-Import: Weiheabzeichen und Raid-ID',
    changes: [
      'Weiheabzeichen, die im Spiel für Main-Spec vergeben wurden, bleiben beim Loot-Import Main-Spec.',
      'Die Raid-ID im Addon-Export spielt beim Import von Loot und Aufstellung keine Rolle mehr. Es zählt der Raid, den du geöffnet hast.',
    ],
  },
  {
    version: '1.0.112',
    title: 'Herkunft der Raidrechte',
    changes: [
      'Die Rechteansicht zeigt jetzt pro Raid und pro Spieler auch, woher ein Recht kommt: Kontorolle, Kontorechte, Serienregel oder Vertretung.',
    ],
  },
  {
    version: '1.0.111',
    title: 'EP in der Aufstellung und Suche im EP-Stand',
    changes: [
      'In der Raidaufstellung steht neben jedem Spieler sein aktueller EP-Stand im Topf des Raids.',
      'Der EP-Stand hat eine Suche. Angemeldet findest du Spieler nach Spielername und nach Charaktername.',
    ],
  },
  {
    version: '1.0.110',
    title: 'Ein Platz pro Spieler und Vorbereitung für den Spielkalender',
    changes: [
      'Die Website ist für den Abgleich mit dem Spielkalender vorbereitet. Nutzbar wird er, sobald eine RaidLedger-Version ihn unterstützt.',
      'Neu im Raid unter „Aufstellung“: „Antworten aus dem Spielkalender“. Zusagen aus dem Spiel werden zu offenen Anmeldungen, Absagen zu „kann nicht“. Erst kommt eine Vorschau, dann übernimmst du die Auswahl.',
      'Die Einladungsliste kann auf Wunsch auch Angemeldete, Unsichere und Absagen enthalten.',
      'Ein Spieler kann nicht mehr aus Versehen mit zwei Charakteren in derselben Aufstellung stehen, auch nicht auf der Ersatzbank. Die Seite nennt den Charakter, der schon drin ist.',
    ],
  },
  {
    version: '1.0.109',
    title: 'Eigenen GearScore setzen',
    changes: [
      'Im Charakterprofil kannst du neben den Specs jetzt auch den GearScore deines eigenen Charakters eintragen.',
      'Lädst du danach das Rising-Gods-Profil neu und der Wert weicht ab, fragt die Seite, ob dein Wert bleiben oder der Profilwert gelten soll. Bis du wählst, ändert sich nichts.',
    ],
  },
  {
    version: '1.0.108',
    title: 'Addon-Lootimport auch für archivierte Raids',
    changes: [
      'Der Loot-Export aus RaidLedger lässt sich jetzt auch in einen abgeschlossenen oder schon archivierten Raid importieren. Bei archivierten Raids ist eine Begründung nötig.',
      'Wer dabei Main-Spec-Loot bekommt, verliert die EP des Raidabschlusses wieder; die Korrektur wird automatisch gebucht. Reichen die EP nicht, zeigt die Seite vorher eine Warnung.',
    ],
  },
  {
    version: '1.0.107',
    title: 'Charakterliste im Spielerprofil zuerst',
    changes: [
      'Im Profil-Reiter „Charaktere“ steht jetzt zuerst die Liste. Hinzufügen und Beanspruchen sind darunter einklappbar, die Dublettenbereinigung für Admins liegt unter „Verwaltung“.',
    ],
  },
  {
    version: '1.0.106',
    title: 'Anleitung für Nachrichten auf Handy und PC',
    changes: [
      'Die Anleitung hat ein neues Kapitel „Nachrichten aufs Handy und am PC“ mit Bildern für Android, iPhone und PC.',
      'Im Konto führt bei „Benachrichtigungen“ ein Link direkt dorthin, auf dem iPhone auch im Hinweis zum Startbildschirm.',
    ],
  },
  {
    version: '1.0.105',
    title: 'Ersatz suchen und anfragen',
    changes: [
      'Unter der Aufstellung findet das Raidteam mit „Ersatz suchen“ passende Spieler für einen frei werdenden Platz und fragt sie direkt an.',
      'Hat jemand abgesagt, führt „Ersatz finden“ direkt am Spieler zur Suche für diesen Platz. Auf die Ersatzbank kommt er weiterhin über den Stift.',
      'Wer angefragt wird, sieht das oben auf der Website und hat 15 Minuten zum Annehmen oder Ablehnen. Mitglieder mit aktivierten Benachrichtigungen bekommen zusätzlich eine Nachricht.',
    ],
  },
  {
    version: '1.0.104',
    title: 'Berechtigungen zentral und einzeln verwalten',
    changes: [
      'Unter Administration → Berechtigungen vergleichen und bearbeiten Admins die Kontorechte des Raidteams. „Nach Raid“ zeigt die wirksamen Rechte und Vertretungen für einen Termin.',
      'Unter „Nach Serie“ ändern Admins die Leitung einer Raidserie und können einzelne Aufgaben gezielt für eine Person erlauben oder sperren, für alle Termine dieser Serie.',
      'Raidaufgaben lassen sich einzeln vergeben, etwa Loot eintragen, aber nicht zurückziehen. Bestehende Rechte bleiben dabei genau so, wie sie waren.',
    ],
  },
  {
    version: '1.0.103',
    title: 'Klarere Meldung bei veralteten Rising-Gods-Profilen',
    changes: [
      'Zeigt die Profilseite eines Charakters bei Rising-Gods noch nicht Stufe 80, obwohl die Suche ihn schon als Stufe 80 listet, sagt die Seite das jetzt ausdrücklich.',
      'Die Seite stößt die Aktualisierung des Profils bei Rising-Gods dann selbst an. Nach ein bis zwei Minuten einfach erneut versuchen.',
      'Ist Rising-Gods beim Anlegen eines Charakters aus dem Raid nicht erreichbar, steht das jetzt so in der Meldung statt „Bitte einen aktiven Rising-Gods-Charakter auswählen“.',
    ],
  },
  {
    version: '1.0.102',
    title: 'RaidLedger 2.12.0',
    changes: [
      'Neue RaidLedger-Version zum Herunterladen unter „Addons“. Danke an Michi (WEM1), der diese Version gebaut hat!',
      'Namensfelder haben eine Auswahlliste der Gruppe (▼) und einen Knopf für den ganzen Raid nach Gruppen; tippen geht weiter.',
      'Neues Fenster BEUTEREGELN: Der Sammler bekommt auf Wunsch alle Beute per Plündermeister, Schattenfrostsplitter und Säureblut gehen an feste Spieler. BEUTE zeigt oben, wer was nach Regel bekommt, und IM RAID ANSAGEN sagt es dem Raid. NEUER RAID setzt die Regeln zurück.',
      'HANDELN (n) in VERGABEN und /ledger trade öffnen den Handel mit dem Gewinner und legen alles hinein, was du für ihn hältst. VERGABEN zeigt mit Haken oder Sanduhr, ob der Gewinner sein Item schon hat.',
      'WÜRFELART unter EINSTELLUNGEN: normal, Enhanced (Standard) oder Fokus mit /rnd 101-200, zwei Fokuswürfe pro Raid.',
      'Beute aus Truhen und von Trash-Leichen bekommt ihren Boss über eine Lootliste aller WotLK-Raids. Das Fenster startet nach dem Einloggen geschlossen.',
    ],
  },
  {
    version: '1.0.101',
    title: 'Loot im Archiv einfacher korrigieren',
    changes: [
      'Bei einer Loot-Korrektur lässt sich jetzt nur der Empfänger ändern, ohne Boss und Item neu zu wählen, auch bei alten Raids.',
      'Zurückgezogener Loot steht unter der Lootliste und lässt sich mit „Rückgängig“ wiederherstellen. EP werden dabei nach den üblichen Regeln ausgeglichen.',
      'Abgeschlossene Raids ohne Raidinstanz können Instanz und Größe nachträglich bekommen, damit sich dort Loot nachtragen lässt.',
    ],
  },
  {
    version: '1.0.100',
    title: 'Aktive Lootvergaben im Raid',
    changes: ['Die Lootliste zeigt und zählt pro Boss nur aktive Vergaben. Zurückgezogene Vergaben bleiben im Protokoll erhalten.'],
  },
  {
    version: '1.0.99',
    title: 'EP-Einstellung der Serie gilt auch für geplante Raids',
    changes: ['Änderst du bei einer Raidserie den EP-Topf oder die EP, übernehmen jetzt auch die schon geplanten und offenen Raids der Serie die neue Einstellung. Nur Raids, in denen schon EP gebucht oder Locks gesetzt sind, behalten die alte; die Seite nennt sie dir.'],
  },
  {
    version: '1.0.98',
    title: 'Spieleransicht für Admins',
    changes: ['Admins können ein Spielerkonto lesend ansehen und für Spieleraktionen ausdrücklich in die Stellvertretung wechseln. Der Balken zeigt jederzeit, für wen sie handeln.'],
  },
  {
    version: '1.0.97',
    title: 'GearScore bei zwei Zweihandwaffen korrigiert',
    changes: ['Beim Neuladen eines Profils zählt der GearScore zwei gleichzeitig getragene Zweihandwaffen mit der korrekten Gewichtung.'],
  },
  {
    version: '1.0.96',
    title: 'Berechtigungen pro Raid und Vertretungen',
    changes: ['Unter Planung & Details siehst du die Berechtigungen für den Termin. Admins begrenzen Aufgaben und Zuständigkeit. Raidleiter können aktive Raidassistenten oder Raidleiter für einen einzelnen eigenen Termin als Vertretung einteilen.'],
  },
  {
    version: '1.0.95',
    title: 'Private Hinweise bei Raidanmeldungen',
    changes: ['Die Notiz zu „Abgesagt“ oder „Unsicher“ sehen nur Raidassistenten, Raidleiter und Admins.'],
  },
  {
    version: '1.0.94',
    title: 'Raidanmeldungen direkt absagen',
    changes: ['Die Raidleitung kann einem Spieler direkt in der Anmeldeliste neben „In Aufstellung übernehmen“ absagen.'],
  },
  {
    version: '1.0.93',
    title: 'BiS-Gear-Manager mit 3D-Anprobe',
    changes: ['Im Gear-Manager wählst du einen deiner Charaktere, probierst Ausrüstung in 3D an und kannst Items auf seine Wunschliste setzen oder wieder entfernen. Dein Sammelfortschritt bleibt in diesem Browser.'],
  },
  {
    version: '1.0.92',
    title: 'Charaktere selbst übernehmen',
    changes: [
      'Mit Login übernimmst du einen weiteren Rising-Gods-Charakter im eigenen Profil sofort, ohne Code, wenn es ihn auf der Seite noch nicht gibt. Nur die erste Anmeldung braucht einen Code.',
      'Gehört der Charakter schon einem anderen Spieler, entsteht wie bisher eine Anfrage, und du bekommst den Hinweis, dich bei einem Admin zu melden. Der Admin schickt den Code.',
      'Die Admin-Liste der Anfragen zeigt jetzt, welcher Spieler eine Charakter-Anfrage gestellt hat.',
    ],
  },
  {
    version: '1.0.91',
    title: 'Absage rückgängig machen',
    changes: ['Ein abgesagter Raid lässt sich unter „Planung & Details“ wieder aufnehmen. Er bekommt den Status von vor der Absage zurück; Item-Locks, die beim Absagen verfallen sind, müssen neu gesetzt werden.'],
  },
  {
    version: '1.0.90',
    title: 'Mehr Auswahl bei „Neuer Raid“',
    changes: [
      'Beim Anlegen eines Raids wählst du jetzt alle Raidleiter, den EP-Topf und die EP beim Archivieren. Die Raidserie füllt alles vor, du kannst es für diesen Raid ändern.',
      'Auch mit Raidserie kannst du einen eigenen Raidnamen eintragen; leer bleibt der Name aus der Namensvorlage.',
      'Unter „Planung & Details“ lässt sich der Name jedes geplanten oder offenen Raids ändern, auch bei Raids aus einer Serie.',
      'Raidserien fragen keine Zeitzone mehr ab: Startzeiten sind immer Serverzeit (deutsche Zeit).',
    ],
  },
  {
    version: '1.0.89',
    title: 'EP-Töpfe pro Raidserie',
    changes: [
      'Admins können EP-Töpfe anlegen, zum Beispiel für ICC und Ulduar. Jeder Topf ist ein eigener EP-Stand; EP aus einem Topf zählen nur in Raids dieses Topfs. Alle bisherigen EP liegen im Topf „ICC“.',
      'Jede Raidserie wählt ihren Topf und wie viele EP das Archivieren gibt (0 bis 100). Mit „Keine EP“ gibt eine Serie weder EP noch Enhanced-Loot oder Locks.',
      'EP-Stand, Profil und Wunschlisten-Export zeigen einen Topf; gibt es mehrere, wählst du ihn aus.',
    ],
  },
  {
    version: '1.0.88',
    title: 'Ulduar, Prüfung des Kreuzfahrers und Rubinsanktum',
    changes: ['Der Beutekatalog kennt jetzt auch Ulduar, die Prüfung des Kreuzfahrers und das Rubinsanktum, mit allen Schwierigkeiten. Raidserien für diese Instanzen können Beute, Bosskills und den Addon-Import genauso nutzen wie in der Eiskronenzitadelle.'],
  },
  {
    version: '1.0.87',
    title: 'Notizen in der Aufstellung',
    changes: ['Die Raidleitung kann zu jedem Platz in der Aufstellung eine kurze Notiz eintragen, zum Beispiel bei der Ersatzbank „kann mit Twink X mit, hilft beim Auffüllen“. Die Notiz steht direkt am Spieler.'],
  },
  {
    version: '1.0.86',
    title: 'RaidLedger 2.10.1',
    changes: ['Neue RaidLedger-Version zum Herunterladen unter „Addons“. Würfelt bei mehreren gleichen offenen Tokens niemand, kommen sie wieder unter OFFENE ITEMS, und Entzaubern, Gildenbank und Vergeben bleiben gesperrt. Bisher führten diese Knöpfe zu einem Lua-Fehler.'],
  },
  {
    version: '1.0.85',
    title: 'RaidLedger 2.10.0 und RaidWishlist 2.5.0',
    changes: [
      'Neue Addon-Versionen zum Herunterladen unter „Addons“. RaidLedger hat den neuen Reiter VERLAUF: Neuer Raid löscht nichts mehr, frühere Raids lassen sich ansehen, exportieren, fortsetzen, löschen und mit TEILEN an die Gruppe schicken.',
      'Vergaben abgleichen holt jetzt auch die Vergaben eines Plündermeisters, der nicht online ist. Vergaben eines anderen Raids landen im Verlauf, und RaidLedger fragt, bevor es wechselt.',
      'RaidWishlist zeigt frühere Raids unter DIESER RAID, würfelt auch auf schon erhaltene Items wieder und braucht für die Chat-Erinnerung kein Schlüsselwort mehr.',
    ],
  },
  {
    version: '1.0.84',
    title: 'Aufgeräumtes Menü',
    changes: ['Das Menü zeigt nur noch Seiten, die du öffnen kannst. Ohne Anmeldung siehst du die öffentlichen Seiten wie Übersicht, Statistiken, EP-Stand, Addons und Anleitung; Raids, Umfragen, Beute und Schattengram erscheinen nach der Anmeldung.'],
  },
  {
    version: '1.0.83',
    title: 'Übersichtlichere Raid-News',
    changes: ['Die Übersicht zeigt nur noch die drei neuesten Raid-News. Ältere Mitteilungen findest du darunter unter „Ältere Raid-News“.'],
  },
  {
    version: '1.0.82',
    title: 'Mehrere Raidleiter pro Raidserie',
    changes: ['In einer Raidserie lassen sich jetzt mehrere Raidleiter eintragen. Jeder neue Raid der Serie bekommt sie automatisch, auch beim Vorausplanen und beim Archivieren. Bestehende Raids ändern sich dadurch nicht.'],
  },
  {
    version: '1.0.81',
    title: 'Spielerliste für die Raidleitung',
    changes: ['Die Spielerliste steht jetzt unter „Administration“ und ist nur für die Raidleitung. Profile erreichst du wie bisher über die Namen im EP-Stand und über deinen Namen oben rechts.'],
  },
  {
    version: '1.0.80',
    title: 'Mehrere Specs, eigene Specs und mehrere Raidleiter',
    changes: [
      'Bei der Raidanmeldung kannst du pro Charakter mehrere Specs ankreuzen, Main und Second. Die Raidleitung wählt beim Übernehmen in die Aufstellung einen davon.',
      'Auf der Seite deines Charakters kannst du Main- und Second-Spec selbst einstellen. Deine Wahl bleibt, auch wenn das Rising-Gods-Profil neu geladen wird.',
      'Du kannst das Rising-Gods-Profil deines Charakters einmal pro Woche selbst neu laden, zum Beispiel nach neuer Ausrüstung.',
      'Der GearScore zählt nur noch die getragene Ausrüstung. Bisher wurden Transmog-Items mitgezählt, dadurch standen manche Charaktere bei rund 9000. Nach dem nächsten Neuladen stimmt der Wert.',
      'Ein Raid kann jetzt mehrere Raidleiter haben. Die Raidleitung trägt sie unter „Planung & Details“ ein, auch bei alten archivierten Raids (dort mit Begründung). Die Übersicht zeigt alle Raidleiter, auch ohne Anmeldung.',
      'Neu im Menü: „EP-Stand“. Dort sieht jeder, auch ohne Anmeldung, den aktuellen EP-Stand aller aktiven Spieler. Die einzelnen Buchungen bleiben im Spielerprofil nach der Anmeldung.',
      'Einige Texte sind verständlicher, etwa im EP-Kasten des Profils und bei alten Loot- und Aufstellungseinträgen. Beim Zusammenführen von Konten steht jetzt richtig, dass der andere Spieler danach gelöscht wird.',
    ],
  },
  {
    version: '1.0.79',
    title: 'RaidLedger 2.8.0',
    changes: ['Neue RaidLedger-Version zum Herunterladen unter „Addons“. Ein kleiner Knopf erinnert die Gruppenleitung in Instanzen, wenn die Beuteart nicht zum Bosskampf passt, und stellt sie mit einem Klick um. In den Einstellungen lässt er sich abschalten.', 'Spieler von der Einladungsliste können sich per Flüstern einladen lassen. Das Wort ist frei wählbar, Standard ist inv.'],
  },
  {
    version: '1.0.78',
    title: 'Neue RaidLedger-Bilder',
    changes: ['Die Addon-Seite zeigt RaidLedger jetzt mit Bildern aus Version 2.7.0, auch vom kleinen Fenster beim Plündern.'],
  },
  {
    version: '1.0.77',
    title: 'RaidLedger 2.7.0',
    changes: ['Beim Plündern erscheint als Plündermeister ein kleines Fenster mit Würfeln, Zuweisen und Später würfeln. Der Reiter Beute führt in zwei Schritten durch die Vergabe, und Rollstarts kommen als Schlachtzugswarnung.', 'Handel und Plündern als Gruppe werden nicht mehr verfolgt. Das Fenster lässt sich jetzt vergrößern und skalieren.'],
  },
  {
    version: '1.0.76',
    title: 'Loot ohne Empfänger im Loot-Formular',
    changes: ['Entzaubern, Gildenbank und Wollte niemand stehen jetzt direkt bei der Vergabemethode. Beim Entzaubern wird der Charakter aus dem Raidroster gewählt, der entzaubert hat. Boss und Item kommen wie bei jeder Vergabe aus dem Katalog, und ein fehlender Boss-Kill wird mit eingetragen.', 'Die Übersicht zählt eingetragene Bosskills jetzt richtig und zeigt getötete Bosse ausgegraut und durchgestrichen.'],
  },
  {
    version: '1.0.75',
    title: 'Charakternamen im Loot',
    changes: ['In den Loot-Listen steht jetzt immer der Name des Charakters. Bisher zeigte das Spielerprofil bei neuerem Loot nur „Charakterprofil“.'],
  },
  {
    version: '1.0.74',
    title: 'Addon-Loot gemeinsam mit Boss-Kills importieren',
    changes: ['Die Importvorschau fragt einmal pro Boss ohne Kill nach der Schwierigkeit. Bei einem Fehler wird der gesamte Import zurückgerollt, einschließlich Kills, Beute, Locks und EP.'],
  },
  {
    version: '1.0.73',
    title: 'Boss-Kill zusammen mit Beute erfassen',
    changes: ['Beim ersten Beuteeintrag eines Bosses wird der Kill mit der gewählten Schwierigkeit in derselben Transaktion erfasst. Bei widersprüchlicher Schwierigkeit wird nichts gespeichert.'],
  },
  {
    version: '1.0.72',
    title: 'Verständliche Fehlermeldungen ohne interne Details',
    changes: ['Fehler beim Kontospeichern und bei Korrekturen zeigen feste deutsche Meldungen. Interne Datenbankfehler bleiben im Serverprotokoll.'],
  },
  {
    version: '1.0.71',
    title: 'Reset-Code einlösen',
    changes: ['Über „Passwort vergessen?“ lässt sich ein einmaliger Reset-Code einlösen. Alle bisherigen Sitzungen und zweiten Faktoren werden dabei entfernt.'],
  },
  {
    version: '1.0.70',
    title: 'Passwort-Reset mit einmaligem Code',
    changes: ['Admins erstellen im Konto-Tab einen 72 Stunden gültigen Reset-Code und senden ihn ingame. Fremde Passwörter werden nicht mehr direkt gesetzt.'],
  },
  {
    version: '1.0.69',
    title: 'Persönliche Daten als JSON exportieren',
    changes: ['Admins können Auskunftsanfragen im Konto-Tab eines Spielers mit einem protokollierten JSON-Export beantworten. Passwörter, MFA-Geheimnisse und Sitzungsschlüssel werden nicht exportiert.'],
  },
  {
    version: '1.0.68',
    title: 'Begrenzte Charaktersuche für Besucher',
    changes: ['Ohne Anmeldung sind zehn neue Charaktersuchen und Registrierungsanfragen pro zehn Minuten möglich. Gespeicherte Suchergebnisse und angemeldete Mitglieder bleiben erreichbar.'],
  },
  { version: '1.0.67', title: 'Registrierungscodes nachreichen', changes: ['Admins können verlorene Codes anhand ihres Verlaufs ersetzen und alte Codes widerrufen. Der Code selbst wird nur einmal angezeigt.'] },
  { version: '1.0.66', title: 'Datenschutzerklärung', changes: ['Die öffentliche Datenschutzseite nennt Kontakt, gespeicherte Daten, Aufbewahrung und Auskunftsrechte.'] },
  { version: '1.0.65', title: 'Raid-News einfacher bearbeiten', changes: ['Der Editor für Raid-News hat jetzt geordnete Eingabefelder, gut erkennbare Optionen und eine eigene Speichern-Zeile. Auf dem Handy steht alles untereinander.'] },
  { version: '1.0.64', title: 'Raid-News auf der Übersicht', changes: ['Die Raidleitung kann Mitteilungen veröffentlichen. Wichtige Meldungen erscheinen beim Öffnen der Übersicht und lassen sich einmalig bestätigen. Alle veröffentlichten Raid-News bleiben auf der Startseite lesbar.'] },
  {
    version: '1.0.63',
    title: 'Sitzungen enden nach sieben Tagen ohne Nutzung',
    changes: ['Nach sieben Tagen ohne Nutzung ist eine neue Anmeldung nötig. Aktive Sitzungen enden weiterhin spätestens nach 30 Tagen.'],
  },
  {
    version: '1.0.62',
    title: 'RaidWishlist 2.3.0',
    changes: [
      'Neue RaidWishlist-Version zum Herunterladen unter „Addons“. Mit BEARBEITEN (oder /wish edit) änderst du deine Wunschliste direkt im Spiel: Der Raidkatalog findet epische und legendäre Beute aus allen WotLK-Raids nach deutschem oder englischem Namen, mit Filtern für Raid und Qualität.',
      'Unter EINSTELLUNGEN trägst du deinen EP-Stand für Enhanced ein, ohne die Liste neu zu importieren.',
      'Neue Chat-Würfel-Erinnerung für Raids ohne RaidLedger (Standard: aus): Schreibt der Plündermeister ein Item von deiner Liste mit „roll“ oder „würfel“ in den Chat, öffnet sich die Würfel-Abfrage.',
    ],
  },
  {
    version: '1.0.61',
    title: 'Beute ohne Empfänger direkt beim Loot erfassen',
    changes: [
      'Unter „Loot erfassen“ wählt die Raidleitung jetzt zuerst die Art: an einen Spieler vergeben oder entzaubert, für die Gildenbank oder von niemandem gewollt. Der eigene Kasten zum Eintragen unter „Beute ohne Empfänger“ entfällt; die Liste bleibt dort.',
    ],
  },
  {
    version: '1.0.60',
    title: 'Umfrage-Optionen in richtiger Reihenfolge',
    changes: [
      'In der Umfrageliste stehen die Antwortoptionen wieder in der eingestellten Reihenfolge, auch nachdem eine Umfrage bearbeitet und Optionen umsortiert wurden.',
    ],
  },
  {
    version: '1.0.59',
    title: 'EP-Korrekturen enden bei null',
    changes: [
      'Eine Korrektur an einem abgeschlossenen Raid zieht nie mehr EP ab, als der Spieler hat. Der Kontostand bleibt bei 0 und die fehlenden Punkte werden auch später nicht abgezogen.',
      'Vor dem Speichern warnt die Seite mit dem Spieler und den Punkten, die nicht abgezogen werden. Das Audit-Log hält diese Zahl fest.',
    ],
  },
  {
    version: '1.0.58',
    title: 'Spieler anonymisieren',
    changes: [
      'Admins können einen Spieler auf dessen Löschanfrage anonymisieren: Login, Passwort, Sitzungen, MFA, Push-Abos und Rising-Gods-Profildaten werden gelöscht, der Name wird durch den des ältesten Main-Charakters ersetzt. Raid-Historie, Loot und EP bleiben erhalten; im Audit-Protokoll erscheint der alte Name nicht mehr.',
    ],
  },
  {
    version: '1.0.56',
    title: 'Lesbarere kleine Schrift',
    changes: [
      'Kleine Texte wie Abzeichen, Beschriftungen und Tabellenhinweise sind jetzt mindestens 12 Pixel groß und damit besser lesbar.',
    ],
  },
  {
    version: '1.0.55',
    title: 'Namensübereinstimmung bei der Registrierung',
    changes: [
      'Besitzt ein Spieler ohne Login schon einen Charakter mit dem angefragten Namen, zeigt die Registrierungsanfrage diesen Spieler an. Der Admin wählt „Diesem Spieler zuordnen“ oder „Neuer Spieler“, bevor der Code entsteht.',
      'Beim Einlösen wird nur noch die gespeicherte Wahl befolgt. Ein gleicher Name allein verknüpft kein Konto mehr.',
    ],
  },
  {
    version: '1.0.54',
    title: 'Bosskills im Raid und in der Übersicht',
    changes: [
      'Im Reiter „Loot“ eines Raids stehen jetzt die Bosskills mit Schwierigkeit. Die Raidleitung kann Kills eintragen, die Schwierigkeit ändern und Kills entfernen. Ohne Kills steht dort, dass keine erfasst sind.',
      'Auf der Übersicht sind getötete Bosse des nächsten Raids hervorgehoben. Angezeigt werden nur eingetragene Kills.',
    ],
  },
  {
    version: '1.0.53',
    title: 'Klassen-Symbole von der eigenen Seite',
    changes: [
      'Die Klassen-Symbole der Charaktere werden jetzt von dieser Seite geladen und nicht mehr von wow.zamimg.com. Dadurch erfährt kein fremder Server mehr, wer die Seite besucht. Nur die Item-Symbole im Loot-Katalog kommen weiter von dort.',
    ],
  },
  {
    version: '1.0.51',
    title: 'Sicherere Anmeldung und Benachrichtigungen',
    changes: [
      'Die Sperre nach zu vielen falschen Passwörtern greift jetzt auch, wenn viele Anmeldeversuche gleichzeitig kommen.',
      'Ist der Server gerade ausgelastet, meldet die Anmeldung das nach wenigen Sekunden, statt lange zu warten. Einfach kurz danach noch einmal versuchen.',
      'Benachrichtigungen bleiben auf deinem Gerät eingeschaltet, auch wenn du dich dort später neu anmeldest. Meldet sich jemand anderes auf dem Gerät an oder meldest du dich ab, enden sie dort. Nach einer Passwortänderung enden sie auf deinen anderen Geräten.',
      'Wer sich mit einem Code registriert und dabei einen schon vorhandenen Spieler übernimmt, ist jetzt auch Mitglied und kann sich sofort für Raids anmelden.',
      'Admins ohne zweiten Faktor sehen Logins und Rollen anderer Spieler erst, wenn sie die Zwei-Faktor-Anmeldung eingerichtet haben.',
    ],
  },
  {
    version: '1.0.50',
    title: 'Aufgeräumte Statistik-Seite',
    changes: [
      'Auf der Statistik-Seite zeigen „Historische Rollen“ und „Loot-Verteilung“ jetzt Diagramme wie die Kacheln darüber. Dadurch sind alle Kacheln einer Zeile gleich hoch und es gibt keine leere Fläche mehr.',
      'Ein Charakter mit der Klasse „Hexenmeister“ wird jetzt als Hexer erkannt und kann wie andere Hexer angemeldet und aufgestellt werden.',
    ],
  },
  {
    version: '1.0.49',
    title: 'Statistiken ohne Anmeldung',
    changes: [
      'Die Statistik-Seite kann jetzt auch ohne Anmeldung geöffnet werden. Sie zeigt nur Zahlen, keine Items und keine Enhance Points. Der Bereich „Loot-Verteilung“ zeigt jetzt die Verteilung nach Klasse.',
    ],
  },
  {
    version: '1.0.48',
    title: 'Der letzte Admin bleibt Admin',
    changes: [
      'Der einzige aktive Admin kann sich nicht mehr selbst die Admin-Rolle nehmen oder mit einem anderen Spieler zusammengeführt werden. Die Seite zeigt dann einen Hinweis, dass mindestens ein aktiver Admin bleiben muss.',
    ],
  },
  {
    version: '1.0.47',
    title: 'Neue Konten sind Mitglieder',
    changes: [
      'Wer sich mit einem Registrierungscode neu anmeldet, ist sofort Mitglied und kann sich für Raids anmelden. Bestehende Gast-Konten bleiben unverändert; ein Admin stuft sie hoch.',
    ],
  },
  {
    version: '1.0.46',
    title: 'Klarere Rahmen für Eingabefelder und Schaltflächen',
    changes: [
      'Eingabefelder, Auswahlfelder, Textfelder und Schaltflächen haben jetzt einen deutlicher sichtbaren Rahmen. So sind sie auch für Menschen mit eingeschränktem Sehvermögen besser zu erkennen.',
    ],
  },
  {
    version: '1.0.45',
    title: 'Benachrichtigungen aufs Handy',
    changes: [
      'Im Reiter Konto kannst du freiwillig Benachrichtigungen einschalten. Dein Gerät meldet sich dann bei einer neuen Umfrage, einem neuen Raid und wenn du in eine Raid-Aufstellung kommst. Die Meldung nennt keine Inhalte. Auf iPhone und iPad klappt das nur, wenn RAID auf dem Home-Bildschirm liegt (ab iOS 16.4).',
    ],
  },
  {
    version: '1.0.44',
    title: 'Längere Passwörter und sicherere Speicherung',
    changes: [
      'Passwörter dürfen jetzt bis zu 1024 Bytes lang sein. Sie werden mit Argon2id gespeichert. Bestehende Passwörter gelten weiter und werden bei der nächsten Anmeldung automatisch umgestellt; niemand wird dabei abgemeldet.',
    ],
  },
  {
    version: '1.0.43',
    title: 'RAID zum Startbildschirm hinzufügen',
    changes: [
      'Auf unterstützten Smartphones kannst du RAID freiwillig zum Startbildschirm hinzufügen. Auf iPhones gibt es eine kurze Anleitung. Es werden dabei keine privaten Seiten offline gespeichert.',
    ],
  },
  {
    version: '1.0.41',
    title: 'Passwörter höchstens 72 Bytes',
    changes: [
      'Passwörter, die länger als 72 Bytes sind, werden abgelehnt statt gekürzt. Umlaute und Sonderzeichen zählen mehrfach. Das gilt bei Registrierung, Passwortänderung und Kontodaten durch Admins.',
    ],
  },
  {
    version: '1.0.40',
    title: 'Schutz vor fremden Anfragen',
    changes: [
      'Jede Änderung (auch Anmeldung und Registrierung) wird nur noch mit gültigem Sicherheits-Token angenommen. Im normalen Gebrauch merkst du davon nichts.',
    ],
  },
  {
    version: '1.0.39',
    title: 'Loot zurückziehen ohne Begründung im offenen Raid',
    changes: [
      'Loot lässt sich in offenen und geplanten Raids ohne Begründung zurückziehen. Im archivierten Raid bleibt die Begründung Pflicht.',
    ],
  },
  {
    version: '1.0.38',
    title: 'Absage gibt Item-Sperren frei',
    changes: [
      'Wird ein Raid abgesagt, laufen seine noch nicht eingelösten Item-Sperren jetzt ab. Dabei gehen keine Enhance Points verloren. Sperren früher abgesagter Raids bleiben unverändert.',
    ],
  },
  {
    version: '1.0.37',
    title: 'Übersichtlichere Anmeldungen und Umfragen bearbeiten',
    changes: [
      'Die Anmeldeliste eines Raids zeigt jeden Spieler in einer Zeile, offene Anmeldungen zuerst, mit Klassensymbol, Klasse und Spec. Oben steht, wie viele ausstehend, eingetragen, unsicher und abgesagt sind.',
      'Die Raidleitung sieht die Anmeldeliste ganz oben; die eigene Anmeldung ist darunter eingeklappt.',
      'Trägt die Raidleitung deinen Charakter direkt in die Aufstellung ein, zeigt „Meine nächsten Raids“ dich jetzt als bestätigt.',
      'Die Raidleitung kann Umfragen nachträglich bearbeiten: Titel, Beschreibung, Ende, Antwortoptionen, und geschlossene Umfragen wieder öffnen. Umbenannte Optionen behalten ihre Stimmen.',
    ],
  },
  {
    version: '1.0.36',
    title: 'RaidWishlist 2.1.0',
    changes: [
      'Neue RaidWishlist-Version zum Herunterladen unter „Addons“. Das Fenster lässt sich an der Ecke unten rechts größer ziehen, die Listen zeigen dann mehr Zeilen. Mit – und + unten im Fenster (oder /wish scale) wird es kleiner oder größer, von 60 bis 150 %. /wish reset stellt Größe und Position zurück.',
      'Ein Item, das du im letzten Raid bekommen hast, verhindert im nächsten Raid nicht mehr den Würfel-Hinweis.',
      'Items, die dein Spiel noch nie gesehen hat, zeigen kurz „[Gegenstand 12345]“ und dann ihren Namen statt „item:12345“.',
    ],
  },
  {
    version: '1.0.35',
    title: 'Andere Geräte nach Passwortänderung abgemeldet',
    changes: [
      'Ändert jemand sein Passwort, werden alle anderen Geräte abgemeldet; das aktuelle Gerät bleibt angemeldet.',
      'Ändert ein Admin Passwort, Benutzernamen oder Rolle eines Spielers, wird dieser Spieler überall abgemeldet.',
    ],
  },
  {
    version: '1.0.34',
    title: 'Fehlermeldungen werden vorgelesen',
    changes: [
      'Alle Fehlermeldungen nutzen jetzt dieselbe Darstellung und werden von Screenreadern angesagt.',
    ],
  },
  {
    version: '1.0.33',
    title: 'Aktueller Raid führt zum nächsten Termin',
    changes: [
      '„Aktueller Raid“ öffnet einen noch laufenden Raid oder den nächsten anstehenden Termin. Abgeschlossene, abgesagte und archivierte Raids werden nicht mehr als aktuell angezeigt.',
    ],
  },
  {
    version: '1.0.32',
    title: 'RaidLedger 2.5.1',
    changes: [
      'Neue RaidLedger-Version zum Herunterladen unter „Addons“. Behält der Plündermeister ein Item für den Gewinner eines Wurfs, nennt die Ansage im Raid jetzt den Gewinner („geht an Alice – Main-Spec (bei Tester bis zum Handel)“) statt den Plündermeister. Für den Gewinner gezählt wurde es schon vorher sofort.',
    ],
  },
  {
    version: '1.0.31',
    title: 'Höchstens fünf falsche Codes',
    changes: [
      'Bei der Anmeldung mit zweitem Faktor sind höchstens fünf falsche Codes erlaubt. Danach meldest du dich erneut mit deinem Passwort an.',
      'Ein falscher Code wird jetzt auf Deutsch gemeldet.',
    ],
  },
  {
    version: '1.0.30',
    title: 'Schutz vor Passwort-Raten',
    changes: [
      'Nach 30 fehlgeschlagenen Anmeldungen von derselben Internetadresse innerhalb von 15 Minuten sind weitere Anmeldeversuche von dort vorübergehend gesperrt, egal für welchen Benutzernamen. Erfolgreiche Anmeldungen zählen nicht mit.',
    ],
  },
  {
    version: '1.0.29',
    title: 'Admins brauchen einen zweiten Faktor',
    changes: [
      'Admin-Funktionen gehen nur noch mit Authenticator-App oder Sicherheitsschlüssel. Admins ohne zweiten Faktor landen nach dem Anmelden im Reiter „Konto“ und sehen oben einen Hinweis, der sich nicht ausblenden lässt.',
      'Für alle anderen Rollen bleibt der zweite Faktor freiwillig.',
      'Behoben: Wer nur einen Sicherheitsschlüssel und Wiederherstellungscodes hat, kann sich wieder mit einem Wiederherstellungscode anmelden.',
    ],
  },
  {
    version: '1.0.28',
    title: 'Hinweis zur Kontosicherheit',
    changes: [
      'Wer noch keinen zweiten Faktor (Authenticator-App oder Sicherheitsschlüssel) eingerichtet hat, sieht oben einen schmalen Hinweis. Er verschwindet, sobald einer eingerichtet ist, und lässt sich für die laufende Sitzung ausblenden.',
      'Ein Klick führt zur neuen Seite „Kontosicherheit“: Sie erklärt mit Zahlen von Microsoft, Google, Verizon und dem BSI, warum ein zweiter Faktor so viel bringt, und wie du ihn in zwei Minuten einrichtest. Alle Quellen sind verlinkt.',
      'Von dort führt „Jetzt einrichten“ direkt in den Reiter „Konto“ deines Profils.',
    ],
  },
  {
    version: '1.0.27',
    title: 'RaidLedger 2.5.0 und RaidWishlist 2.0.0',
    changes: [
      'Neue Addon-Versionen zum Herunterladen unter „Addons“. RaidLedger hat jetzt fünf Reiter (Beute, Vergaben, Spieler, Raid, Einstellungen): alles geht per Klick, jeder Knopf hat einen Tooltip.',
      'RaidLedger: Unter „Spieler“ siehst du Items und Tokens pro Spieler und korrigierst sie mit − / +. Unter „Einstellungen“ legst du fest, wer außer dem Plündermeister etwas ändern darf, und siehst, wer welches Addon hat. Gleiche Tokens einer Leiche werden in einem Wurf verteilt, Gruppenplündern wird mitgeschrieben.',
      'RaidWishlist: drei Reiter (Wunschliste, Offen, Dieser Raid), jede Liste scrollt jetzt mit dem Mausrad bis zum letzten Eintrag.',
    ],
  },
  {
    version: '1.0.26',
    title: 'Charakter dem richtigen Spieler zuordnen',
    changes: [
      'Admins können unter Spieler → Charaktere einen versehentlich falsch zugeordneten Charakter zu einem anderen Spieler verschieben. Die Raid-Aufstellungen zeigen danach den richtigen Spieler; Loot und EP bleiben unverändert. Die Änderung steht im Audit-Protokoll.',
    ],
  },
  {
    version: '1.0.25',
    title: 'Aktueller Raid, Boss-Reihenfolge und Beute ohne Empfänger',
    changes: [
      'Neu im Menü: „Aktueller Raid“ (mobil „Aktuell“) führt direkt zum Raid von heute Abend, also zum neuesten Raid, der schon begonnen hat (sonst zum nächsten).',
      'Die Bosse stehen jetzt in einer Reihenfolge, die ein Admin unten auf der Seite „Beute“ festlegt: bei der Boss-Auswahl beim Loot-Eintragen und bei den Boss-Gruppen in der Beuteliste eines Raids.',
      'Neu im Raid unter „Loot“: „Beute ohne Empfänger“ für Items, die entzaubert wurden, in die Gildenbank gehen oder die niemand wollte. Sie zählen für keinen Spieler. Der Addon-Import übernimmt entzauberte und Gildenbank-Items von RaidLedger jetzt dorthin.',
    ],
  },
  {
    version: '1.0.24',
    title: 'Schattengram im Raid: freie Auswahl aus der Aufstellung',
    changes: [
      'Bei „Schattengram im Raid“ kann die Raidleitung jetzt auch Krieger, Paladine und Todesritter aus der Aufstellung einteilen, die nicht auf der Schattengram-Liste stehen.',
      'Von der Liste werden pro Schritt nur noch Charaktere angeboten, die gerade bei diesem Schritt sind. Wer schon Splitter sammelt, taucht zum Beispiel nicht mehr bei Blut auf.',
    ],
  },
  {
    version: '1.0.23',
    title: 'Schattengram: Questreihe und Einteilung im Raid',
    changes: [
      'Neu im Menü: „Schattengram“. Die Liste zeigt, wer an Schattengram arbeitet, in welcher Reihenfolge und bei welchem Schritt (Vorquest, Seelen, Seuche, Blut, Frost, Splitter, Abschluss). Mehrere Leute können gleichzeitig dran sein.',
      'Im Raid unter „Aufstellung“ steht jetzt „Schattengram im Raid“: wer Seuche, Blut, Frost und die Splitter macht. Vorgeschlagen wird der höchste Listenplatz aus der Aufstellung; die Raidleitung kann das pro Raid ändern.',
      'Für die Raidleitung: Splitter mit +1 / −1 zählen, das Ziel ist 50 und bleibt änderbar, Charaktere auf einen bestimmten Platz setzen, falsche Einträge entfernen. Nur Krieger, Paladine und Todesritter können eingetragen werden.',
    ],
  },
  {
    version: '1.0.22',
    title: 'Addons zum Herunterladen',
    changes: [
      'Neu im Menü: „Addons“. RaidLedger (für Raidleitung und Plündermeister) und RaidWishlist (für jeden Raider) gibt es dort direkt als ZIP, mit Installation, Bildern aus dem Spiel, allen Befehlen und wie sie mit der Website zusammenarbeiten.',
      'Die Seiten sind auch ohne Login erreichbar.',
      'Die „Einladungen für Addon“ enthalten bei Raids aus einer Raidserie jetzt Datum und Startzeit. Damit legt RaidLedger mit „KALENDER-TERMIN“ den Raid im Spielkalender an und lädt alle ein.',
    ],
  },
  {
    version: '1.0.21',
    title: 'Wer hat schon ein Konto?',
    changes: [
      'Admins sehen unter „Spieler“ zu jedem Spieler seine Charaktere, sein Konto und seine Rolle, dazu oben, wie viele Spieler schon ein Konto haben.',
      'Beim Konto steht der Login-Name und ob die Person sich mit einem Code registriert hat (mit Datum und Charakter) oder ob ein Admin den Login angelegt hat. Mit dem Filter „Ohne Konto“ siehst du, wer sich noch registrieren muss.',
      'Die Suche findet für Admins auch Charakter- und Login-Namen.',
      'Unter „Registrierung“ → „Verlauf“ zeigt die neue Spalte „Verknüpfter Spieler“, für welchen Spieler ein Code eingelöst wurde. Die Status stehen jetzt auf Deutsch.',
    ],
  },
  {
    version: '1.0.20',
    title: 'Anleitung auf der Website',
    changes: [
      'Neu im Menü: „Anleitung“. Sie erklärt Schritt für Schritt mit Bildern und Beispielen, wie alles funktioniert: Konto bekommen, anmelden und absagen, Wunschliste und Addon-Export, EP und Item-Locks, für die Raidleitung Raids planen, Aufstellung, Gesuchtext und Loot, für Admins die Verwaltung.',
      'Oben wählst du deinen Bereich, dein eigener ist markiert. Am Ende stehen häufige Fragen.',
      'Die Anleitung ist auch ohne Login erreichbar, damit neue Leute schon vor der Registrierung nachlesen können. Auf der Login-Seite führt „Neu hier?“ direkt dorthin.',
    ],
  },
  {
    version: '1.0.19',
    title: 'Unsicher als Rückmeldung',
    changes: [
      'Neben „Kann nicht kommen“ gibt es jetzt „Unsicher“, optional mit Hinweis wie „komme evtl. später“. Mit „Sicher dabei“ nimmst du es zurück.',
      'Die Raidleitung sieht Unsichere unter „Absagen & Unsicher“ und in der Aufstellung und kann Spieler selbst als unsicher markieren.',
      'Unsicher hat keinen Einfluss auf EP: Nur Abgesagte können beim Archivieren von den EP ausgenommen werden.',
    ],
  },
  {
    version: '1.0.18',
    title: 'Einfacher anmelden, absagen und Wunschliste exportieren',
    changes: [
      'Auf der Übersicht zeigt „Meine nächsten Raids“, ob du angemeldet bist. Mit einem Klick meldest du dich mit deinem Main an, sagst mit „Kann nicht kommen“ (optional mit Grund) ab oder nimmst die Absage mit „Doch dabei“ zurück.',
      'Raids öffnen sich für Mitglieder direkt bei den Anmeldungen und zeigen deinen Status.',
      'Neu im Menü: „Meine Wunschliste“. Oben steht, wie die Liste ins Addon kommt, und „Export kopieren“ kopiert sie mit einem Klick.',
      'Im Beute-Katalog bestätigt ein Hinweis jedes hinzugefügte Item und führt direkt zur Wunschliste.',
      'Nach der Anmeldung über „Anmelden“ landest du auf der Übersicht statt auf „Seite nicht gefunden“.',
    ],
  },
  {
    version: '1.0.17',
    title: 'Kurzer Gesuchtext',
    changes: [
      'Neuer Platzhalter {{SETUP_KURZ}} im Gesuchtext: fasst die offenen Plätze kurz zusammen, z. B. „2 Heal (Baum, Diszi), 2 MDD (beliebig), 2 RDD (Mage, SP)“.',
      'Mit {{TANK_SPECS}}, {{HEAL_SPECS}}, {{MDD_SPECS}} und {{RDD_SPECS}} lassen sich die gesuchten Specs einer Rolle in eigene Sätze einbauen. {{SETUP}} bleibt unverändert.',
    ],
  },
  {
    version: '1.0.16',
    title: 'Raids im Voraus planen',
    changes: [
      'Auf der Raidseite legt „Termine im Voraus anlegen“ alle Raids einer Serie bis zu einem gewählten Tag an. Die Anmeldung ist sofort offen, sodass sich alle schon Wochen vorher anmelden können.',
      'Bei jeder Raidserie lässt sich einstellen, wie viele Wochen automatisch im Voraus geplant bleiben. Aufgefüllt wird beim Speichern der Serie und bei jedem Archivieren.',
      'Abgesagte Termine werden beim Archivieren übersprungen; der nächste Termin der Serie wird zum Nachfolger.',
    ],
  },
  {
    version: '1.0.15',
    title: 'Audit-Protokoll zeigt alle Änderungen',
    changes: [
      'Das Audit-Protokoll zeigt jetzt auch alltägliche Änderungen: Charaktere in die Aufstellung aufnehmen, Raids anlegen, planen, absagen und archivieren, Wunschlisten, Umfragen und Stimmen, Item-Locks, Raidserien, Gildenränge und Raidgruppen, neue Spieler, Zugänge, Passwort- und Zwei-Faktor-Änderungen sowie Registrierungen.',
      'Passwörter, Codes und andere Geheimnisse werden dabei nie gespeichert.',
    ],
  },
  {
    version: '1.0.14',
    title: 'Teilnehmer aus dem Raid entfernen',
    changes: [
      'In der Aufstellung geplanter und offener Raids lässt sich ein Charakter über „Bearbeiten“ mit „Aus dem Raid entfernen“ wieder herausnehmen. Hat er in diesem Raid schon Loot erhalten, muss der Loot zuerst zurückgezogen werden.',
    ],
  },
  {
    version: '1.0.13',
    title: 'Lesbares Audit-Protokoll',
    changes: [
      'Das Audit-Protokoll fasst Änderungen als verständliche Ereignisse mit Namen, deutschen Aktionen und Feldvergleich zusammen. Technische Rohdaten bleiben bei Bedarf aufklappbar.',
    ],
  },
  {
    version: '1.0.12',
    title: 'RaidLedger ersetzt RaidSync',
    changes: [
      'Die Einladungsliste für das Addon ist jetzt für RaidLedger (Knopf „RAID“ im Spiel). Das alte RaidSync-Addon wird nicht mehr gebraucht.',
      'Der Aufstellungs-Import liest den Teilnahme-Export von RaidLedger; Exporte von RaidSync funktionieren weiterhin.',
    ],
  },
  {
    version: '1.0.11',
    title: 'Loot-Import: Entzaubern und Gildenbank',
    changes: [
      'Der Loot-Import zeigt Items, die im Addon entzaubert oder für die Gildenbank behalten wurden. Sie gehören keinem Spieler und werden nicht übernommen.',
    ],
  },
  {
    version: '1.0.10',
    title: 'Wunschliste fürs Addon, Loot-Import mit Würfen',
    changes: [
      'Auf der Charakterseite steht die Wunschliste: Für jedes Item lässt sich Main- oder Second-Spec wählen und bei Main-Spec „Enhanced“ ankreuzen. „Nach oben“ ändert die Reihenfolge.',
      '„Für Addon exportieren“ erzeugt den Text für das Wunschlisten-Addon (ingame /wish import), samt aktuellem EP-Stand. Enhanced würfelt 1+X bis 100+X mit X = EP-Stand, höchstens 50.',
      'Der Loot-Import liest auch Exporte von RaidLedger: Wurf, Spec und Wurfbereich stehen in der Vorschau, Enhanced-Würfe sind als Enhanced vorausgewählt, und Items beim Plündermeister mit bekanntem Gewinner sind für den Gewinner vorausgewählt.',
      'Verwahrte (noch nicht verloste) und im Addon gelöschte Items werden angezeigt, aber nie übernommen. Über bereits übernommene Items entscheidet die Raidleitung per Loot-Korrektur.',
      'Die Herzen im Loot-Katalog zeigen wieder an, welche Items schon auf der Wunschliste stehen, und Wunschlisten sind wieder nach Priorität sortiert.',
    ],
  },
  {
    version: '1.0.9',
    title: 'Absagen: keine EP als Standard, Ersatzbank',
    changes: [
      'Beim Archivieren erhalten abgesagte Spieler standardmäßig keine EP. Mit einem Haken („trotzdem EP geben“) bekommen sie die +10 EP doch.',
      'In der Aufstellung gibt es bei Abgesagten die Schaltfläche „Auf die Bank setzen“.',
    ],
  },
  {
    version: '1.0.8',
    title: 'Raidgesuchtext im Workspace',
    changes: [
      'Der Gesuchtext mit Soll-Besetzung ist direkt beim jeweiligen aktiven Raid erreichbar (für Raidassistenten und höher).',
      'Textvorlage und Soll-Besetzung werden mit „Vorlage speichern“ für die ganze Raidserie gespeichert und sind für alle Raidleiter und Geräte gleich. Im Browser gespeicherte Vorlagen werden einmal übernommen.',
      'Die Aktualisierung alle 15 Sekunden lädt nur noch die Aufstellung und lässt andere Eingaben auf der Raidseite unberührt.',
    ],
  },
  {
    version: '1.0.7',
    title: 'Komfortablere Raidverwaltung, Absagen und EP-Übersicht',
    changes: [
      'Absagen: Spieler können bis zum Raidstart mit „Ich kann nicht kommen“ absagen (optional mit Grund) und mit „Doch dabei“ zurücknehmen. Die Raidleitung sieht Absagen in der Anmeldung und als „Hat abgesagt“ in der Aufstellung und kann sie auch für Spieler eintragen.',
      'Archivieren zeigt vorab eine EP-Übersicht mit aktuellem Stand, Vergabe und Stand danach. Spieler ohne EP stehen mit Grund da, z. B. wegen eines Main-Spec-Items. Abgesagte Spieler lassen sich dort von den EP ausnehmen.',
      'Raid und Loot: Auswahlfelder zeigen Namen statt IDs, der Loot-Empfänger lässt sich per Tippen suchen, bereits vergebene Items sind markiert, Boss und Schwierigkeit bleiben nach dem Vergeben stehen, Enter springt zum nächsten Feld.',
      'Alle „Hinzufügen“-Formulare (Loot, Teilnahme, Raids, Spieler, Serien, Umfragen u. a.) stehen oberhalb der Listen. Neben „Hinzufügen“ steht, was noch fehlt, und leere Listen erklären den Anfang.',
      'Bestätigungen bleiben sichtbar, lassen sich schließen und verschwinden von selbst. „Absagen“, „Archivieren“ und „Loot zurückziehen“ fragen vorher nach.',
      'Anmeldung zum Raid: Charaktere in Klassenfarbe, klarere Hauptaktionen und Hinweise, Hinweis wenn die Anmeldung während der Auswahl schließt. Eigene leere Wunschlisten sind wieder lesbar.',
      'Rechte: Fehlende Berechtigungen werden auf Deutsch gemeldet, Gäste sehen keine Wunschlisten-Schaltflächen, Registrierungsanfragen zeigen Nicht-Admins einen Hinweis.',
      'Weitere Verbesserungen: Spielersuche mit natürlicher Sortierung, lesbarere Anmelde-Reiter, „Jede Woche“ bei Serien, kompaktere Beute-Filter auf dem Handy, Legende im Status-Diagramm und durchgehend deutsche Beschriftungen („Änderungsprotokoll“, „Verlauf“).',
    ],
  },
  {
    version: '1.0.6',
    title: 'Direkte Auswahl bei Teilnahme und Loot',
    changes: [
      'Charaktere und Loot können jetzt in einem gemeinsamen Eingabefeld gesucht und ausgewählt werden.',
    ],
  },
  {
    version: '1.0.4',
    title: 'Aufgeräumte Versionshinweise',
    changes: [
      'Nicht mehr verfügbare Google-Sheets-Funktionen wurden aus der Versionshistorie entfernt.',
    ],
  },
  {
    version: '1.0.3',
    title: 'Google-Sheets-Synchronisierung entfernt',
    changes: [
      'Die Oberfläche für Google-Sheets-Import und -Synchronisierung wurde entfernt.',
    ],
  },
  {
    version: '1.0.2',
    title: 'Zusammenführungen',
    changes: [
      'Doppelte Charaktere und zusammengeführte Spielerkonten werden nach der Übertragung gelöscht.',
    ],
  },
  {
    version: '1.0.1',
    title: 'Registrierungsverwaltung',
    changes: [
      'Registrierungsanfragen sind kompakter, nach aktivem Verlauf getrennt und zeigen Codes erst bei Bedarf.',
      'Doppelte Anfragen für denselben Rising-Gods-Charakter werden verhindert.',
      'Eingelöste Codes zeigen das erstellte oder verwendete Konto.',
    ],
  },
  {
    version: '1.0.0',
    title: 'Erste Version',
    changes: [
      'Raids mit Aufstellung, Beute und Enhance-Points-Verarbeitung verwalten.',
      'Spieler, Charaktere, Umfragen und Raidserien in einer gemeinsamen Gildenverwaltung pflegen.',
      'Historische Raids, Beute und Teilnahme nachvollziehen.',
    ],
  },
]
