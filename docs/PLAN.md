# Plan

Stand: 26.12.2026. Die Entwürfe sind freigegeben, Meilenstein 0 ist abgeschlossen. Das Grundgerüst
(Meilenstein 1) steht und ist auf macOS geprüft, die GitHub Actions bauen und testen es für Windows und Linux. Release
und Update (Meilenstein 2) sind gebaut, das Selbst-Update ist auf macOS mit einem lokalen Server geprüft. Offen sind der
Signaturschlüssel, das erste echte Release und ein Test unter Windows und Linux. Stages und Anmeldung (Meilenstein 3)
sind gebaut und im Einsatz. Die Meilensteine 4 bis 7 sind gebaut
und auf macOS mit einem nachgebauten AWS geprüft.

## Entscheidungen

| Thema | Entscheidung |
|---|---|
| Name | cloudCommander. „AWS“ gehört nach den Markenregeln von AWS nicht in Produktnamen |
| App-Symbol | Wolke mit Start (links) und Logs (rechts), wählbar in Glas (Standard), Flach und Neon. Quellen in `build/icons` |
| Plattformen | macOS nur Apple Silicon, Linux und Windows jeweils x86-64 und ARM64 |
| Repository | Öffentlich unter `github.com/aluedtke7/cloudCommander`, MIT-Lizenz, Updates über GitHub Releases |
| Git-Hash | SHA-1. SHA-256 ist bei GitHub erst eine Vorschau (Stand Dezember 2026) und später nicht mehr änderbar |
| Signierung | Vorerst keine Apple- oder Windows-Zertifikate |
| Sprache | Deutsch und Englisch, umschaltbar, Standard ist die Systemsprache |
| AWS-Anmeldung | IAM Identity Center (SSO), Profile aus `~/.aws`, AssumeRole mit MFA, Access Keys im Schlüsselbund |
| SSO | Anmeldung im Browser mit PKCE wie in der AWS CLI. Die App verlängert die Sitzung im Hintergrund, die Restzeit nennt AWS nicht |
| Schlüsselbund | Nur cloudCommander darf den Eintrag lesen. Ohne Apple-Zertifikat fragt macOS nach jedem Update einmal nach. Deshalb liegen alle Zugangsdaten in einem einzigen Eintrag |
| Aktualisierung | Alle 10 Sekunden, solange eine Execution läuft, sonst jede Minute. Ein Knopf aktualisiert sofort |
| Zeitraum der Executions | 1 Stunde bis 90 Tage oder selbst gewählt von – bis. Voreinstellung 24 Stunden, danach gilt der gemerkte Filter |
| Sub-Executions | Gezählt werden Executions anderer State Machines, die ein Schritt startet. Unter-Executions einer Distributed Map zählen nicht |
| Gestartete State Machines | Ihre ECS-Tasks zählen nicht mit. Die Zahl der Tasks gilt nur für die State Machine selbst, samt Unter-Executions einer Distributed Map |
| MFA | Ein Code gilt 12 Stunden, auch nach einem Neustart. Gespeichert wird die befristete Sitzung, nicht der Code |
| Fenster | Tabs, die sich in eigene Fenster lösen lassen; beides wird wiederhergestellt. Alle Fenster sind gleichwertig, das letzte beendet die App |
| Neue Tabs | Ein Klick öffnet im aktuellen Tab, mit ⌘ oder Strg in einem neuen |
| Verdeckte Tabs | Behalten ihren Zustand, fragen AWS aber nicht mehr ab. Wiederhergestellte Tabs laden erst, wenn man sie ansieht |
| Geteilte Ansicht | Bis zu vier Bereiche je Tab, nach rechts und nach unten frei geteilt und einzeln navigierbar. Ein neuer Bereich fragt, was er zeigen soll. Teilen öffnet einen eigenen Tab „Geteilte Ansicht“, die ursprünglichen Tabs bleiben unverändert. Tabs und Einträge der Seitenleiste lassen sich an den Rand eines Bereichs ziehen oder über das Kontextmenü daneben öffnen. An seiner Titelleiste lässt sich ein Bereich verschieben, in der Mitte eines anderen tauschen beide die Plätze. Seitenleiste und Menüs gelten für den zuletzt benutzten Bereich |
| Execution neben der Liste | „Neben der Liste öffnen“ in der Vorschau. Der Bereich folgt der Auswahl in der Liste, bis er geschlossen wird oder etwas anderes zeigt. Die Vorschau unter der Liste entfällt so lange |
| Service neben der Liste | Ein Klick auf einen Service öffnet ihn neben dem Cluster. Der Bereich folgt der Auswahl wie bei den Executions. Sind schon vier Bereiche offen, ersetzt der Service die Liste |
| Vergleich zwischen Stages | „Mit PROD vergleichen“ sucht dieselbe Ressource unter genau dem gleichen Namen, bei Services zuerst im Cluster mit gleichem Namen |
| Favoriten | State Machines, Cluster, Services und Log-Gruppen, je Stage, oben in der Seitenleiste |
| Suche | ⌘K oder Strg+K. Findet State Machines, Cluster, Services und Log-Gruppen aller Stages und Executions über ihre ID |
| Schreibzugriff | Lesen und Kernaktionen, immer mit Rückfrage |
| Schutz vor Änderungen | Je Stage einstellbar: nur lesen, Rückfrage oder Rückfrage mit Eingabe des Ressourcennamens. Neue Stages starten mit der Eingabe des Namens |
| Name zum Bestätigen | Bei Executions der Name der State Machine, bei Tasks der des Services oder, ohne Service, die ersten 8 Zeichen der ID. IDs sind zu lang zum Eintippen |
| Eingabe beim Starten | Leeres JSON `{}`. „Neu starten“ in einer Execution übernimmt deren Eingabe, änderbar |
| Stile | macOS im Stil von macOS 27: Seitenleiste mit Milchglas bis zum Fensterrand, durchgehende Symbolleiste. Classic für Windows und Linux |
| Ressourcen in der Seitenleiste | Unter „Step Functions“ stehen eingerückt die State Machines der Stage, unter „ECS“ die Cluster. Ein Klick öffnet sie direkt. Neue erscheinen nach einigen Minuten. Jede Liste lässt sich einklappen, das gilt je Fenster und Stage und übersteht einen Neustart |
| Reihenfolge der Tasks | Nach dem Namen der Task-Definition ohne Revision, bei gleichem Namen die neuesten zuerst |
| Gruppen in der Seitenleiste | Zuerst der Name der Stage, dahinter kleiner die Account-Nummer in Klammern |
| Map States | Meistens „Distributed“, darauf ist die Anzeige ausgelegt |
| Größe der State Machines | Bis etwa 30 Schritte: Der Ablauf fasst unauffällige Schritte zusammen, daneben steht eine filterbare Schrittliste |
| Stilwahl | In den Einstellungen umschaltbar, Standard ist der Stil des Systems |
| Workflows | Nur Standard, keine Express Workflows |
| Logs der ECS-Tasks | `awslogs`, keine Unterstützung für FireLens |
| Live-Logs | Alle 3 Sekunden abfragen statt Live Tail, das AWS pro Minute abrechnet. Bleibt ein Log 2 Minuten still, nur alle 15 Sekunden. Höchstens 10 Streams gleichzeitig, weil AWS in manchen Regionen nur 10 Abfragen pro Sekunde erlaubt |
| Fehler in Logs anspringen | macOS: ⌘G und ⇧⌘G, Apples Kürzel für die nächste und vorherige Fundstelle. Windows und Linux: F8 und Umschalt+F8. Beide stehen im Menü „Logs“ |
| Log sichern | Das ganze Log des gewählten Containers oder aller zusammen, auch nicht geladene Zeilen, mit Zeitstempel in UTC |
| Kontextmenü im Log | „Als JSON anzeigen“ erscheint nur bei Einträgen mit JSON. Alle Befehle stehen auch im Menü „Logs“ oder „Bearbeiten“. Im Fenster mit dem JSON blättern ↑ und ↓ durch alle Zeilen, die Markierung geht mit |
| Gewählter Container | Wird je State Machine und Stage gemerkt, auch nach einem Neustart |
| Linux-Format | Nur AppImage |
| Release Notes | Auf Englisch aus den Commits. Nur die Überschriften folgen der App-Sprache. Das Update-Fenster zeigt alle Versionen seit der installierten, zusammengefasst nach Kategorien |
| Veröffentlichen | Ein Tag erzeugt einen Entwurf auf GitHub. Erst wenn du ihn veröffentlichst, bietet die App das Update an |
| Windows-Installation | Pro Benutzer, ohne Administratorrechte, damit sich die App selbst aktualisieren kann |
| Einstellungsfenster (macOS) | Seitenleiste wie in den Systemeinstellungen statt einer Symbolleiste, sonst nach Apples Human Interface Guidelines |
| Einstellungen für Updates | Installierte Version, Schalter für die automatische Suche (Standard: an) und „Jetzt suchen“ |
| „Später“ im Update-Fenster | Dieselbe Version meldet sich erst beim nächsten Start wieder |
| Commits | Macht der Nutzer selbst, Texte auf Englisch |

## Was besser wird als in der AWS-Konsole

1. DEV und PROD gleichzeitig, auch nebeneinander in einer geteilten Ansicht.
2. Filter bleiben je Ressource und Stage erhalten, auch nach einem Neustart.
3. Die Liste der Executions zeigt, ob ECS-Tasks gestartet wurden, von welchen Schritten und wie oft, auch bei Map
   States. Es stehen höchstens drei Schritte in der Zeile, fehlgeschlagene immer zuerst berücksichtigt, der Rest unter
   „+3 weitere“.
4. Von der Execution geht es mit einem Klick zu den CloudWatch Logs des ECS-Tasks.
5. In ECS ist sichtbar, welche Execution einen Task gestartet hat.

## Aufbau

- **Go** spricht über das AWS SDK for Go v2 mit AWS, verwaltet Anmeldungen, Einstellungen und Updates.
- **Svelte** zeigt die Oberfläche. Beide Stile nutzen dieselben Ansichten, nur Fensterrahmen und Design-Werte
  unterscheiden sich.
- **Stage** heißt: Name, Farbe, Account, Region und Anmeldung. Jeder Tab gehört zu einer oder mehreren Stages, ein
  globales „aktuelles Konto“ gibt es nicht.
- **Abgelaufene Anmeldung:** Betroffen sind nur die Ansichten dieser Stage. Sie zeigen einen Hinweis mit dem Knopf zum
  Anmelden, andere Stages laufen weiter, Filter und Tabs bleiben erhalten.
- **Gespeichert** werden Einstellungen, Filter und Fensterzustand als JSON im Konfigurationsordner des Systems.
  Zugangsdaten liegen nur im Schlüsselbund.

### Sicherheit

- **Fremde Seiten:** Wails 3.2.0 nimmt Aufrufe von Go-Funktionen von jeder Seite an, die in ein Fenster gerät. `foreign.go`
  lehnt alle ab, die nicht von den eigenen Seiten kommen. Abgelegte Links öffnet die App nicht, und eine Content Security
  Policy lässt nur Dateien der App zu.
- **Account:** Auch erneuerte Zugangsdaten müssen zum Account der Stage gehören, bevor eine Anfrage sie benutzt.
- **Access Keys** verschwinden mit ihrer Stage immer aus dem Schlüsselbund. Klappt das nicht, bleibt die Stage bestehen.

### Von der Execution zum Log

1. `GetExecutionHistory` liefert die gestarteten ECS-Tasks mit Task-ARN und, bei `.sync`, auch das Ergebnis.
2. Die Task-Definition liefert Log-Gruppe und Präfix.
3. Daraus ergibt sich der Log-Stream: `präfix/container/task-id`.

Das setzt den Log-Treiber `awslogs` mit gesetztem Präfix voraus. Fehlt eins davon, zeigt die App das statt der Logs an.

### Vom ECS-Task zur Execution

ECS vermerkt nicht, welche Execution einen Task gestartet hat. Die App merkt sich die Tasks aus allen Verläufen, die sie
gelesen hat. Für andere gibt es „Execution suchen“: Das liest die Verläufe der Executions, die beim Start des Tasks
liefen, auch die Unter-Executions eines Map Runs, höchstens 100.

### Weitere Ansichten

- **Suche:** Die App lädt die Namen der Ressourcen je Stage und durchsucht sie lokal, damit Treffer sofort erscheinen.
  Neue Ressourcen tauchen deshalb erst nach der nächsten Aktualisierung auf, spätestens nach 5 Minuten. Task-Definitionen
  folgen, sobald sie eine eigene Ansicht haben.
- **Log-Gruppen:** Jede Log-Gruppe lässt sich öffnen. Gezeigt wird der neueste Log-Stream, die übrigen stehen daneben.
- **Ein- und Ausgaben:** Ein Schritt lässt sich zwischen zwei Executions vergleichen, auch zwischen DEV und PROD.
- **Zeitachse:** Sie entsteht aus den Zeitstempeln im Verlauf der Execution. Kurze Schritte werden zusammengefasst.
  Unter-Executions eines Map Runs stehen im Bereich daneben, nicht als eigene Zeilen.
- **Aktionen:** Go prüft vor jedem Schreibzugriff die Schutzstufe der Stage, unabhängig von der Oberfläche. Neue
  Executions bekommen ihren Namen von der App, damit eine wiederholte Anfrage nicht zwei startet. Beendete Executions und
  Tasks tragen den Vermerk „Stopped with cloudCommander“.
- **Neu deployen:** Es startet ein Deployment mit derselben
  Revision oder einer anderen, die man in der Rückfrage wählt, zum Beispiel einer früheren.
- **Revisionen:** Im ECS-Service lassen sich zwei Revisionen der Task-Definition vergleichen. Gibt es nur eine, wird sie
  allein gezeigt. Container, Variablen und
  Secrets sind dabei nach Namen geordnet. Angaben, die sich in jeder Revision unterscheiden, sind ausgelassen.
- **ECS-Service:** Frühere Deployments kommen aus `ListServiceDeployments`, CPU und Speicher aus CloudWatch-Metriken.

## Meilensteine

| # | Inhalt | Fertig, wenn |
|---|---|---|
| 0 | Entwürfe | Du hast beide Stile freigegeben |
| 1 | Grundgerüst: Wails, Svelte, beide Fensterrahmen, Übersetzungen, Einstellungen, Tests in GitHub Actions | Die App startet auf allen drei Systemen im richtigen Stil und merkt sich Einstellungen |
| 2 | Release und Update | Eine Testversion aktualisiert sich auf jedem System selbst und zeigt vorher die Release Notes |
| 3 | Stages und Anmeldung | DEV und PROD sind gleichzeitig angemeldet, abgelaufene Sitzungen lassen sich erneuern |
| 4 | Step Functions: Liste, Filter, Ablauf, Zeitachse, Ein- und Ausgaben mit Vergleich, ECS-Anzeige | Filter überstehen einen Neustart, ECS-Tasks sind in Liste und Ablauf sichtbar |
| 5 | ECS und Logs: Cluster, Services, Tasks, Live-Logs, Sprung aus der Execution | Ein Klick auf einen ECS-Schritt zeigt dessen Logs |
| 6 | Tabs, eigene Fenster, geteilte Ansicht, Wiederherstellung, Suche | Nach einem Neustart ist alles wieder offen wie zuvor |
| 7 | Aktionen: Execution starten, mit gleicher Eingabe neu starten, stoppen, ab Fehler wiederholen; Service deployen, skalieren und auf eine frühere Revision zurücksetzen; Task stoppen | Jede Aktion fragt mit Stage und Ressource nach |
| 8 | Version 1.0 | Fehler aus dem Alltagstest sind behoben |

Release und Update kommen bewusst früh, damit jede weitere Version schon über diesen Weg verteilt wird. Nach
jeder Code-Änderung folgt ein Code-Review.

## Release und Update

Ein Tag `vX.Y.Z` startet GitHub Actions. Gebaut wird nativ auf je einem Rechner pro System und Architektur.

| System | Dateien |
|---|---|
| macOS ARM64 | `.dmg` für die Installation, `.zip` für das Update |
| Windows x86-64, ARM64 | Installer und `.zip` |
| Linux x86-64, ARM64 | `.AppImage` |

- **Prüfung:** alle 6 Stunden und beim Start. Der eingebaute Zeitgeber von Wails 3.2.0 lädt Updates ohne Rückfrage
  herunter. Deshalb prüft die App selbst und zeigt zuerst die Release Notes.
- **Sicherheit:** Die GitHub-Quelle von Wails prüft nur Prüfsummen. Für eine echte Signaturprüfung liegt dem Release
  ein Manifest mit signierten Dateien bei. Der private Schlüssel ist das GitHub-Secret `UPDATE_SIGNING_KEY`, das du
  anlegst. Der öffentliche liegt in `build/updater.pub`. Geht der private verloren, können installierte Apps keine
  Updates mehr prüfen.
- **Feste Werkzeuge:** Der Release-Workflow nutzt GitHub Actions nur über Commit-Hashes. `linuxdeploy` und die Runtime
  des AppImage lädt `build/linux/appimage-tools.sh` in festen Versionen und prüft ihre Prüfsummen. Für neue Versionen
  müssen beide von Hand geändert werden.
- **Version:** kommt aus dem Tag. Im Repository steht überall 0.0.0, das gilt als Entwicklungsversion und sucht nicht
  nach Updates.
- **Release Notes:** werden aus den Commits seit der letzten Version erzeugt. Das Manifest enthält nur die Notes der
  neuesten Version. Hat jemand Versionen übersprungen, holt die App die übrigen über die GitHub-API.

| Prefix | Überschrift |
|---|---|
| `feat` | Neu |
| `perf`, `refactor` | Verbessert |
| `fix` | Behoben |
| `docs` | Dokumentation |
| `build`, `chore`, `ci`, `test` | erscheinen nicht |

## Bekannte Grenzen

- Go 1.27 verlangt macOS 13 oder neuer.
- Das gewählte App-Symbol bleibt auf macOS auch nach dem Beenden. Die App legt es dafür in ihrem eigenen Paket ab und
  erneuert es nach einem Update. Danach meldet `codesign --verify --strict` einen Fehler, die normale Prüfung nicht. Unter
  Windows gilt die Auswahl nur bei laufender App, unter Linux kommt es fest aus der `.desktop`-Datei, die Auswahl
  ist dort ausgeblendet.
- **Milchglas statt Liquid Glass:** Das Liquid Glass von Wails 3.2.0 macht das Fenster durchsichtig und lastet die GPU
  dauerhaft mit etwa 40 % aus. Milchglas im deckenden Fenster braucht 0 %. Damit es zu sehen ist, baut die App mit dem Tag
  `private_mac_apis`. Für den Mac App Store wäre das ein Hindernis, für GitHub Releases nicht.
- **Unsignierte App:** macOS und Windows warnen beim ersten Start. Auf dem Mac muss die App in den
  Systemeinstellungen freigegeben werden. Ob Updates ohne erneute Warnung laufen, wird in Meilenstein 2 geprüft.
- **Signatur der Updates:** Sie schützt die Dateien, nicht Versionsnummer und Release Notes im Manifest.
- **MFA mit SSO-Profil:** Eine Rolle mit MFA braucht als Ausgangspunkt ein Profil mit Access Key. AWS nimmt den Code
  sonst nicht an.
- **ECS-Anzeige in der Liste:** AWS liefert sie nicht mit. Die App muss dafür den Verlauf je Execution abrufen. Sie
  lädt ihn nur für sichtbare Zeilen und merkt sich abgeschlossene Executions.
- **Distributed Maps:** Die Unter-Executions stehen nicht im Verlauf der Execution. `ListMapRuns` und `DescribeMapRun`
  liefern ihre Anzahl je Status mit wenigen Abfragen. Daraus und aus der Definition berechnet die Liste die Zahl der
  ECS-Tasks. Wiederholungen oder Verzweigungen in der Unter-Execution können sie verfälschen, dann zeigt die App sie als
  Näherung an. Genaue Tasks und Logs lädt sie erst beim Öffnen einer Unter-Execution.
- **Inline Maps:** Hier stehen die Tasks aller Iterationen im Verlauf der Execution.
- **Filter der Executions:** AWS filtert nur nach einem einzelnen Status, nicht nach Zeitraum. Den Rest filtert die
  App und lädt dafür schrittweise nach.
- **Suche in der Execution-Liste:** Sie findet Wörter im Namen und im Input. AWS liefert den Input nicht mit der Liste, die
  App liest ihn deshalb je Execution aus dem ersten Eintrag des Verlaufs, höchstens 200 auf einmal und danach 15 pro Sekunde.
- **Gestoppte ECS-Tasks** zeigt AWS nur für mindestens eine Stunde zuverlässig an. Ältere Tasks findet die App über den Verlauf der Execution.
- **Fensterposition unter Linux:** Mit Wayland darf eine App ihre Position nicht selbst setzen. Größe, Tabs und Inhalt
  werden trotzdem wiederhergestellt.
- **Ältere Linux-Versionen:** Wails 3.2.0 nutzt standardmäßig GTK 4 und WebKitGTK 6.0. Für ältere Systeme gibt es eine
  Variante mit GTK 3.

## Offene Fragen

Derzeit keine.
