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
| Signierung | Releases für macOS werden mit einer Developer ID signiert und notarisiert, über das Apple-Konto eines Kollegen. Die lokale App nutzt ein eigenes Apple-Development-Zertifikat. Für Windows vorerst kein Zertifikat |
| Sprache | Deutsch und Englisch, umschaltbar, Standard ist die Systemsprache |
| AWS-Anmeldung | IAM Identity Center (SSO), Profile aus `~/.aws`, AssumeRole mit MFA, Access Keys im Schlüsselbund |
| SSO | Anmeldung im Browser mit PKCE wie in der AWS CLI. Die App verlängert die Sitzung im Hintergrund, die Restzeit nennt AWS nicht |
| Schlüsselbund | Nur cloudCommander darf den Eintrag lesen. Ohne Apple-Zertifikat fragt macOS nach jedem Update einmal nach, mit einem nur beim ersten Mal. Die lokale App und das Release gehören zu verschiedenen Teams, deshalb fragt macOS für beide. Auch deshalb liegen alle Zugangsdaten in einem einzigen Eintrag |
| Aktualisierung | Alle 10 Sekunden, solange eine Execution läuft, sonst jede Minute. Ein Knopf aktualisiert sofort |
| Zeiträume | Überall, wo sich ein Zeitraum wählen lässt, dieselbe Auswahl: 1 Stunde bis 90 Tage oder selbst gewählt von – bis |
| Zeitraum der Executions | Voreinstellung 24 Stunden, danach gilt der gemerkte Filter |
| Sub-Executions | Gezählt werden Executions anderer State Machines, die ein Schritt startet. Unter-Executions einer Distributed Map zählen nicht |
| Gestartete State Machines | Ihre ECS-Tasks zählen nicht mit. Die Zahl der Tasks gilt nur für die State Machine selbst, samt Unter-Executions einer Distributed Map |
| MFA | Ein Code gilt 12 Stunden, auch nach einem Neustart. Gespeichert wird die befristete Sitzung, nicht der Code |
| Fenster | Tabs, die sich in eigene Fenster lösen lassen; beides wird wiederhergestellt. Alle Fenster sind gleichwertig, das letzte beendet die App |
| Fenster schließen und beenden | „Fenster schließen“ hat kein Tastenkürzel. Unter Windows und Linux beendet neben Strg+Q auch Alt+F4 die App, nicht nur das Fenster. Viele Linux-Desktops fangen Alt+F4 selbst ab und schließen nur das Fenster |
| Kürzel für Zurück, Vorwärts und Seitenleiste | Zurück und Vorwärts überall mit ⌥ oder Alt und ← oder →. Die Seitenleiste blendet ⌃⌘S ein und aus, unter Windows und Linux Strg+Umschalt+S |
| Kürzel an Buttons | Der Tooltip eines Buttons nennt sein Kürzel, bei Dialogen auch Esc. Das Kürzel fehlt, wo es etwas anderes täte (Schließen eines anderen Tabs, Teilen eines nicht aktiven Bereichs) oder nicht geht (Strg+, unter Windows) |
| Neue Tabs | Ein Klick öffnet im aktuellen Tab, in Listen daneben, mit ⌘ oder Strg immer in einem neuen. Für die Seitenleiste gilt die nächste Zeile |
| Klick in der Seitenleiste | Öffnet einen neuen Tab. Zeigt schon ein ungeteilter Tab den Eintrag, wechselt die App dorthin. Ein frisch geöffneter Tab, in dem noch nichts gewählt wurde, oder ein Bereich, der noch fragt, was er zeigen soll, zeigt ihn selbst |
| Reihenfolge der Tabs | Mit der Maus in der Tab-Leiste verschiebbar, eine Linie zeigt die neue Stelle. Wird mit den Tabs gemerkt |
| Namen der Tabs | Nur Tabs mit geteilter Ansicht lassen sich umbenennen: per Doppelklick, Kontextmenü oder Menü „Fenster“. Ein leerer Name stellt den üblichen Titel wieder her. Wird mit den Tabs gemerkt und entfällt, wenn nur ein Bereich übrig bleibt |
| Tabs einfrieren | Per Kontextmenü oder Menü „Fenster“. Eine Schneeflocke kennzeichnet den Tab. Bereiche lassen sich darin nicht schließen, verschieben oder ergänzen: Ein weiterer Bereich öffnet eine nicht eingefrorene Kopie als neuen Tab. Andere Einträge und Breiten gelten nur, bis man den Tab verlässt, danach und nach einem Neustart gilt wieder der eingefrorene Zustand. Der Tab lässt sich nicht schließen, auch nicht mit „Andere Tabs schließen“, aber umbenennen und in ein anderes Fenster bewegen. Würde er mit seinem Fenster verloren gehen, weil noch ein anderes offen ist, fragt die App vor dem Schließen nach. Aufheben behält, was er gerade zeigt |
| Viele Tabs | Jeder Tab ist so breit wie sein Titel, die Leiste läuft am Rand weich aus. Der Knopf mit der Zahl der Tabs oder ⇧⌘T (Strg+Umschalt+T) öffnet eine suchbare Liste aller Tabs nach Stage. Die Ressourcensuche zeigt passende offene Tabs zuerst |
| Schriftgröße | Elf Stufen über ⌘ oder Strg mit + und −: 70, 80, 90, 100, 110, 120, 130, 140, 150, 175 und 200 %. Jedes Fenster merkt sich seine Größe über einen Neustart, ein neues übernimmt die des zuletzt benutzten. Werden Fenster nicht wiederhergestellt, bleibt die Größe trotzdem. Einstellungen und andere Dialoge beginnen immer mit 100 % |
| Verdeckte Tabs | Behalten ihren Zustand, fragen AWS aber nicht mehr ab. Wiederhergestellte Tabs laden erst, wenn man sie ansieht |
| Geteilte Ansicht | Bis zu vier Bereiche je Tab, nach rechts und nach unten frei geteilt und einzeln navigierbar. Ein neuer Bereich fragt, was er zeigen soll. Teilen öffnet einen eigenen Tab „Geteilte Ansicht“, die ursprünglichen Tabs bleiben unverändert. Tabs und Einträge der Seitenleiste lassen sich an den Rand eines Bereichs ziehen oder über das Kontextmenü daneben öffnen. An seiner Titelleiste lässt sich ein Bereich verschieben, in der Mitte eines anderen tauschen beide die Plätze. Menüs gelten für den zuletzt benutzten Bereich, die Seitenleiste markiert dessen Eintrag |
| Execution neben der Liste | Ein Doppelklick oder „Execution öffnen“ in der Vorschau. Der Bereich folgt der Auswahl in der Liste, bis er geschlossen wird oder etwas anderes zeigt. Die Vorschau unter der Liste entfällt so lange |
| Service neben der Liste | Ein Klick auf einen Service öffnet ihn neben dem Cluster. Der Bereich folgt der Auswahl wie bei den Executions. Sind schon vier Bereiche offen, ersetzt der Service die Liste |
| Alle Listen: Einträge daneben | Ein Klick auf eine State Machine, einen Cluster, eine Funktion, eine Instanz, ein Repository, eine Queue, ein Dashboard oder eine Log-Gruppe öffnet die Details neben der Liste, ebenso auf eine Execution in einer eigenen Kachel. Der Bereich folgt der Auswahl wie bei den Services. Wechselt man die State Machine oder den Cluster, schließt sich, was neben dem alten Eintrag offen war. Stehen zwei Listen und ein Eintrag nebeneinander, bekommt der Eintrag die Hälfte und jede Liste ein Viertel |
| Kennzahlen einer EC2-Instanz | CPU und Speicher als Verlauf, kein Netzwerk. Den Speicher kennt AWS nur, wenn auf der Instanz der CloudWatch Agent läuft. Fehlt er, steht das statt der Kurve da |
| Entwürfe für Lambda, EC2 und ECR | Am 27.12.2026 freigegeben. Gebaut wird in der Reihenfolge Lambda, ECR, EC2 |
| Registry | Beides kommt vor: eine gemeinsame Registry für DEV und PROD und eine je Account. Die App erkennt den Fall je Repository |
| Aktionen für Lambda, EC2 und ECR | Funktion aufrufen, Instanz starten, stoppen und neu starten, Images löschen. Alle mit Rückfrage nach der Schutzstufe der Stage |
| Laufende Images löschen | Die App lehnt das ganz ab, eine Warnung reicht nicht. Neue Tasks könnten sonst nicht mehr starten |
| Aktionen für Queues | DLQ zurückspielen, Nachricht senden, einzelne Nachrichten löschen und Queue leeren. Alle mit Rückfrage nach der Schutzstufe der Stage |
| Dashboards | Beides: die Dashboards aus CloudWatch, nur lesend, und eigene, in der App zusammengestellte über mehrere Stages |
| Entwürfe für Queues und Dashboards | Am 27.12.2026 freigegeben. Zuerst werden die Queues gebaut, danach die Dashboards |
| Entwürfe für Parameter Store, Secrets Manager und SNS | Am 30.12.2026 freigegeben |
| Entwürfe für API Gateway, DynamoDB, RDS und ElastiCache | Am 01.01.2027 freigegeben |
| Task Definitions | Am 30.12.2026 entschieden: Umschalter in ECS statt eigener Eintrag in der Seitenleiste. Ein Klick zeigt Container, Verwendung und Revisionen. Nur ansehen, Aktionen vielleicht später |
| Aktionen für Parameter | Wert ändern, frühere Version wiederherstellen und löschen. Alle mit Rückfrage nach der Schutzstufe der Stage |
| Aktionen für Secrets | Wert ändern, jetzt rotieren, mit Frist zum Löschen vormerken und zurückholen. Alle mit Rückfrage nach der Schutzstufe der Stage |
| Aktionen für Topics | Nachricht senden, mit Rückfrage nach der Schutzstufe der Stage. Sie nennt vorher die Abonnements, die die Nachricht nach ihren Filtern bekommen |
| Aktionen für API Gateway | API-Stage auf ein früheres Deployment zurücksetzen, mit Rückfrage nach der Schutzstufe der Stage |
| Aktionen für DynamoDB | Einträge anlegen, ändern und löschen. Alle mit Rückfrage nach der Schutzstufe der Stage |
| Aktionen für RDS | Snapshot erstellen und neu starten, bei Multi-AZ wahlweise mit Failover. Alle mit Rückfrage nach der Schutzstufe der Stage |
| Aktionen für ElastiCache | Failover eines Shards testen, mit Rückfrage nach der Schutzstufe der Stage |
| Vorgewählte API-Stage | Eine API aus Seitenleiste, Suche oder Favoriten zeigt `$default`, sonst die erste API-Stage nach dem Alphabet. In den Details lässt sie sich umschalten. Favorit ist immer die ganze API |
| API-Stage | So heißen in der App die Stages von API Gateway, damit man sie nicht mit DEV und PROD verwechselt. Jede hat in der Liste eine eigene Zeile |
| Anlegen | Neue Parameter, Secrets und Topics legt die App nicht an |
| Geheime Werte | Secrets und Parameter vom Typ SecureString bleiben verborgen, bis man sie auf Knopfdruck anzeigt, auch im Vergleich. Danach verbergen sie sich von selbst wieder. Passwörter in einem Secret lassen sich einzeln aufdecken. Das geht auch in Stages mit „nur lesen“, weil es nichts ändert |
| Vergleich von Parametern | Ein ganzer Ordner in einer Tabelle mit beiden Stages: gleich, unterschiedlich, fehlt oder nicht verglichen |
| Namen von Parametern im Vergleich | Zuerst zählt der genau gleiche Name. Sonst gilt die Einstellung „Stage im Pfad“ beider Stages: Mit `dev` und `prod` entspricht `/dev/orders/…` in DEV `/prod/orders/…` in PROD. Verglichen werden nur ganze Pfadteile, an jeder Stelle im Pfad. Entwurf am 30.12.2026 freigegeben |
| Überschriften in Dashboards | Textwidgets aus CloudWatch, die nur eine Überschrift oder eine fette Zeile enthalten, haben keinen Rahmen. Andere Texte behalten ihn |
| Dashboards nebeneinander | Zeigen immer denselben Zeitraum und markieren denselben Zeitpunkt |
| Zeitraum der Dashboards | Je Stage gemerkt, eigene Dashboards merken ihren selbst. Voreinstellung 3 Stunden |
| Logs-Insights-Widgets | Laufen beim Öffnen des Dashboards von selbst, sobald sie zu sehen sind, ebenso nach jeder Änderung des Zeitraums. Sonst nur auf Klick. AWS berechnet jedes Mal die durchsuchten Daten. Die Abfrage selbst steht nicht da. Die Spalte mit den längsten Texten bekommt den übrigen Platz |
| Eigene Dashboards | Liegen nur auf diesem Rechner. In der Seitenleiste stehen sie über den Stages, weil sie zu keiner einzelnen gehören |
| Nachrichten abrufen | Nur auf Knopfdruck, nie von selbst, und nicht in Stages mit „nur lesen“. SQS zählt es als Empfang und kann die Nachricht danach in die DLQ verschieben |
| Rückstau | Die älteste Nachricht wartet mindestens 10 Minuten. Für Dead-Letter-Queues gilt das nicht |
| Lambda, EC2, ECR, API Gateway, DynamoDB, RDS, ElastiCache, SNS, SQS, Parameter Store und Secrets Manager in der Seitenleiste | Anfangs eingeklappt, weil es schnell viele Einträge werden. Ausklappen wird gemerkt wie bei den anderen |
| Vergleich zwischen Stages | „Mit PROD vergleichen“ sucht dieselbe Ressource unter genau dem gleichen Namen, bei Services zuerst im Cluster mit gleichem Namen |
| Favoriten | State Machines, Cluster, Services, Task Definitions, Lambda-Funktionen, ECR-Repositories, EC2-Instanzen, APIs, DynamoDB-Tabellen, RDS-Datenbanken, Caches, Topics, Queues, Parameter, Secrets, CloudWatch-Dashboards und Log-Gruppen, je Stage, oben in der Seitenleiste |
| Suche | ⌘F oder Strg+F. Findet State Machines, Cluster, Services, Task Definitions, Lambda-Funktionen, ECR-Repositories, EC2-Instanzen, APIs, DynamoDB-Tabellen, RDS-Datenbanken, Caches, Topics, Queues, Parameter, Secrets, CloudWatch-Dashboards und Log-Gruppen aller Stages und Executions über ihre ID. Als ID gilt auch ein selbst vergebener Name ab 6 Zeichen mit einer Ziffer. Nach ihm sucht die App erst nach einer kurzen Tipppause, weil sie dafür alle State Machines fragt |
| Schreibzugriff | Lesen und Kernaktionen, immer mit Rückfrage |
| Schutz vor Änderungen | Je Stage einstellbar: nur lesen, Rückfrage oder Rückfrage mit Eingabe des Ressourcennamens. Neue Stages starten mit der Eingabe des Namens |
| Name zum Bestätigen | Bei Executions der Name der State Machine, bei Tasks der des Services oder, ohne Service, die ersten 8 Zeichen der ID. IDs sind zu lang zum Eintippen |
| Eingabe beim Starten | Leeres JSON `{}`. „Neu starten“ in einer Execution übernimmt deren Eingabe, änderbar |
| Stile | macOS im Stil von macOS 27: Seitenleiste und durchgehende Symbolleiste mit Milchglas bis zum Fensterrand. Classic für Windows und Linux |
| Ressourcen in der Seitenleiste | Unter „Step Functions“ stehen eingerückt die State Machines der Stage, unter „ECS“ die Cluster. Ein Klick öffnet sie direkt in einem Tab. Neue erscheinen nach einigen Minuten. Jede Liste lässt sich einklappen, ebenso jede Stage, alle Stages zusammen und die Favoriten. Das gilt je Fenster und übersteht einen Neustart. Ist der gezeigte Eintrag eingeklappt, ist sein Dienst oder seine Stage markiert |
| Reihenfolge der Tasks | Nach dem Namen der Task-Definition ohne Revision, bei gleichem Namen die neuesten zuerst |
| Breite der Seitenleiste | Am Rand ziehbar oder mit ← und →, 220 bis 480 Pixel und höchstens das halbe Fenster. Wird gemerkt, ein Doppelklick stellt die Voreinstellung wieder her |
| Reihenfolge unter den Stages | Dienste und ihre Ressourcen alphabetisch, in der Seitenleiste und auf der Seite einer Stage |
| Gruppen in der Seitenleiste | Zuerst der Name der Stage, dahinter kleiner die Account-Nummer in Klammern |
| Map States | Meistens „Distributed“, darauf ist die Anzeige ausgelegt |
| Größe der State Machines | Bis etwa 30 Schritte: Der Ablauf fasst unauffällige Schritte zusammen, daneben steht eine filterbare Schrittliste |
| Stilwahl | In den Einstellungen umschaltbar, Standard ist der Stil des Systems |
| Workflows | Nur Standard, keine Express Workflows |
| Logs der ECS-Tasks | `awslogs`, keine Unterstützung für FireLens |
| Live-Logs | Alle 3 Sekunden abfragen statt Live Tail, das AWS pro Minute abrechnet. Bleibt ein Log 2 Minuten still, nur alle 15 Sekunden. Höchstens 10 Streams gleichzeitig, weil AWS in manchen Regionen nur 10 Abfragen pro Sekunde erlaubt |
| Fehler in Logs anspringen | macOS: ⌘G und ⇧⌘G, Apples Kürzel für die nächste und vorherige Fundstelle. Windows und Linux: F8 und Umschalt+F8. Beide stehen im Menü „Logs“ |
| Log sichern | Das ganze Log des gewählten Containers oder aller zusammen, auch nicht geladene Zeilen, mit Zeitstempel in UTC |
| Kontextmenü im Log | „Als JSON anzeigen“ erscheint nur bei Einträgen mit JSON. Es gilt auch für die Log-Einträge in Dashboards: in den Ergebnissen von Logs Insights und in der Kachel „Fehler im Log“. Alle Befehle stehen auch im Menü „Logs“ oder „Bearbeiten“. Im Fenster mit dem JSON blättern ↑ und ↓ durch alle Zeilen, die Markierung geht mit |
| Link zur AWS-Konsole | Jede Ressource, auch Executions und ECS-Tasks, hat einen Knopf mit einer Wolke, der ihre Seite im Browser öffnet, im Account und in der Rolle der Stage. Mit IAM Identity Center führt er über das Zugriffsportal (dokumentierte „Shortcut Links“). Mit einer anderen Rolle, etwa `role_arn` im Profil, holt Go bei AWS einen Anmelde-Link (`getSigninToken`, am 30.12.2026 so entschieden). Er gilt 15 Minuten, meldet jeden an, der ihn hat, und steht im Browserverlauf. Deshalb geht er direkt von Go an den Browser, nie in die Oberfläche, ein Log oder eine Fehlermeldung. Die Sitzung hält so lange wie die Zugangsdaten der Rolle, höchstens eine Stunde. Laufen sie in weniger als 45 Minuten ab, holt Go vorher neue. Für IAM-User mit dauerhaftem Access Key holt Go mit `GetFederationToken` erst befristete Zugangsdaten mit denselben Rechten. Verbietet AWS das, öffnet sich die nackte Seite, und neben dem Knopf steht der Grund. Ist der Browser schon in einem anderen Account angemeldet, verlangt AWS erst eine Abmeldung, außer die Multi-Session-Unterstützung der Konsole ist eingeschaltet. AWS verweist dafür selbst auf Multi-Session, eine Adresse zum Abmelden mit anschließender Anmeldung ist nicht dokumentiert. Die Schutzstufe der Stage gilt in der Konsole nicht. Die Adressen der Seiten hat AWS nicht dokumentiert, sie können sich ändern |
| Fenster mit dem JSON | Lässt sich an der Titelzeile verschieben und an allen Rändern skalieren. Größe und Position werden gemerkt, ein Doppelklick auf die Titelzeile stellt die Voreinstellung wieder her |
| Pfeiltasten | ↑ und ↓ wählen in den Listen der State Machines, Executions, ECS-Cluster, ECS-Services, Task Definitions, ECS-Tasks, Lambda-Funktionen, Lambda-Aufrufe, ECR-Repositories, Images, EC2-Instanzen, APIs, DynamoDB-Tabellen, RDS-Datenbanken, Caches, Topics, Queues, Parameter, Secrets, Dashboards, Log-Gruppen und abgerufenen Nachrichten und in jedem Log den vorherigen oder nächsten Eintrag. Sie gelten dort, wohin man zuletzt geklickt hat. In den Listen wird erst geladen, wenn die Taste ruht |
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
- **Größe der App:** Ein Client des AWS SDK hat für alles, was sein Dienst kann, eine Methode, bei EC2 fast 900. Liegt er in einer
  Schnittstelle, behält der Linker alle, weil Wails Methoden über ihren Namen aufruft. `internal/awsclient` reicht nur die Methoden weiter,
  die die App nutzt. Das macht auf dem Mac 24 statt 48 MB. Ein Test verhindert, dass ein Paket einen Client selbst anlegt.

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
  Neue Ressourcen tauchen deshalb erst nach der nächsten Aktualisierung auf, spätestens nach 5 Minuten.
- **Log-Gruppen:** Jede Log-Gruppe lässt sich öffnen. Gezeigt wird der neueste Log-Stream, die übrigen stehen daneben.
- **Ein- und Ausgaben:** Ein Schritt lässt sich zwischen zwei Executions vergleichen, auch zwischen DEV und PROD.
- **Zeitachse:** Sie entsteht aus den Zeitstempeln im Verlauf der Execution. Kurze Schritte werden zusammengefasst.
  Unter-Executions eines Map Runs stehen im Bereich daneben, nicht als eigene Zeilen.
- **Aktionen:** Go prüft vor jedem Schreibzugriff die Schutzstufe der Stage, unabhängig von der Oberfläche. Neue
  Executions bekommen ihren Namen von der App, damit eine wiederholte Anfrage nicht zwei startet. Beendete Executions und
  Tasks tragen den Vermerk „Stopped with cloudCommander“.
- **Neu deployen:** Es startet ein Deployment mit derselben
  Revision oder einer anderen, die man in der Rückfrage wählt, zum Beispiel einer früheren.
- **Task Definitions:** Ein Umschalter in ECS wechselt zwischen Clustern und Task Definitions. `ListTaskDefinitionFamilies` nennt nur die Namen,
  Revision und Größe liest die App einzeln für die sichtbaren Zeilen. „Verwendet von“ kommt aus Services und laufenden Tasks und gilt eine
  Minute. State Machines und Zeitpläne, die Tasks starten, kennt ECS nicht. Umgebungsvariablen zeigen nur der Vergleich der Revisionen und
  die JSON-Ansicht. Diese gibt eine Revision so wieder, wie `DescribeTaskDefinition` sie liefert, auch zum Kopieren.
- **Revisionen:** Im ECS-Service lassen sich zwei Revisionen der Task-Definition vergleichen. Gibt es nur eine, wird sie
  allein gezeigt. Container, Variablen und
  Secrets sind dabei nach Namen geordnet. Angaben, die sich in jeder Revision unterscheiden, sind ausgelassen.
- **ECS-Service:** Frühere Deployments kommen aus `ListServiceDeployments`, CPU und Speicher aus CloudWatch-Metriken.

### Lambda

- **Kennzahlen:** `GetMetricData` liefert Aufrufe, Fehler, Dauer und Drosselung für alle Funktionen einer Liste in wenigen
  Abfragen. Den belegten Speicher kennt CloudWatch ohne Lambda Insights nicht, er kommt aus den `REPORT`-Zeilen der Logs. In der
  Liste lädt ihn die App deshalb nur für sichtbare Zeilen.
- **Aufrufe:** AWS führt keine Liste davon. Die App sucht mit `FilterLogEvents` die `REPORT`-Zeilen, die neuesten zuerst,
  und lädt schrittweise nach. Solange Seiten fehlen, sagt die Ansicht das.
- **Fehler eines Aufrufs:** Sicher erkennt die App Timeouts, Abstürze und Fehler in Python, Node.js und Go. Java und andere Runtimes
  schreiben einen zurückgegebenen Fehler nicht immer ins Log. Solche Aufrufe heißen „Beendet“ statt „Erfolgreich“, die genaue Zahl
  der Fehler kommt aus CloudWatch. Zählt CloudWatch mehr, als im Log zu erkennen sind, sagt die Ansicht das.
- **Zahl der Kaltstarts:** Dafür hat CloudWatch keine Kennzahl. Die App zählt sie mit `FilterLogEvents` im Log des ganzen Zeitraums, alle
  5 Minuten. Das kostet nichts, dauert bei großen Logs aber. Nach 100 Seiten hört sie auf und zeigt die Zahl mit einem Plus, zum Beispiel „120+“.
- **Filter der Aufrufe:** Bei „Fehler“, „Kaltstarts“ oder einer Request-ID lädt die App ältere Aufrufe von selbst nach, bis 50 weitere
  Treffer da sind, 20.000 Aufrufe durchsucht sind oder der Zeitraum zu Ende ist. Die Suche lässt sich anhalten und fortsetzen.
- **Kosten:** CloudWatch berechnet jede abgefragte Kennzahl, vier je Funktion. Die App fragt sie deshalb nur alle 5 Minuten ab, den Rest
  jede Minute.
- **Zeitraum:** Voreinstellung 24 Stunden. Er gilt je Stage für die Liste und die Funktion daneben und wird gemerkt.
- **Spalten der Liste:** Auslöser und Speicher brauchen je Funktion mehrere Abfragen. Die App lädt sie nur für sichtbare Zeilen, und die Suche
  findet Auslöser nur dort, wo sie schon geladen sind.
- **Gemeinsame Log-Gruppen:** Mehrere Funktionen können in dieselbe Log-Gruppe schreiben. Der Name im Log-Stream trennt sie.
- **Noch mit echten Daten zu prüfen:** ob CloudWatch einen Zeitraum von einem Tag ab der angefragten Startzeit rechnet, wie in den
  Beispielen von AWS, oder ab Mitternacht UTC. Dann würden Median und p95 einen Teil der 24 Stunden auslassen.
- **Veraltete Runtimes:** AWS liefert das nicht über die API. Die Daten stehen in `internal/lambda/runtimes.go` und sind aus der
  Dokumentation übernommen, neue Runtimes müssen dort ergänzt werden.
- **Log eines Aufrufs:** Die Zeilen seines Log-Streams zwischen `START` und `REPORT`. Nach der Request-ID zu suchen reicht nicht,
  weil eigene Ausgaben sie oft nicht enthalten.
- **Von der Execution zum Log:** Der Verlauf nennt meistens die Request-ID, wenn der Schritt `lambda:invoke` nutzt. Fehlt sie, zum
  Beispiel bei Fehlern in Node.js oder wenn die State Machine die Funktion direkt über ihren ARN aufruft, sucht die App über Funktion
  und Zeit. Sie zeigt das Log nur, wenn genau ein Aufruf passt, sonst sagt sie, dass es nicht eindeutig ist.
- **Vom Aufruf zur Execution:** Lambda vermerkt das nicht. Die App merkt sich die Request-IDs aus allen Verläufen, die sie gelesen hat,
  und bietet sonst „Execution suchen“ an, wie bei den ECS-Tasks. Ohne Request-ID im Verlauf findet auch die Suche nichts.
- **Auslöser:** Aus `ListEventSourceMappings` (SQS, DynamoDB, Kinesis), der Policy der Funktion (S3, SNS, API Gateway,
  EventBridge) und den Definitionen der State Machines. Nicht zu erkennen sind Zeitpläne des EventBridge Scheduler und State Machines, die
  den Namen der Funktion erst aus der Eingabe lesen.
- **Andere Accounts und Regionen:** Ruft eine State Machine dort eine Funktion auf, zeigt die App nur den Schritt, nicht die Funktion.
- **Aufrufen:** `Invoke` wartet auf die Antwort, bis zu 15 Minuten. Automatische Wiederholungen des SDK sind dafür aus, sonst könnte die
  Funktion zweimal laufen. Der Aufruf läuft in Go weiter, auch wenn man die Ansicht oder das Fenster wechselt. Die Oberfläche fragt alle
  20 Sekunden neu nach der Antwort, statt eine Anfrage so lange offen zu halten. Aufgerufen wird immer `$LATEST`. Das Event bleibt für den
  nächsten Aufruf im Speicher, aber nicht auf der Platte, weil es Geheimnisse enthalten kann.

### ECR

- **Images:** Die Liste nennt alle Images mit Status ACTIVE, das Archiv fehlt. „Neuestes Image“ ist das zuletzt hochgeladene mit Tag.
  Signaturen und Ähnliches zählen nicht als Image. Bei Images für mehrere Plattformen stehen der Index und seine Teile einzeln in der
  Liste, die Teile meist ohne Tag. Die Größe eines Repositorys ist die Summe der Images. AWS speichert gemeinsame Layer nur einmal und
  berechnet deshalb weniger.
- **Kein `BatchGetImage`:** Docker ruft es bei jedem Pull auf, um das Manifest zu lesen. Liest die App damit Manifeste, könnte das als
  Pull zählen und Images vor Lifecycle-Regeln schützen, die nach dem letzten Pull gehen. Welche Teile zu einem Index gehören, weiß die
  App deshalb nicht.
- **Schwachstellen:** Die Zahlen kommen je Image aus `DescribeImageScanFindings`. Die Zusammenfassung in `DescribeImages` füllt die
  aktuelle Basisprüfung von ECR nicht. Bei der Basisprüfung zeigt die App keine Version, in der etwas behoben ist, bei Amazon
  Inspector schon. Was ECR für einen Index meldet, ist nicht dokumentiert und mit einem echten Account zu prüfen.
- **Laden der Liste:** Je Repository sind zwei bis drei Abfragen nötig. Bis zu 100 Repositories liest die App alle, darüber nur die
  sichtbaren, außer ein Filter oder die Suche braucht alle. Go merkt sich eine Übersicht fünf Minuten, „Aktualisieren“ liest neu.
- **Läuft in:** ECS meldet je Container den Digest des Images, Lambda die aufgelöste Adresse (`GetFunction`), auch für Versionen hinter
  einem Alias. Die App sammelt beides aus allen angemeldeten Stages, höchstens alle fünf Minuten oder bei „Aktualisieren“. Es zählen nur
  laufende Tasks. Ein nächtlicher Job, den eine State Machine startet, fehlt dazwischen. Fehlt ein Recht, steht dort „Unvollständig“, und
  das Repository gilt nicht als unbenutzt.
- **Vergleich der Stages:** Die Adresse des Images nennt Account und Repository. Gemessen wird am neuesten Image, das in einer der Stages
  läuft: Der Rückstand ist die Zahl der Images, die nach dem eigenen bis zu diesem hochgeladen wurden. Hat jede Stage ihre eigene
  Registry, sucht die App den Digest im gleichnamigen Repository, danach den Tag, aber nie `latest`. Findet sie beides nicht, oder ist das
  Image gelöscht, steht dort „nicht vergleichbar“ statt einer geratenen Zahl.
- **Mehrere Plattformen:** AWS dokumentiert nicht, ob ECS den Digest des Index oder den des Teils meldet. Die App rechnet mit beidem: Ein
  Image ohne Tag ordnet sie dem Index zu, der bis zu zehn Minuten danach hochgeladen wurde, am liebsten dem mit dem Tag aus der Adresse.
- **Löschen:** Einzelne Images über ihren Digest, zu bestätigen mit dem Namen des Repositorys. Go liest direkt vorher alle angemeldeten
  Stages neu und lehnt ab, wenn eine das Image benutzt, ihr Task über den Tag dieses Image laden würde oder es Teil eines benutzten
  Index ist. Lässt sich eine angemeldete Stage nicht lesen, löscht die App nichts. Nicht angemeldete Stages nennt der Dialog nur.
  Services ohne laufende Tasks und Jobs, die nur ab und zu laufen, erkennt die App nicht und sagt das im Dialog.

### EC2

- **Name:** Der Tag `Name`. Instanzen einer Auto Scaling Group heißen oft gleich, dann hängt die App in Titeln, Seitenleiste und Suche die
  letzten 8 Zeichen der ID an. Ohne den Tag steht dort die ID.
- **Prüfungen:** `DescribeInstanceStatus` nennt sie nur für laufende Instanzen: Instanz, System von AWS, angehängte Volumes und, falls
  eingerichtet, die Anwendung. Seit wann eine Prüfung fehlschlägt, sagt AWS, seit wann sie besteht, nicht. Dort bleibt „Seit“ leer.
- **CPU:** Der Mittelwert über fünf Minuten. CloudWatch liefert ihn einige Minuten verspätet, deshalb zählt in der Liste der neueste Wert
  der letzten 20 Minuten. Die Details zeigen drei Stunden.
- **Speicher:** Steht im Namespace `CWAgent`, unter Linux als `mem_used_percent`, unter Windows als `Memory % Committed Bytes In Use`.
  Die App sucht die Dimensionen mit `ListMetrics` über die Instanz-ID. Meldet der Agent nur den Hostnamen, was ohne
  `append_dimensions` der Fall ist, oder nutzt er einen eigenen Namespace, findet sie nichts. Der Hostname wäre nicht eindeutig.
- **Systemprotokoll:** `GetConsoleOutput`. AWS hebt nur das Ende auf. Den neuesten Stand kennen nur Typen mit Nitro, bei anderen ist er oft
  so alt wie der letzte Start. Daher steht die Uhrzeit daneben.
- **Stoppen:** Die Rückfrage warnt bei einer Auto Scaling Group, bei einem Instance Store, dessen Daten verloren gehen, und bei einer
  öffentlichen IP-Adresse, weil sich die ohne Elastic IP ändert. Lässt sich nicht lesen, ob es lokale Platten gibt, sagt sie das.
- **Neu starten:** Ohne automatische Wiederholungen des SDK, sonst könnte die Instanz zweimal neu starten.
- **Name zum Bestätigen:** Der Tag `Name`, ohne ihn die letzten 8 Zeichen der Instanz-ID.

### SQS

- **Zahlen:** `GetQueueAttributes` nennt je Queue, wie viele Nachrichten bereit, in Bearbeitung und verzögert sind, immer nur ungefähr. Alter
  der ältesten Nachricht und Verläufe kommen aus CloudWatch, zwei Kennzahlen je Queue, deshalb nur alle 5 Minuten. Für Queues, die lange
  niemand benutzt, meldet AWS keine.
- **Verbraucher:** Nur Lambda-Funktionen, aus `ListEventSourceMappings`. Welche ECS-Tasks aus einer Queue lesen, weiß AWS nicht.
- **Queues als URL:** `ListQueues` liefert nur URLs, damit sind Seitenleiste und Suche mit einer Abfrage gefüllt. Eine DLQ liegt immer in
  demselben Account und derselben Region, ihre URL ergibt sich aus dem Namen.
- **Nachrichten abrufen:** Bis zu 10 auf einmal, eine Minute lang für andere unsichtbar, in einer DLQ fünf. Beim Schließen der Ansicht
  gibt die App sie wieder frei. Löschen geht nur, solange sie reserviert sind, sonst wäre nicht sicher, dass AWS sie wirklich löscht.
- **Zurückspielen:** `StartMessageMoveTask` nimmt immer alle Nachrichten und bringt sie in die Queue zurück, aus der sie kamen. Vorher gibt
  die App die abgerufenen frei, weil AWS reservierte nicht verschiebt. Der Fortschritt steht in der Ansicht, anhalten geht mit Rückfrage.
- **Senden, Leeren und Zurückspielen** laufen ohne automatische Wiederholungen des SDK, sonst könnte eine Nachricht doppelt ankommen.
- **Mögliche Ursache:** Die Lambda-Funktionen, die aus den Quellen einer DLQ lesen, mit ihren Fehlern der letzten 24 Stunden.
- **Name zum Bestätigen:** Der Name der Queue.

### Parameter Store

- **Liste:** Ordner nach dem Pfad im Namen, wahlweise flach. Normale Werte stehen in der Liste, die Suche findet auch sie.
- **Verwendet von:** ECS-Services und Tasks aus den `secrets` ihrer Task-Definitionen, auch denen für das Log, dazu ECS und Lambda, wenn der
  Name oder der ARN in einer Umgebungsvariable steht. Von den Variablen behält die App nur Werte, die mit `/` beginnen oder ein ARN von SSM
  sind, denn andere können geheim sein. Wer einen ganzen Ordner liest, wird nicht erkannt. Das Ergebnis gilt je Stage eine Minute.
- **Version eines Tasks:** Aus seiner Startzeit und dem Verlauf. Wurde der Parameter geändert, während der Task startete, gilt sie als unklar.
  Eine neue Version mit gleichem Wert zählt nicht als alter Wert, bei geheimen Werten weiß die App das nicht.
- **Werte der Liste:** Je zehn auf einmal. Verbietet eine Richtlinie einen davon, fehlen vermutlich alle zehn. Die Oberfläche muss das
  sagen. Die Detailansicht liest jeden Wert einzeln und zeigt ihn trotzdem.
- **Inhalt im Fenster:** Wie bei den Secrets, über das Kontextmenü des Parameters und seiner Versionen. Nur geheime Werte schließen sich nach
  einer Minute, normale bleiben offen. Ob ein Wert geheim ist, sagt AWS beim Lesen.
- **Geheime Werte vergleichen:** Go entschlüsselt beide und meldet nur, ob sie gleich sind. Die Oberfläche bekommt sie dabei nie.
- **Aktualisieren:** Die Liste liest alle 5 Minuten neu, weil sich alle im Account das Abfragelimit teilen. Nach einer Änderung liest sie eine
  Minute lang alle 20 Sekunden.
- **Alter Wert:** ECS liest Parameter und Secrets nur beim Start eines Tasks. Tasks, die vor der letzten Änderung gestartet sind, laufen
  noch mit dem alten Wert, die App bietet dann ein neues Deployment an. Welchen Wert eine Lambda-Funktion nutzt, ist nicht bekannt.
- **Wiederherstellen** schreibt den alten Wert als neue Version.
- **Ändern** schickt alles außer dem Wert unverändert mit, vor allem den KMS-Schlüssel. Sonst nähme AWS den Standardschlüssel. Hat inzwischen
  jemand anderes den Parameter geändert, lehnt Go ab. AWS selbst prüft das nicht.
- **Ändern, Wiederherstellen und Löschen** laufen ohne automatische Wiederholungen des SDK.
- **Löschen** gilt sofort und für alle Versionen. Die Rückfrage nennt, wer den Parameter verwendet, denn ohne ihn startet ECS keine neuen Tasks.
- **Name zum Bestätigen:** Der ganze Name mit Pfad.

### Secrets Manager

- **Rotation:** AWS nennt keinen Fehlschlag. Liegt die nächste Rotation in der Vergangenheit, gilt sie als überfällig. Eine Version, die nur
  `AWSPENDING` ist, zeigt eine angefangene Rotation. Von dort geht es zum Log der Funktion, die rotiert.
- **Aktualität:** Die Liste von AWS kennt Änderungen erst nach bis zu 5 Minuten, die Details sofort. Nach einer Aktion gelten die Details.
- **Vorgemerkte Löschung:** AWS beschreibt das Datum einmal als Zeitpunkt der Vormerkung und einmal als den der Löschung. Was stimmt, ist noch
  mit echten Daten zu prüfen, bevor die Oberfläche ein Datum nennt.
- **Verwaltete Secrets und Kopien:** Manche Secrets gehören einem AWS-Dienst wie RDS, andere sind Kopien aus einer anderen Region. Das Paket
  liefert beides, damit die Oberfläche dort keine unpassenden Aktionen anbietet.
- **Zuletzt abgerufen:** AWS nennt nur den Tag. Ab 90 Tagen ist das Secret markiert.
- **Anzeigen:** Auch die Namen der Felder kennt die App erst nach dem Abruf. AWS protokolliert ihn in CloudTrail. Offen stehen dann nur Felder, die
  üblicherweise harmlos sind, wie `username`, `host` und `port`. Alle anderen deckt man einzeln auf.
- **Inhalt im Fenster:** Das Kontextmenü eines Secrets, seines Werts und seiner Versionen zeigt den ganzen Inhalt, JSON formatiert. Anders als in
  den Details stehen Passwörter dort offen, weil man den Inhalt ausdrücklich verlangt. Auch dieses Fenster schließt sich nach einer Minute.
  Kopieren nimmt den Text genau so, wie AWS ihn speichert.
- **Verwendet von:** Wie beim Parameter Store. Aus Umgebungsvariablen behält die App nur Werte, die der Name eines vorhandenen Secrets oder ein
  ARN sind. Gibt es keine Erlaubnis für die Liste, zählen nur ARNs. In den `secrets` einer Task-Definition zählt nur der ARN, denn einen bloßen
  Namen hält ECS für einen Parameter. Dazu kommen die Zugangsdaten für private Registries, dort auch als Name, und für FSx-Laufwerke. Task-Definitionen können eine Version fest nennen, dann gilt ihr Wert nicht als alt.
- **Alter Wert:** AWS nennt nicht, seit wann eine Version die aktuelle ist. Frühestens ist sie es seit ihrer Entstehung, spätestens seit dem Ende
  der Rotation, die sie angelegt hat, sonst seit der letzten Änderung am Secret. Tasks, die dazwischen gestartet sind, gelten als unklar. Hat
  jemand eine ältere Version zurückgeholt oder fehlen die Daten der Versionen, ist auch der Anfang unbekannt.
- **Log der Rotation:** Welche Log-Gruppe die Funktion nutzt, weiß nur sie selbst. Die App fragt erst beim Klick danach.
- **Hängende Rotation:** Ist eine angefangene Rotation nach einer Stunde nicht fertig, gilt sie als gescheitert, vorher als laufend.
- **Ändern:** Bei einem JSON-Objekt Feld für Feld. Dafür liest die App den bisherigen Wert, zeigt aber nur die harmlosen Felder. Geheime ersetzt
  man, ohne den alten Wert zu sehen, oder man bearbeitet das Ganze als Text. Ist inzwischen eine andere Version die aktuelle, lehnt Go ab.
  Die Datenbank ändert sich nicht mit, darauf weist die Rückfrage hin. Secrets, die kein Text sind, ändert die App nicht.
- **Jetzt rotieren:** Startet die eingerichtete Rotation und ändert an ihr nichts. Laut AWS schlägt das fehl, solange eine frühere noch offen ist.
- **Verwaltete Secrets und Kopien ändern:** Verwaltete kann man nur rotieren, Kopien gar nicht. Hat ein Secret Kopien, müssen sie vor dem Löschen
  in AWS entfernt werden.
- **Alle Aktionen** laufen ohne automatische Wiederholungen des SDK.
- **Löschen:** Nur mit Frist von 7 bis 30 Tagen, Voreinstellung 30. So lange lässt es sich zurücknehmen.
- **Name zum Bestätigen:** Der Name des Secrets.

### SNS

- **Zahlen:** Veröffentlicht, zugestellt, gefiltert und fehlgeschlagen kommen aus CloudWatch, nur je Topic und nicht je Abonnement.
- **Mögliche Ursache:** Liegen in der Dead-Letter-Queue eines Abonnements Nachrichten, nennt die App es als wahrscheinlichen Grund für Fehler,
  aber nur, wenn in den letzten 3 Stunden Zustellungen gescheitert sind. Sonst können die Nachrichten alt sein.
- **E-Mail-Adressen** zählt die Liste nur. Die Details nennen sie.
- **Aktualisieren:** Die Liste alle 5 Minuten, die Details jede Minute, bei mehr als 20 Abonnements alle 5.
- **Vorschau beim Senden:** Die App wertet die Filter der Abonnements selbst aus, nach der Dokumentation von AWS. Wo diese schweigt, zum Beispiel ob
  der Text „5“ zur Zahl 5 passt, antwortet sie mit „unsicher“. Bei `anything-but` und Listen widersprechen sich dort Text und Beispiele. Die App
  folgt den Beispielen: Ein Element, das nicht ausgeschlossen ist, genügt. Attribute haben einen Typ, denn Zahlenvergleiche brauchen `Number`.
- **Abonnements in der Liste:** `ListSubscriptions` nennt alle des Accounts auf einmal, aber nicht die anderer Accounts. Bevor die App sagt, dass
  niemand empfängt, fragt sie beim Topic nach der Anzahl. Die Details kennen alle, höchstens die ersten 100, denn jedes braucht eine eigene Abfrage. AWS erlaubt
  davon 30 je Sekunde für den ganzen Account, deshalb verteilt die App sie.
- **Rechte anderer Accounts:** Filter und Dead-Letter-Queue eines fremden Abonnements sind meist nicht lesbar. Das steht dann beim Abonnement.
- **Adressen:** Von einer URL gibt es zusätzlich nur den Host als Namen, weil ihr Pfad geheim sein kann. Kennwörter darin entfernt Go.
- **Alarme:** Die an das Topic melden, auch zusammengesetzte.
- **Senden** läuft ohne automatische Wiederholungen des SDK, wie bei SQS.
- **Name zum Bestätigen:** Der Name des Topics.

### API Gateway

- **Arten:** REST, HTTP und WebSocket. Dafür gibt es bei AWS zwei Schnittstellen, `apigateway` für REST und `apigatewayv2` für die anderen.
- **Zahlen:** Aufrufe, 4xx, 5xx und Latenz kommen aus CloudWatch, je API-Stage. Je Route gibt es sie nur mit detaillierten Metriken. Sind
  die aus, steht das statt der Zahlen da.
- **Aufrufe:** Stehen im Zugriffs-Log der API-Stage. Ist es aus, sagt die App das. Sein Format legt jeder selbst fest, die App liest nur JSON.
- **Format:** Die App sucht in der Vorlage des Zugriffs-Logs, wo welche Variable steht, auch verschachtelt und ohne Anführungszeichen. Nötig ist
  nur `$context.status`. Enthält es `$context.apiId` oder `$context.stage`, fallen Einträge anderer APIs im selben Log heraus.
- **Auswahl der Aufrufe:** Alle, 5xx, 4xx oder ab 1 Sekunde, dazu Suche nach Route, IP oder ID. CloudWatch filtert vor, die App prüft jeden Eintrag
  noch einmal. Ein Abruf liest höchstens 20.000 Einträge, danach geht es auf Knopfdruck weiter. Zeitraum und Auswahl gelten je Stage.
- **Vom Aufruf zum Lambda-Log:** Die ID des Lambda-Aufrufs steht in `$context.integration.requestId` oder `$context.awsEndpointRequestId`. Fehlt sie im
  Format, vergleicht die App die Zeiten und zeigt das Log nur, wenn es eindeutig ist. Die Funktion folgt aus dem heutigen Ziel der Route.
- **Zurücksetzen:** Stellt die API-Stage auf ein anderes Deployment um. Vorgewählt ist das vor dem heutigen, auch der Weg zurück zu einem neueren
  geht so. Die Rückfrage nennt die Routen, die dadurch entfallen. Das weiß AWS nur bei REST-APIs, und nicht, ob sich die Ziele unterscheiden.
  Hat inzwischen jemand anderes das Deployment gewechselt, lehnt Go ab. Bei API-Stages mit automatischem Deployment bietet die App es nicht an.
- **Canary:** Beantwortet ein Canary einen Teil der Aufrufe mit einem eigenen Deployment, bleibt er beim Zurücksetzen bestehen. Die Details und die
  Rückfrage weisen darauf hin.
- **Adressen:** Die eigenen Domains aller APIs kommen aus `apigatewayv2`, auch die der REST APIs. Die Details lesen sie höchstens alle 5 Minuten
  neu, weil jede Domain eine eigene Abfrage braucht.
- **Aktualisieren:** Liste, Details und Zahlen alle 5 Minuten.
- **CORS:** Routen mit `OPTIONS`, die API Gateway selbst beantwortet, zählt die App nur. Sie stünden sonst bei jedem Pfad.
- **Limit:** AWS erlaubt 10 Abfragen je Sekunde für den ganzen Account. Die App verteilt ihre deshalb, wie bei SNS.
- **Gleicher Name:** CloudWatch kennt REST APIs nur über ihren Namen, ohne Umlaute und andere Sonderzeichen. Heißen zwei gleich und haben
  eine gleichnamige API-Stage, sind ihre Zahlen zusammengezählt. Die Liste kennzeichnet sie.
- **Routen einer REST API:** Es gelten die des Deployments. Ihre Ziele nennt AWS nur im heutigen Stand der API, der neuer sein kann. Bei HTTP
  und WebSocket kennt AWS auch die Routen nur im heutigen Stand.
- **Ziele:** Aus URLs entfernt Go Kennwörter und Parameter, weil sie geheim sein können. Variablen der API-Stage sind eingesetzt.
- **WebSocket:** Gezählt werden Nachrichten statt Aufrufe. Fehler des Ziels gelten alle als 5xx, die Latenz ist die des Ziels.
- **Noch mit echten Daten zu prüfen:** Ob CloudWatch das Muster `%^5%` für einen Status in Anführungszeichen annimmt, ob die
  ID des Lambda-Aufrufs bei allen Arten von APIs stimmt, ob die Links zur AWS-Konsole stimmen, ob `apigatewayv2` auch Domains vom Typ „Edge“ nennt, wie CloudWatch die Routen `$default`, `ANY` und die
  von WebSocket APIs nennt, und ob AWS die Drosselung immer mitschickt, wenn nur die Metriken eingeschaltet sind.
- **Name zum Bestätigen:** Der Name der API.

### DynamoDB

- **Anzahl und Größe** der Tabellen aktualisiert AWS nur etwa alle 6 Stunden. Die Liste sagt das.
- **Einträge lesen:** Nur auf Knopfdruck, denn jedes Lesen kostet. Das Ergebnis nennt die gelesenen Einträge und die verbrauchten Leseeinheiten.
  Ein Filter wirkt erst nach dem Lesen und spart nichts. Ein Scan lädt deshalb Seite für Seite, nie die ganze Tabelle von selbst.
- **Seiten:** Ohne Filter 100 Einträge, mit Filter bis zu 1 MB je Anfrage, weil dann oft die meisten nicht passen.
- **Ergebnis behalten:** Geht man von einem Eintrag zu einer Ressource und zurück, ist das Ergebnis noch da, denn erneutes Lesen kostet wieder.
- **Letzte Abfragen:** Die App merkt sich je Stage und Tabelle fünf, samt den gesuchten Werten, in `table-queries.json`. Ergebnisse speichert sie nicht.
- **Filter:** Text, Zahl und Boolean findet die App gleichermaßen, weil man den Typ eines Attributs oft nicht kennt. `5` findet `"5"` und `5`.
- **Indizes ohne alle Attribute:** Den ganzen Eintrag lädt die App erst auf Knopfdruck aus der Tabelle. Vektor-Indizes brauchen andere Abfragen und fehlen.
- **Verwendet von:** Umgebungsvariablen von ECS und Lambda mit dem Namen oder der ARN der Tabelle, und die Schritte von State Machines des Typs
  Standard. Andere Werte aus den Variablen behält die App nicht.
- **Links:** Werte, die der ARN oder die URL einer bekannten Ressource sind, öffnen sie direkt.
- **Zahlen in Einträgen** bleiben Text, damit beim Ändern keine Stelle verloren geht.
- **Ändern und Löschen** nur, wenn der Eintrag noch so ist wie beim Öffnen. Das prüft AWS mit einer Bedingung. Die Rückfrage zeigt den alten
  und neuen Wert und nennt die Funktionen, die über den Stream davon erfahren.
- **Was verglichen wird:** Alle Attribute, die beim Lesen da waren. Geschrieben werden nur die geänderten, damit ein Attribut, das jemand
  inzwischen ergänzt hat, nicht verloren geht. Bei sehr vielen Attributen (etwa ab 150) lehnt AWS die lange Bedingung ab.
- **Bearbeiten** als übliches JSON. Mengen und Binärwerte kennt es nicht, sie behalten den Typ, den sie im alten Eintrag haben. Ist das nicht
  eindeutig, verlangt die App die Ansicht „Mit Typen“, das JSON von DynamoDB. Go liest den Text, weil JavaScript lange Zahlen rundet.
- **Anlegen** nur, wenn es den Schlüssel noch nicht gibt. Den Schlüssel eines Eintrags kann man nicht ändern.
- **Alle Aktionen** laufen ohne automatische Wiederholungen des SDK.
- **Aktualisieren:** Liste, Details und Zahlen alle 5 Minuten. Die Sicherungen kommen nach der Liste und nur alle 30 Minuten, weil AWS nur 10 dieser
  Abfragen je Sekunde erlaubt.
- **Verbrauch je Minute:** Der letzte Wert aus CloudWatch. Bei fester Kapazität steht daneben, wie viel Prozent davon das sind.
- **Gedrosselt:** CloudWatch zählt die Tabelle und jeden globalen Index einzeln. Die Liste addiert sie, die Details trennen sie. Ist ein globaler
  Index ausgelastet, lehnt AWS auch das Schreiben in die Tabelle ab.
- **Verbrauch:** Die Zahlen der Tabelle enthalten nicht, was ihre globalen Indizes verbrauchen.
- **Schlüssel:** Globale Indizes können bis zu vier Attribute für die Partition und vier für die Sortierung haben.
- **Stream:** Wer ihn liest, weiß nur Lambda. Die ARN bleibt nach dem Ausschalten vermutlich noch stehen, deshalb zählt nur, ob er eingeschaltet ist.
- **Name zum Bestätigen:** Der Name der Tabelle.

### RDS

- **Liste:** Instanzen von Aurora stehen unter ihrem Cluster. Eine gestoppte Datenbank startet AWS nach 7 Tagen von selbst, das Datum steht dabei.
- **Speicher voll:** Die App rechnet den Verlauf der letzten 14 Tage weiter und nennt das als Schätzung. Aurora wächst mit, dort entfällt es.
  Sie zieht eine Gerade durch die Werte je Stunde und braucht dafür mindestens einen Tag. Wird plötzlich viel frei, weil jemand vergrößert oder
  aufgeräumt hat, beginnt die Rechnung neu. Liegt das Ende mehr als ein Jahr entfernt, nennt die App nichts.
- **Speicher knapp:** Weniger als 10 % sind frei, oder er ist nach der Schätzung in weniger als 7 Tagen voll. Kann RDS ihn noch selbst vergrößern,
  zählt die Datenbank nicht dazu. Status `storage-full` zählt immer.
- **Zählung:** Ein Cluster zählt mit seinen Instanzen als eine Datenbank. Passt nur eine Instanz zum Filter, bleibt ihr Cluster darüber stehen.
- **Aktualisieren:** Liste, Details, Ereignisse und Zahlen alle 5 Minuten, der freie Speicher jede Stunde. Wechselt gerade ein Status, liest die App
  Liste und Details alle 30 Sekunden.
- **Andere Dienste:** DocumentDB und Neptune nutzen dieselbe Schnittstelle von AWS. Die App lässt sie weg.
- **Ereignisse** hebt AWS 14 Tage auf.
- **Ausstehende Änderungen:** Die App nennt, was erst bei der nächsten Wartung oder einem Neustart gilt. Von einem neuen Passwort nennt sie nur,
  dass es aussteht.
- **Verwendet von:** Wie bei den Secrets, hier über den Endpoint in Umgebungsvariablen und über das Secret mit den Zugangsdaten. Andere
  Werte aus den Variablen behält die App nicht. Steht der Endpoint in einer Adresse, behält sie nur den Host, denn daneben kann ein Passwort stehen.
- **Endpoints im Cluster:** Zum Schreiber zählt auch der Endpoint des Clusters, zu den Lesern der zum Lesen, zu beiden die eigenen Endpoints. Die
  einzige Instanz eines Clusters ist beides. Das
  Secret teilen sich alle. Der Cluster zählt auch die Endpoints seiner Instanzen.
- **Nicht gefunden** werden Programme, die über einen RDS Proxy oder einen eigenen DNS-Namen gehen oder den Endpoint aus einem selbst angelegten
  Secret lesen. Die Ansicht sagt das.
- **Snapshot:** Von einer einzelnen Instanz oder einem ganzen Cluster, nicht von einer Instanz darin. Die App schlägt einen Namen mit Datum und
  Uhrzeit vor. Die Details listen die von Hand erstellten mit Fortschritt auf, den die App alle 10 Sekunden
  liest, solange einer läuft. AWS nennt den Fortschritt in Prozent, aber keine Restzeit. Löschen kann die App sie nicht.
- **Neustart:** Einzelne Instanzen, auch die von Aurora. Cluster mit Multi-AZ startet AWS nur als Ganzes neu, das bietet die App nicht an. Failover gibt
  es nur bei Instanzen mit Multi-AZ, er ist nicht vorgewählt. Die Rückfrage nennt offene Verbindungen und wer die Datenbank verwendet.
- **Beide Aktionen** gehen nur, solange die Datenbank verfügbar ist oder RDS ihren Speicher ordnet, und laufen ohne automatische Wiederholungen des SDK.
- **Logs:** Nur, wenn die Datenbank sie an CloudWatch schickt. Sonst steht das da.
- **Inhalte der Datenbank** zeigt die App nicht. Sie ist meist nur im VPC erreichbar.
- **Name zum Bestätigen:** Der Name der Instanz.

### ElastiCache

- **Arten:** Valkey, Redis OSS und Memcached, mit eigenen Knoten oder Serverless. Serverless wächst mit, dort steht die Größe statt der Prozente.
- **Voller Speicher:** Verdrängt der Cache Einträge, nennt die App seit wann und wie sich die Trefferquote seitdem verändert hat.
- **Speicher voll:** Der Cache verdrängt Einträge, oder mindestens 90 % sind belegt. Bei Serverless zählt nur die Verdrängung.
- **Verwendet von:** Wie bei RDS, hier über die Endpoints in Umgebungsvariablen: den des Caches, den zum Lesen und die der Knoten. Bei mehreren
  Shards nennt AWS die der Knoten nicht. Von einer Adresse behält die App nur den Host.
- **Ohne Replikat:** Mindestens ein Knoten, dessen Einträge sonst niemand hat. Memcached zählt immer dazu, Serverless nie.
- **Link zur Konsole:** Nur Caches mit Shards führen direkt zu ihrer Seite, andere zur Übersicht.
- **Verdrängung:** Sie gilt als andauernd, wenn es in den letzten 30 Minuten eine gab. Ihr Beginn ist die erste nach mindestens 30 Minuten ohne. Liegt
  er in den ersten 30 Minuten der Zahlen, kann sie auch schon früher begonnen haben, denn die App liest nur 3 Stunden.
- **Speicher:** Die Prozente sind die des vollsten Knotens, weil schon ein voller Shard Einträge verliert. Bei Memcached rechnet die App sie aus dem
  belegten und dem freien Speicher aus. Dort kann er schon etwas vor 100 % Einträge verdrängen, weil er auch Platz für die Verwaltung braucht.
- **Trefferquote:** Treffer und Fehlgriffe aller Knoten zusammen.
- **Rollen der Knoten:** Bei mehreren Shards nennt AWS nicht, wer Primary ist. Die App liest es aus den Zahlen der Knoten (`IsMaster`). Sie sind einige
  Minuten alt, deshalb liest die App sie nach einem Failover 10 Minuten lang jede Minute.
- **CPU:** Bei Valkey und Redis OSS die der Engine, weil ein einzelner Thread die meiste Arbeit macht. Bei Memcached die des Servers.
- **Failover testen:** Nur mit Replikat und automatischem Failover. AWS erlaubt es für höchstens 15 Shards in 24 Stunden.
  Immer ein einzelner Shard, den man bei mehreren auswählt. Bei mehreren Replikaten entscheidet AWS, welches übernimmt, die Rückfrage nennt alle. Es
  geht nur, solange der Cache verfügbar ist, und läuft ohne automatische Wiederholungen des SDK.
- **Schlüssel und Werte** zeigt die App nicht. Der Cache ist meist nur im VPC erreichbar.
- **Name zum Bestätigen:** Der Name des Caches.

### Dashboards aus CloudWatch

- **Quelle:** `GetDashboard` liefert den Aufbau als JSON. `internal/dashboards/body.go` löst die Kurzschreibweise der Metriken (`"."` und
  `"..."`) auf. Ein Widget, das die App nicht versteht, sagt das und verlinkt auf die Konsole, die anderen bleiben lesbar.
- **Was die App zeigt:** Metriken samt Ausdrücken und Suchen, Alarme, Text und Logs Insights. Kreise, Balken und Tachos werden zu Balken mit
  Zahl. Hat ein Diagramm zwei Achsen, werden daraus zwei Diagramme, weil zwei Skalen in einem täuschen. Eigene Widgets führen eine
  Lambda-Funktion aus, die App zeigt sie nicht.
- **Regionen:** Dashboards gehören zum Account, ihre Widgets dürfen verschiedene Regionen nutzen. Die App fragt jede Region einzeln.
- **Schrittweite:** Die des Autors. Ergäbe das mehr als 400 Werte je Linie oder hat AWS die feinen Werte schon verworfen, wird sie größer.
- **Kosten:** AWS berechnet jede abgefragte Kennzahl. Ein Widget fragt erst, wenn es auf dem Bildschirm erscheint, danach alle 5 Minuten.
- **Variablen:** Die App zeigt das Dashboard mit den gespeicherten Werten und sagt das.
- **Alarme:** AWS nennt ohne Angabe der Art nur einfache Alarme. Die App fragt deshalb ausdrücklich nach allen.
- **Noch mit echten Daten zu prüfen:** Suchausdrücke, Dashboards mit Metriken aus anderen Accounts und Logs-Insights-Abfragen in SQL oder PPL.

### Eigene Dashboards

- **Kacheln:** Queue, Lambda-Funktion, ECS-Service, Alarme, fehlgeschlagene Executions, Fehler im Log und Widgets aus CloudWatch. Eine Kachel
  zeigt eine oder mehrere Stages und sucht dort die Ressource mit demselben Namen, wie der Vergleich. Fehlt sie, sagt die Kachel das.
- **Widgets aus CloudWatch** sind eine Kopie. Spätere Änderungen am Dashboard in AWS übernimmt die Kachel nicht.
- **Laufende Tasks** kennt nur ECS, nicht CloudWatch. Dafür gibt es deshalb keinen Verlauf.
- **Fehler im Log:** `FilterLogEvents` sucht nach Wörtern wie ERROR, WARN oder Exception und liefert die neuesten 50 Zeilen. Das kostet nichts,
  findet aber nur, was eines dieser Wörter enthält.
- **Bearbeiten:** Änderungen gelten erst mit „Fertig“ und bleiben bis dahin erhalten, auch wenn man zwischendurch etwas anderes ansieht. Kacheln lassen sich mit der Maus oder den Pfeiltasten verschieben.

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
| 9 | Lambda: Liste, Funktion neben der Liste, Aufrufe mit Log, Verbindung zur Execution, Aufrufen | Ein Klick auf einen Lambda-Schritt einer Execution zeigt das Log genau dieses Aufrufs |
| 10 | ECR: Repositories, Images, Schwachstellen, „Läuft in“, Löschen | Für jedes Repository ist sichtbar, wie weit PROD zurückliegt, bei gemeinsamer und getrennter Registry |
| 11 | EC2: Instanzen, Prüfungen, CPU und Speicher, Systemprotokoll, Starten, Stoppen, Neu starten | Eine Instanz mit fehlgeschlagener Prüfung ist in der Liste erkennbar, ihr Systemprotokoll steht daneben |
| 12 | SQS: Queues, Verlauf, Nachrichten, Dead-Letter-Queues, Senden, Löschen, Leeren, Zurückspielen | Von einer DLQ geht es mit einem Klick zu der Funktion, an der die Nachrichten scheitern |
| 13 | Dashboards aus CloudWatch und eigene über mehrere Stages | Dasselbe Dashboard steht für DEV und PROD nebeneinander, ein eigenes zeigt beide auf einer Seite |
| 14 | Parameter Store: Ordner, Verlauf, „Verwendet von“, Vergleich zwischen Stages, Ändern, Wiederherstellen, Löschen | Nach einer Änderung ist sichtbar, welche ECS-Tasks noch mit dem alten Wert laufen |
| 15 | Secrets Manager: Liste, Werte auf Knopfdruck, Versionen, Rotation, Ändern, Rotieren, Löschen | Von einer überfälligen Rotation geht es mit einem Klick zum Log der Funktion, die rotiert |
| 16 | SNS: Topics, Abonnements mit Filtern, Verlauf, Senden | Bei fehlgeschlagenen Zustellungen ist erkennbar, welches Abonnement vermutlich scheitert |
| 17 | API Gateway: APIs, Routen mit Zielen, Fehler und Latenz, Aufrufe aus dem Zugriffs-Log, Deployment zurücksetzen | Von einem fehlgeschlagenen Aufruf geht es mit einem Klick zum Log genau dieses Lambda-Aufrufs |
| 18 | DynamoDB: Tabellen, Indizes, Verbrauch, Einträge abfragen, anlegen, ändern, löschen | Bei gedrosselten Zugriffen ist erkennbar, welcher Index schuld ist, und ein ARN in einem Eintrag öffnet die Ressource |
| 19 | RDS: Datenbanken und Cluster, Verlauf, Ereignisse, Wartung, „Verwendet von“, Snapshot, Neu starten | Eine Datenbank, deren Speicher bald voll ist, ist in der Liste erkennbar, daneben steht, wer sie verwendet |
| 20 | ElastiCache: Caches, Knoten, Speicher und Trefferquote, „Verwendet von“, Failover testen | Ein voller Cache ist in der Liste erkennbar, daneben steht, seit wann er Einträge verdrängt |

Die Meilensteine 9 bis 20 laufen in denselben Schritten ab, jeder Schritt ergibt einen eigenen Commit:

1. Go-Paket mit Liste und Details, zuerst die Tests mit nachgebautem AWS. Prüfung: Seiten, Drosselung, fehlende Rechte und
   abgelaufene Anmeldung sind abgedeckt.
2. Liste und Details in der Oberfläche, samt Seitenleiste, Suche, Favoriten, Vergleich und gemerkten Filtern. Prüfung: Nach einem
   Neustart ist alles wieder da, in beiden Stilen, hell und dunkel, auf Deutsch und Englisch.
3. Verbindungen zu den anderen Diensten. Prüfung: der Satz unter „Fertig, wenn“.
4. Aktionen mit Rückfrage. Prüfung: Go lehnt sie bei „nur lesen“ und bei falschem Namen ab.

Jeder Schritt endet mit Code-Review. Neue Rechte kommen in die Liste im README.

Release und Update kommen bewusst früh, damit jede weitere Version schon über diesen Weg verteilt wird. Nach
jeder Code-Änderung folgt ein Code-Review.

## Release und Update

`./release.sh` prüft den Stand, startet die CI, setzt den Tag und veröffentlicht den Entwurf, die letzten beiden nach
Rückfrage. Ein normaler Push startet keine CI, ein Pull Request schon.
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
- **Signierung für macOS:** `build/darwin/release-dmg.sh` signiert und notarisiert im Release-Workflow die App und das
  `.dmg`. Fehlt eines dieser GitHub-Secrets, bricht das Release ab:

  | Secret | Inhalt |
  |---|---|
  | `APPLE_CERTIFICATE` | Zertifikat „Developer ID Application“ mit privatem Schlüssel als `.p12`, Base64-kodiert |
  | `APPLE_CERTIFICATE_PASSWORD` | Passwort der `.p12`-Datei |
  | `APPLE_NOTARY_KEY` | Inhalt der `.p8`-Datei, ein Team-Schlüssel aus App Store Connect |
  | `APPLE_NOTARY_KEY_ID` | Key ID dazu |
  | `APPLE_NOTARY_ISSUER_ID` | Issuer ID dazu |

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
- **Unsignierte App:** Windows warnt beim ersten Start. Auf dem Mac betrifft das nur Version 0.1.0, sie muss in den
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

- **Version 1.0:** Erscheint sie vor Lambda, ECR und EC2 oder erst mit ihnen?
- **Reihenfolge der Meilensteine 14 bis 16:** Vorschlag wie nummeriert, weil Parameter Store und Secrets Manager viel gemeinsam haben.
- **Reihenfolge der Meilensteine 17 bis 20:** Vorschlag wie nummeriert, weil API Gateway und DynamoDB am engsten mit Lambda und Step Functions
  zusammenhängen.
- **Lange Seitenleiste:** Mit den neuen Diensten sind es 15 je Stage. Sollen sich einzelne Dienste je Stage ausblenden lassen?
