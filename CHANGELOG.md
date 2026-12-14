# Change log

## Version 8.0

**Make sure to backup your config and your database before updating to Version 8.0.**

### A rebuild, not an update

- The listening page and the administration page are new programs. Neither is built on Angular: each is written with the browser's own components, with no framework runtime in the page, and the Angular client is gone from the project. Nothing was translated line by line — the new screens were laid out against the version 6.6.3 pages so they open where you left them. The guides name the handful of things that deliberately differ: the [Scanner webapp guide](docs/user-guide.html) for listening, and chapter 8 of the [administrator guide](docs/admin-guide.html) for the administration screens.
- Every answer the server sends now carries the policies the two applications are built under: a content policy that holds scripts, styles, images, and connections to what the applications actually load — scripts from the same origin only, inline styles for the widths the dashboard sets on its own elements, data: images for the one graphic a stylesheet draws inline, and same-origin connections for the API and the listener socket — beside the frame and sniffing guards and a same-origin referrer bound. The built pages now register their worker from a file the build emits beside it — the registration had been inline code, the one script a same-origin policy blocks. And a JSON answer now names itself `application/json`, where earlier builds left the type to be sniffed from the body and a client read JSON from an answer that said `text/plain`.

### Updating from version 6.6.3

- Your existing database is carried into the new one by itself. The first time Version 8.0 opens a version 6.6.3 database it runs the upgrade, names each table it found in the log, and finishes before it serves anything to anyone. **It rewrites your database where it sits and removes the old tables once it has finished, so back the database up before you start it.** Nothing the upgrade cannot carry is thrown away: a row with no place in the new structure is kept in a `migrationArchive` table together with the reason it could not be carried, and chapter 24 of the [administrator guide](docs/admin-guide.html) walks the whole path and shows what was kept. Everyone who was signed in to the administration interface is signed out, so expect to log in again.
- The upgrade stops announcing a calls migration that has nothing left to do. Earlier 8.0.0 builds printed `migrating calls...` at every start that still found the version 6.6.3 calls table, and re-read every call an earlier start had already carried or already archived: on a deployment where one old row holds a value the migration cannot read, that table is never removed, so the log named a finished stage at every restart. The stage now looks at what that table still holds before it says anything about it. Where every row is already in the new call history, or already kept in the `migrationArchive` table with the reason it could not be carried, the old table is removed and the start writes nothing about calls at all. Where a row in it is something this server cannot read — a timestamp in a shape the migration does not recognise — the old table is left where it stands, so the row stays reachable under its version 6.6.3 name, and the start says why it is still there: `the migration left the calls table where it found it: a row of it could not be read`. Chapter 24 of the [administrator guide](docs/admin-guide.html) names such a table as one a cleaning run removes — `-vacuum_dry_run` prints what it would take, `-vacuum` takes it — so read the row the log names before running one.
- Each thing the migration reports about a database is now said once. Earlier 8.0.0 builds met the same findings at every start: a deployment where one version 6.6.3 row holds a value the migration cannot read said `the migration left the calls table where it found it: a row of it could not be read` each time the server opened, and named again each version 6.6.3 option this release has no option of. The server now keeps its account of what it has announced in a `migrationFindings` table written beside the `migrationArchive` table, and a start that meets a finding that account already holds says nothing about it again — so the log of a restarted server reads as what changed since the last start, and a database that finished migrating says no more than the start that finished it said. Two sentences that read as problems in the earlier builds are notices now, because leaving both behind is intended: an option value this release has no option of, and the migration bookkeeping an older server kept that this server has none of. Neither one is damage, and both are still kept in `migrationArchive` with the reason they were archived. What a start does say again, in the same words, is the work it has still not finished: a stage that failed, an old table its own `DROP` was turned down for, a name the new schema already holds. Of the unit rows the migration left damaged, a start names only the units left with no radio number of their own, and no run removes those — a unit with no number of its own may be one you made on purpose, so give it a number, describe it, or delete it at the administration interface. A unit the recordings brought into being is named at no start, and it is the one `-vacuum` removes. `-vacuum` also clears the `migrationFindings` account beside the tables and archive rows it reports, so a start after a run says again whatever that run left standing. Chapter 24 of the [administrator guide](docs/admin-guide.html) says which sentences are said once and which a start says again.
- A watched directory that names no system and no talkgroup is carried by the upgrade instead of being refused. In 6.6.3 a dirwatch's `System` and `Talkgroup` were optional — leaving both empty is how a directory whose call data comes out of the file name is set up, an RTLSDR-Airband folder reading its frequency from the name through its mask — and 8.0.0-beta.1 refused such a row: `the migration could not carry dirwatch 1 "/run/rtl_airband": the database refused it`. The upgrade looked each watch's old numbers up in one list built by pairing every system with every talkgroup, so a deployment that only ever used its dummy system, or one whose systems had no talkgroups of their own, resolved nothing, and the new row was built with nothing where the new schema requires a number. Each half of a watch is now resolved by reading the table its own number names, so a system with no talkgroups still resolves; a watch that named nothing is stored with `0` in both columns, which is what an empty `System` or `Talkgroup` means on the dirwatch page today, and the file name keeps deciding the call data; and a watch whose number names a system or talkgroup this database does not have is carried with `0` in that half, with the number it lost named in the log: `the migration carried dirwatch 1 "/run/rtl_airband" without its system: system 10003 is not in this database`. If you already upgraded with 8.0.0-beta.1 and a watch was refused, chapter 24 of the [administrator guide](docs/admin-guide.html) shows how to read the `migrationArchive` table, where such a watch's 6.6.3 row is kept on sqlite and MariaDB with its directory, type, extension, mask, order, delay, and delete-after — re-enter the watch with `System` and `Talkgroup` left empty, or restore the backup taken before the upgrade and start this version over it.
- Frequencies read out of file names come out exact from the first call this version files. A deployment whose watched directories name their channel data through a mask — an RTLSDR-Airband folder, a dsd+ folder — has been filing carriers a few hertz off since 8.0.0-beta.1, because each of the mask's six frequency tokens was read as a 32-bit number: a name reading `151.4000` was filed at 151399993 hertz, and the talkgroup number taken from it came out `151399`. The first call after this update carries 151400000 hertz on talkgroup `151400`. Calls already in the database are left exactly as they were filed, so the recordings made between 8.0.0-beta.1 and this version are where the off-by-a-few-hertz values sit.
- The native applications show a call's frequency and unit again. They read the call's frequency and source from two keys — `frequency`, the hertz of the first carrier the call names, and `source`, the reference of the first unit the call heard — and 8.0.0-beta.1 sent neither key, so the apps had nothing to read and stopped showing them. The listening page kept showing frequencies because it reads the call's carrier and unit lists, which the server never stopped sending. The server now derives the two keys from the lists each call already stores and sends them on every call it answers — the live calls the real-time connection pushes, the call history it answers on request, and the metadata the REST API answers for a call alike — with `null` where a call names no carrier or heard no unit, the value version 6.6.3 sent for such calls. Nothing is stored or migrated: the values are read off the lists a call already carries, so calls stored before this version send the keys too, and every other key keeps the shape the earlier 8.0.0 builds sent. Chapter 16 of the [administrator guide](docs/admin-guide.html) carries the call metadata endpoint, and the administration interface's OpenAPI section names both keys.
- The native applications no longer show `000 000 000 Hz` for a talkgroup the configuration leaves without a frequency. The listener configuration the server sends names each talkgroup's frequency, and earlier 8.0.0 builds named the key for every talkgroup, at `0` for one the configuration leaves unset, while version 6.6.3 named no key for such a talkgroup. The native applications override the call's own frequency with whatever integer the configuration names for the talkgroup, so the zero reached the screen as `000 000 000 Hz` on every call to a talkgroup without a frequency of its own — the unit line beside it reads the call's own source and was never affected. The server now names the key only for a talkgroup the configuration gives a frequency, the shape version 6.6.3 sent: a talkgroup with a frequency is unchanged, nothing is stored or migrated, and the listening page, which reads the key only when it carries a value, shows the same talkgroups it always did.
- The `-vacuum` report labels its two page counts. The line printed both counts under one identical label — `vacuumed: %d free pages, %d free pages, %d bytes reclaimed` — and read two ways, the first count the file's freelist before the compaction or after it with nothing to say which. Each count now carries the side it was measured on: `vacuumed: %d free pages before, %d free pages after, %d bytes reclaimed`. What the run clears and the bytes it reports are unchanged, and chapter 24 of the [administrator guide](docs/admin-guide.html) carries the run and the pages it reports.

### Starting the server

- A start that cannot write the database file it was pointed at now says so in one line, before anything else is printed: `no write permissions in the database file <path> (mode 0644, owned by uid 1000; the server runs as uid 10001)` names the file, the mode its owner would change with `chmod`, the uid that owns it, and the uid the server itself runs as, and the start then ends there with exit code 1 instead of answering with SQLite's own words and leaving the reason to a crash loop. A container repeats that line on each restart the container manager starts, and the folder the file sits in, a database path that turns out to be a folder, and a folder that was never created are each named as themselves in the same way. What to change is what the line says: make the file and its folder writable by the account the server runs as, or move the deployment to a writable place with `-base_dir` and `-db_file`, as the [admin guide](docs/admin-guide.html#ch-25-troubleshooting) describes for each line.
- The database file is tightened to owner-only when the start brings it into being. The file holds the signing secret, the administrator password hash, the access codes, and the API keys, and it comes out at the mode the driver creates it with under the process umask — world-readable on a default system — and a file an earlier start left looser is never revisited: any local user who can read it can forge an administrator token. The start now tightens the file's mode to owner-only after the migration has brought it into being, whatever mode it found, and refuses the start with an error naming the file when the mode cannot be made so: `the mode of the database file <path> cannot be made owner-only`. A file already protected is left alone, a database reached through a host has no file to tighten, and the lock and journal sidecars keep their modes.
- A server that asked for https and cannot answer it now ends with a failure status. A deployment with a missing certificate, a missing key, or a pair that does not match had its server stop itself and report success: the TLS listener logged the reason and stopped the server, and the process exited zero, so a service manager reading that status saw a clean run and left the deployment down instead of bringing it back. The failure is now recorded before the stop runs and answered once the serving listener returns, so the process ends with the failure and the reason. An ordinary stop — a signal, or a stop call — still ends the serve with no failure. Chapter 19 of the [administrator guide](docs/admin-guide.html) carries what happens when the https listener cannot start.
- SIGTERM stops the server the way Ctrl-C does. The server watched only for the interrupt signal, and an orchestrator stops a container with SIGTERM: with no handler registered the process died to the signal, the stop was never logged, the database was left unclosed, and the claim on the deployment was left behind for the next start to trip over. SIGTERM now joins the interrupt in the signal watcher, so the orchestrator's stop runs the same ordered sequence the interrupt does — the stop logged, the database closed, the claim released — and the process exits on its own. Chapter 21 of the [administrator guide](docs/admin-guide.html) carries how stopping the service stops the server.
- A listen address that brackets its IPv6 host reads as the host it names. The address was split on the colon, so `[::1]:3000` read as the host `[` and no port at all, and the two listeners re-joined the pair with a raw colon — an IPv6 host bound to an address no kernel takes. The parse now reads the host and the port the way the address is written, the brackets read as the shape of the address and not part of the host it names, and a bare host keeps the legacy defaults. Both listeners bind the pair the parse gives. Chapter 6 of the [administrator guide](docs/admin-guide.html) carries the flag.

### The listening page

- The administrator can put a message on every listener's screen. The Message section — directly below Dashboard in the navigation — takes the words and, optionally, the span they may show in, and lists everything the server holds as upcoming and past messages, each row carrying a clone that refills the send form and a delete. The `Send` button waits at the form's right end: dark and disabled while the text field is empty, lit once the field carries words. Every send the server takes files one line in the log — on the console and in the log table alike — under the administration part, naming the text the server stored and the message's window when one was set, so what went out stays on the record after the message itself is deleted. The server saves every message in its store, so a restart loses none, and scheduled messages reach the screens one at a time, in the order their windows open. On the listening page the message waits in a dialog titled `Message` until the listener answers `OK` — the audio keeps playing, a message a device has answered does not come back on that device, and a second message replaces the one on screen rather than piling beside it. Chapter 8 of the [administrator guide](docs/admin-guide.html) carries the section, and chapter 6 of the [Scanner webapp guide](docs/user-guide.html) carries the dialog.
- A talkgroup of an EDACS or Provoice system is numbered in agency-fleet-subfleet form — agency, fleet, subfleet — on the listening screens, where the older page wrote one decimal number. The administration pages still ask for that number in decimal and show it that way.
- It is built to be used with a keyboard and a screen reader, where the older page was built for a mouse. What you have selected is always visible, a skip link jumps past the navigation, announcements reach a screen reader as they happen, and every control — the player, the call list, the menus, the dialogs — can be reached without a mouse.
- Stopping a recording you searched for ends the playback that search started. Earlier 8.0.0 builds left the listening page in playback mode when you pressed `Stop` on a searched recording's row: the live feed stayed off, the page brought no new call to your ear, and it took a second press of `LIVE FEED` before the live calls came back. `Stop` now ends that recording and the rest of the searched list with it, and one press of `LIVE FEED` brings the live calls back. Searching a recording is otherwise unchanged — pressing `Play` still starts a walk through the answer and on to the newer calls, and the page returns to the live feed by itself when that list runs out. While the live feed is paused, a searched row's `Play` is shown as unavailable instead of being offered, and it becomes available again once the live feed is playing.
- The listening page answers an access re-ask with the code your device already has. When you are mid-listening and the operator changes the access configuration, every open page is asked to unlock again; 8.0.0-beta.1 brought the unlock screen back every time, so a page you had left open had to be typed into again. The page now sends the code it kept on the device, the way version 6.6.3 did, and the unlock screen only returns when the server turns that code down — after too many refusals, when the code has expired, or when it is no longer on the server. The unlock box, its label, and what you see after a code you typed is refused are unchanged.

### The log and the administration page

- The log now names which part of the server wrote each line — the directory watchers, the downstreams, logins, the live feed, retention, and the rest — and the console and the service log carry that name in front of every line. The log view filters on it: pick a part of the server, search the message text, see how many lines each part wrote as clickable counts, and turn auto-refresh on or off. Chapter 14 of the [administrator guide](docs/admin-guide.html) carries the parts, the filters, and where to look when something is wrong.
- The administration page asks before it uses a newer version, the way the listening page already does. When it finds a version newer than the page you have open, it opens a question titled `New version available`. `No` keeps the page you have open and the question comes again next time; only `Yes` reloads the page and starts the new version. Nothing is ever reloaded by itself, and answering `No` leaves unsaved edits where you left them. Chapter 8 of the [administrator guide](docs/admin-guide.html) carries the question and both answers, and chapter 25 says why a page opened over a plain address on another host never asks.
- A long serving folder no longer draws out of the card it belongs to. On a Windows deployment that sits in a long path — `C:\Users\someone\AppData\Local\Programs\rdio-scanner` is long enough — the Server card's `Serving folder` value ran past the card's edge and over the card beside it, taking the `Uptime`, `Version`, `Runs as`, and `Database` values with it because all five share one column. The value now breaks inside the card where a line cannot hold a piece of the path, the way the busiest table's channel names already do. Every value the server reported is still shown in full, the caption stays on the left of its value, and nothing is shortened, hidden, or moved behind a scrollbar.
- Copying an API key now works when the administration page is opened over a plain HTTP address. A browser only lets a page write into the clipboard from an address it treats as secure, so on the plain port the `Copy key to clipboard` button beside an API key threw in the browser's console and changed nothing on the screen. Where the page has no clipboard, the button now selects the whole key in its field and asks the browser's own copy command to copy that selection. Where a copy still does not happen, the button says so — `Could not copy the key. It is selected — press Ctrl+C to copy it.` — and leaves the key selected, so the keystroke you make yourself finishes it. Over HTTPS, and on the machine itself, the button writes to the clipboard as it did before.
- The Recording directories section saves the watches a carried-over configuration stored. On a deployment carried from another installation, the section opened with every row marked `Invalid row` and its `Save` button dark, so nothing in it could be saved and nothing said why. The rows it refused were the rows that server was already running: a watch with no frequency, which the configuration reports as a frequency of `0`, and a watch with no mask, which it reports as an empty mask. The page's own rules refused both values, so each row was held as a row to correct, and a dark `Save` says nothing on its own. The section now reads `0` as a watch with no frequency and an empty mask as a watch with no mask, so those watches load accepted, take a change, and save; the `Frequency` field accepts `0` as its floor. A mask you type that names none of the known tokens is still refused, and so is a frequency below zero. No stored watch was changed: a watch that has no frequency and a watch that has no mask keep what they had, and saving one leaves it without a frequency rather than giving it one.
- A settings section says why its `Save` is dark. A `Save` darkens whenever the section it belongs to holds something to correct, and a dark button named no reason. The rows held were marked `Invalid row` on the row itself, and a section held as a whole — the server options, which holds no row at all — carries no marker to count. The bar beside `Save` and `Discard` now names the hold: `2 rows are marked Invalid row and must be corrected before this section can be saved.` where rows carry the marker, `1 row is marked Invalid row and must be corrected before this section can be saved.` where one does, and `This section has an error that must be corrected before it can be saved.` where the section builds no rows to mark. A screen reader reads the line when the hold appears, and a dark `Save` names it, so the button explains itself when you reach it. Which sections are held is unchanged: the same rules hold the same rows, and the line says what was already true instead of lifting the hold.
- A configuration read that fails now says so in the log. The ingest path reads four stores before it files a call — the options, the systems, the groups, and the tags — and when one of them failed, the ingest ended with no line at all: the upload endpoint answered success whatever the ingest said and the watcher deleted the recording it handed over, so the log view held no trace of the call the server never filed. Each of the four reads now writes its failure like every other failure the ingest writes — `the call could not be ingested:` followed by the failure's own text, which names the statement that failed — under the ingest part of the log.
- The log view's date filter now selects the day you named, in both sort orders. The `Date` box narrows the log to one full day starting at the minute you chose, and it does the same whichever order the results come in: `Oldest first` and `Newest first` select the same entries and differ only in the order they arrive. Earlier 8.0.0 builds, on the default `Newest first`, ran the window back a day from the minute you chose and then back again by that same hour and minute, so the filter usually landed on the day before the one you typed, and an empty table read as a log with nothing that day — which is why the guide used to tell you to try the other sort order, or the same date at `00:00`. Neither is needed now. Chapter 14 of the [administrator guide](docs/admin-guide.html) carries the filter.
- One malformed frame no longer ends the administration page's configuration. The administrator socket parsed every pushed frame with an unguarded parse: one frame the parser could not read threw inside the message handler and left the socket open but the page without any config handling — the page silently stopped receiving configuration, with no reconnect and no error. The handler now discards a frame that fails to parse, warns with the frame's data the way the listener socket does, and keeps applying the frames after it.
- Closing the administrator socket cancels the reconnect it had scheduled. The reconnect timer was never tracked, so a close could not cancel one: a close with a retryable code scheduled a reopen two seconds out, and a close that followed before the timer fired left the timer running. The reopened socket then carried the token the page had discarded, and its handlers ran config and status work against an authentication the UI had already cleared. The timer is now tracked and cleared on close, so no socket reopens after a close and no handler runs against a token the UI has discarded.
- The dashboard renders the server's own text as text. The dashboard assembles its cards as one markup template, and two places wrote server-sourced text into it raw: the figures' terms and values — which carry the server's version and its serving folder — and the log health card's list of log sources. A compromised, malicious, or intercepted server could plant an element or a script on the administrator's page through either. Both sites now escape their text the way the rest of the dashboard already escapes it, so a payload shows as the text it is and plants no element; the state words, reasons, and card furniture around them are the domain's fixed vocabulary and were already safe.
- A settings save that cannot reach the store changes nothing the server enforces. The options save published the submitted options to the live cache before it stored them, so a save that could not reach the store — a full disk, a dropped table — left the running server enforcing options no restart would bring back, while the error told the caller the save had failed. The store is now written before the live cache is published: a failed save returns its error and leaves the running options the ones the server keeps enforcing. The accesses save keeps its live-first order, which carries a security rationale the options save never had.
- The login endpoint refuses an oversized body before it decodes it. A login body was decoded whole before any credential was checked: no ceiling stood between an anonymous POST and the decode's memory and CPU, and the per-address attempt budget was only spent after the expensive work, so a server whose admin port is reachable could be exhausted by oversized bodies alone. The body is now wrapped at 64 KiB ahead of the decode, the ceiling the upload endpoint already carries for the same reason — a login body carries a password field, and nothing legitimate comes near it. A body over the cap is never read whole: the decoder's read fails at the ceiling, the refusal rides the endpoint's existing decode-failure answer, and no login attempt is spent; a body under the cap is handled exactly as before.
- A downstream address carries no password into the log. An address an administrator saves as a downstream can carry credentials, and three server paths wrote the address down as typed: the fan-out line for every call re-posted or refused, the forwarder's refusal of a foreign scheme, and its report of an address the parser cannot read. The line and the error text reach the log, so each named the password along with the host. The three paths now write the address through one helper that returns it as the server may write it down — the parser's own redaction where it can read the address, and a best-effort mask of the password where it cannot — so the log names the host and keeps the credential out.
- A command the server never answers now ends instead of holding the mode forever. The `-cmd` mode sent every request through the default client, whose requests carry no bound: a server that accepted the connection and never answered held the mode forever. Each request now carries the mode's own bound — thirty seconds — so the mode gives up on a server that will not answer, and the command ends. Chapter 18 of the [administrator guide](docs/admin-guide.html) carries the command mode and its actions.
- The `System` field now builds on a trunk-recorder watched directory's row. 8.0.0-beta.1 built the system, site, and talkgroup fields for the default and DSDPlus Fast Lane types only, so a trunk-recorder watch had no way to name the system it records on, and its calls filed under whatever stored system the sidecar's short name happened to match — or under none at all. A trunk-recorder row now carries the same `System` field the default and DSDPlus rows carry: a system named here files every recording in that directory under that system, over the short name the sidecar carries, and a watch that names none keeps resolving by the short name. The site and talkgroup fields stay off the trunk-recorder row, a sidecar naming neither. Chapter 10 of the [administrator guide](docs/admin-guide.html) carries the four recorder types.
- A talkgroup or unit imported through Tools is stored at the click that imports it. The import used to stage the rows into the working copies of the Systems, Groups, and Tags sections and ask the operator to save those sections. The Systems save strips the imported rows from its request and writes nothing under a system, so the rows never reached the server, and the re-seed after that save erased them from the interface without a word. The import now applies itself. The click stores the groups and tags the file introduces first, then the merged list — the rows the system already holds plus the imported ones — through the endpoints that already exist. The imported rows then behave as stored rows: they appear in the Talkgroups and Units sections, and survive any later Systems save and any reload. The import refuses to run while it would overwrite unsaved edits: the target level's working copy, or, for a talkgroups import, the Groups and Tags working copies. The snackbar names what is pending. A stage the server rejects stops the import, and the snackbar names the stage and what, if anything, was already stored.
- The talkgroups import reads the file's style: Radio Reference or Trunk Recorder, the two layouts version 6.6.3 offered. The Tools panel's talkgroups import read every CSV in the Radio Reference column order, so a Trunk Recorder file imported its Mode column as the label and shifted everything behind it. The panel now carries a style selector beside the system picker, the caption above the controls names the columns the style in force reads — `Decimal, Hex, Alpha Tag, Mode, Description, Tag, Category` for Radio Reference, `Decimal, Hex, Mode, Alpha Tag, Description, Tag, Category, Priority` for Trunk Recorder — and changing the style re-reads the preview before you import. The selector starts on Radio Reference, so a file imported without picking a style reads the way it did before. Groups and tags the file names that the deployment does not have are still created automatically, and the units import — one layout, `id, label` — offers no style. Chapter 15 of the [administrator guide](docs/admin-guide.html) carries the two styles and their columns.

### Getting audio in

- The audio converter that ships inside each release now reads the audio out of whichever file format and coding your recorder wrote, and always writes the same output: AAC in an m4a file at 32 kbit/s. When it cannot read a recording's audio, the recording is stored exactly as it arrived and the log says why, in the converter's own words rather than only the version of the program that ran. Chapter 13 of the [administrator guide](docs/admin-guide.html) explains the four conversion modes.
- A cancelled conversion no longer disables conversion for the life of the process. The converter cleared its availability claim whenever a failed run left the program's error output empty, and a conversion whose request was cancelled — the client that went away mid-recording — leaves exactly that signature: the run was killed before the program said anything. One disconnect therefore disabled audio conversion for the life of the process, and every later recording was stored as it arrived behind a once-warned message. The claim now drops only when the program itself could not be started — the process was never spawned and the failure was not a cancellation — so a run the context killed leaves the claim standing and the next conversion runs; a missing binary still clears the claim, with the operating system's own reason.
- A failing length probe names the reason the probe program wrote. The prober runs ffprobe with `-v error`, so the program's standard error carries exactly its refusal — and the run captured that error and threw it away, reporting only the exit: `ffprobe: exit status 1`, a line that named the failure without its reason. The report now carries what the program said: the tail of its output, 512 bytes, sanitized to one quiet line, the way the converter's report already does. A program that could not be run at all writes no transcript, and the error the run itself gave stands in for it.
- A call upload that is missing several things at once now names the last thing it is missing, the way version 6.6.3 named it. The submission a capture client sends when it is only checking that the server is listening — an upload key, a system number, and the `test` flag, with no recording and no talkgroup — is answered `Incomplete call data: no talkgroup` again, which is the sentence SDRTrunk and any other client that treats it as a working server reads. A submission that is complete apart from one thing is refused for that thing, as it was before, and no status code or answer shape changed.
- A watched directory's mask reads a channel frequency out of a file name exactly. All six frequency tokens — `#HZ`, `#KHZ`, `#MHZ`, `#TGHZ`, `#TGKHZ`, `#TGMHZ` — are read at full width, which is what 8.0.0-beta.1 lost and version 6.6.3 had: `151.4000` files 151400000 hertz and `851.1125` files 851112500, where a 32-bit read filed 151399993 and 851112487. A mask you wrote for 6.6.3 now files the call it filed then. Chapter 10 of the [administrator guide](docs/admin-guide.html) carries the tokens and what each one names.
- A watched directory's mask is checked as the watcher reads it. The dirwatch page checks the mask after its tokens have been replaced by the patterns they name, which is the same string the watcher compiles, so a mask holding brackets around a token is refused when the section is saved instead of being stored: `[#DATE]` becomes a pattern wrapped in a bracket that pattern never closes, and `[#TG]` becomes a character class that captures nothing. A directory could be saved with either, and the watch then filed nothing while staying silent about it. A mask that has to read brackets a file name really carries writes them escaped, `\[#DATE\]`. A watch already stored with a mask the watcher cannot read is reported instead of left silent: it says so once, when it starts, naming the mask and the directory — `the dirwatch on "/run/rtl_airband" carries a mask the watcher cannot read: …` — and the same reason then answers each recording in that directory, `the recording /run/rtl_airband/151.4000.m4a could not be ingested: the mask "[#TG]" compiles while capturing 0 pieces and naming 1 tokens: a token it names has no piece of the filename to read`. The watch keeps running, the refused recordings stay where they arrived, and correcting the mask on the dirwatch page leaves them there to be read then. Chapter 10 of the [administrator guide](docs/admin-guide.html) carries the check and what an unreadable mask reports.
- Where a watched directory names a `Frequency` and its mask reads one out of the name too, the one the name carries is the call's frequency. The name's value replaces the directory's on that call instead of both being filed, because the row's `Frequency` says which radio the whole directory was recorded on and the name says which radio one recording was heard on. A directory whose mask reads no frequency keeps filing its calls on the row's value, as before.
- `#TGHZ` reads a whole hertz count again. Its pattern had been widened to accept a decimal point, so a mask that pairs it with another token — `#TGHZ-#TG`, `#TGHZ_#SYS` — read past the point and took the digits the token after it needed. A mask written for 6.6.3 names whole hertz with `#TGHZ` and writes a decimal carrier with `#KHZ`, `#MHZ`, `#TGKHZ`, or `#TGMHZ`, and those masks now match the same pieces of the name they matched then.
- A file name's talkgroup label renames the channel it lands on only when auto-populate is on. `#TGLBL` had been writing the name it read over the stored one whatever the setting said; it now updates a stored label the way the talkgroup number does, only under the auto-populate gate — the server-wide option or the system's own. The log says which channel changed and what it was called before: `renamed the talkgroup 1514000 from "Dispatch" to "Fire Dispatch" on the system "Grand Metro"`. A name that only fills a placeholder the server wrote itself is filed without a rename line, which is how 6.6.3 filed it.
- A recording whose name carries only a channel name stays in the watched directory where it arrived. A mask that reads a talkgroup label and names no talkgroup number and no carrier does not make a call out of such a name, and the log names the recording and what is missing — `the recording /run/rtl_airband/151.4000.m4a could not be ingested: no talkgroup` — the way a watched directory with nothing to file a call from reports it. The file is not consumed and not deleted, so adding the number or the carrier to the mask leaves the recordings there to be read again.
- A recording the ingest path refuses now leaves a line naming it, and a failed delete names its file. The watch hands its recordings over and deletes them whatever became of the call, and every recording was meant to leave its fate on the record — two places did not. A recording the ingest path refused could be deleted with no trace at all: the branch that refused it returned without a line. And a delete that failed was written in the words of an ingest — the same wording an extract failure uses — naming the watch's path rather than the file, and abandoning the files after it. The refusal now names the recording and the reason, in the wording the watcher already uses for a recording it cannot read; a failed delete is written in the words of a delete, names the file it failed on, and the files after it are still tried.
- The frequency a trunk-recorder sidecar names on its own now reaches the call. The JSON sidecar a trunk recorder writes beside a recording can name one frequency in hertz under the key `freq`, and no entries in `freqList`; 8.0.0-beta.1 read the list and ignored the key, so a call whose directory row names no `Frequency` of its own was filed with no carrier at all. The server now stores that frequency as the call's one carrier, so such a call carries the frequency it was recorded on. The key stands in only for a call that carries no carrier yet: a sidecar whose `freqList` names carriers keeps them, and a directory row that names a `Frequency` of its own keeps that frequency over the key. Calls an earlier 8.0.0 build filed with no carrier keep what they were filed with — the key is read when the recording arrives, not afterwards. The same sidecar is read the same way from the trunk-recorder upload endpoint, which now stores the frequency too. Chapter 10 of the [administrator guide](docs/admin-guide.html) carries the sidecar and the endpoint.
- A watched directory's site now reaches the calls it files. Choosing a `Site` on the dirwatch row files that directory's recordings on that site, and `#SITE` and `#SITELBL` name the site one recording was heard at — a reference the system's site list carries, or a name to find it by. A name the system's site list does not have files the call with no site instead of inventing one, and a site the name carries is used in place of the row's own select.
- The settle time a directory watch names now reaches the watch. The dirwatch page's `Delay` field is milliseconds — the guide reads it as milliseconds and the API contract floors it at `2000` — but the save path clamped the number at 1440, reading it as the legacy server's minute counter. A watch set to settle for 15000 — fifteen seconds — was saved as 1440, under the watcher's two-second floor, so from 8.0.0-beta.1 on every configured delay settled at the floor, and for a recorder that writes its sidecar after the audio the server read the recording before the recorder had finished writing it. The clamp now keeps its one-day shape in milliseconds, as the guide already states: a delay up to `86400000` is saved as named, and one over a day is clamped to a day. Rows saved as `1440` while the clamp read minutes stay at the floor — a stored `1440` cannot be told from a deliberate one — so re-enter a delay the clamp flattened. Chapter 10 of the [administrator guide](docs/admin-guide.html) carries the field.
- A call one server forwards to another names the radios it was heard on and keeps the measurements made on each channel. The sending server writes both lists under the names the upload endpoint documents, and the receiving server reads a radio's number from `unitRef`, `unit`, `src`, or `id`, its name from `label`, `tag`, or `name`, and how far into the recording it spoke from `offset` or `pos`, so one radio is the same radio at both ends of the hop; a forwarded call whose entry names no number now stores no radio at all, so the listening screen no longer reads `UID: 0` beside it. 8.0.0-beta.1 wrote the two lists in its own words, which the receiving server read as nothing: every forwarded call arrived with each radio numbered 0 and each channel's frequency, level, errors, and spikes at zero, whatever the recording had measured. Both ends need this build for the names and the measurements to cross. A deployment whose sending end still runs version 6.6.3 keeps the radio numbers it always sent, but 6.6.3 never sends a radio's name or a channel's level, so those calls still arrive unnamed. The calls a deployment stored before the update are not repaired: their stored rows stay as they were. Chapter 10 of the [administrator guide](docs/admin-guide.html) carries the names an upload may write its radios and channels under.
- A call upload that names both a frequency list and a single frequency keeps the list's measurements. The endpoint read the two fields in arrival order and let the later one win, so a forwarded call — a version 6.6.3 server writes the list first and the single frequency last — arrived with the single frequency replacing the whole list: every error count, spike count, and position the recording measured on each channel was lost, and the call stored only the one carrier the single field named. An empty list erased what came before it the same way. The list now stands over the single frequency whichever part arrives first: an upload that names both keeps every entry of the list with its measurements, and the single frequency stands only as the call's carrier when no list names one — which is how a scalar-only call has always been read. An empty list names no carrier and erases nothing, and where an upload names the single frequency twice the first stands. Calls filed before this build keep the rows they were filed with.
- A held call a restart cannot rewrite keeps its stored row. A call a system's or a talkgroup's delay holds is stored as a waiting row, and the startup re-armed each stored hold after it had cleared the whole waiting list: a hold the store refused to write down again was left cleared and lost — the call was neither delivered nor held a second time, and the next start found nothing to pick up. The startup now re-arms every hold before it clears anything, and a schedule replaces the call's stored row in one transaction instead of appending beside it, so a row leaves the waiting list only once the startup has taken the hold over — by handing the call over or by writing it down again. A hold that cannot be written down again keeps its row for the next start to try, and a delivered hold whose row will not go away is reported and left for the next start to hand over a second time rather than lose. Chapter 11 of the [administrator guide](docs/admin-guide.html) carries the delay fields that hold a call.

- A long call recording on a MariaDB or MySQL server is stored whole. Earlier 8.0.0 builds kept the recording in a column that holds at most 64 KiB, and MariaDB or MySQL cut every longer recording down to that limit without an error said anywhere: the call was filed with its full length, the player stopped partway through, and a recording downloaded from the call list would not play at all — 40 seconds of audio at the converter's own rate is already 160,000 bytes, and a 40-second recording is what was being cut. The recording column is now the type that holds any recording the server accepts, and a database whose calls table was created by 8.0.0-beta.1 has that column widened at startup, which announces itself with one line while it works: `widening the calls recording column to hold whole recordings...` On a large call history that line is the only visible sign of a rebuild that takes minutes, and the start still finishes before it serves anything to anyone. A database created by this version, and every sqlite or PostgreSQL deployment, takes no such step and says nothing. Recordings that were already cut off stay as they are: the bytes past 64 KiB were never written to that database, so the way back to them is the backup taken before the upgrade.

- A call the upgrade could not carry keeps its recording too. A version 6 call the migration has no place for is kept in the migration archive with its recording written into the row, so it can be read back afterwards — the rows chapter 24 of the [administrator guide](docs/admin-guide.html) gives the query for. On MariaDB or MySQL the column holding that row was capped at 64 KiB as well, and a recording past about 48 KiB of stored audio, which is under a minute of audio, was cut the same silent way: the archived row read back as text ending in the middle of the recording, with nothing playable and nothing in any log saying why. That column is now the type that holds a whole archived recording, and an archive table your database already has is widened at startup beside the recording column, saying `widening the migration archive column to hold whole archived recordings...` Archived rows that were already cut stay as they are, and a recording that is still in your version 6 backup is whole there: restoring that backup and upgrading with this build carries it in whole.

- The `System` a watched directory's row names now decides where its trunk-recorder calls are filed. Choosing a system on a trunk-recorder dirwatch row files every recording in that directory under that system, whatever short name the sidecar carries — the claim a default-type watch's own system has always made. 8.0.0-beta.1 read the sidecar's short name and left the row's system unread, so a directory recorded on one system whose recorder named another — or named none — filed its calls under the system the name happened to match, or under none at all. The row's system now stands over the sidecar's short name, and a watch that names no system keeps resolving by the short name, as before. Calls filed before this build keep the rows they were filed with. Chapter 10 of the [administrator guide](docs/admin-guide.html) carries the watched directories.

- A system name resolves case-insensitively. The short name a trunk-recorder sidecar carries, the label a mask's `#SYSLBL` token reads, and the system name a call upload or a forwarded call names are matched against the stored label without regard to case, the way version 6.6.3 matched them: 8.0.0-beta.1 compared them exactly, so a name differing from the configured system's only in case matched nothing, and the recording was then filed under a duplicate system auto-populate invented beside the configured one. The match is case-insensitive everywhere the server resolves a system by name — the sidecar's short name, the mask's token, and the upload's field alike — and when two stored labels differ only in case from each other, the first in the list wins. Systems a case-sensitive match already duplicated are not merged: they stay as they were stored, and new recordings file under the first of them.

- A trunk-recorder call is recorded at the instant its sidecar names. The JSON sidecar a trunk recorder writes beside a recording names when it started under `start_time`, and version 6.6.3 recorded the call at that instant; 8.0.0-beta.1 read the field and then replaced it with the moment the server read the file — a debug line carried since the field was written — so a recording naming no `timestamp` of its own arrived in the call history at the moment it was read rather than at the moment it was recorded. The sidecar's instant now stands on both paths that read a sidecar, the watched directory and the upload endpoint alike, as it did in 6.6.3, and a sidecar naming both keeps its `timestamp`, the millisecond over the second. Calls filed before this build keep the rows they were filed with.

### The MCP server

- An assistant can work with your deployment over the Model Context Protocol: it reads the configuration, searches the call history and the log, and, once it has been handed the administrator's key, edits the deployment for you. The server answers the protocol on `/mcp` out of the box, and the MCP Server section of the administration page carries the switch that turns the endpoint off, the administrator API key, and the list of every command the surface answers to. Chapter 17 of the [administrator guide](docs/admin-guide.html) carries the section, the two credentials, and the commands.
- The `-mcp_server` start-up flag the 8.0.0 beta releases carried is gone: the endpoint answers out of the box now, so there is nothing for the flag to turn on. A start that still passes it exits with the unknown-flag error, and an ini file that still holds `mcp_server = true` or `mcp_server = false` is parsed with that line disregarded, so an ini written for a beta still starts this version.
- The key the MCP Server section holds reaches past the protocol surface. Presented the same way — raw in the `Authorization` header — the key opens the call history endpoints `POST /api/calls/search`, `GET /api/calls/{callId}`, and `GET /api/calls/{callId}/audio` with the whole history in view, and the section's switch takes that reach down with the surface: off, the key is refused at those endpoints too, answered as any credential-less caller is. Listener access codes are untouched and reach the read-only tier — the call history and the configuration reads inside the scope the code carries — while the key reaches the whole endpoint, writes included. Saving the section retires the old key the moment it lands, so an assistant still holding it is refused from then on, and the regenerate control draws a new one when the job is finished or an assistant you no longer trust has held it.
- A long database lock does not end an assistant's session. The server reads the stored MCP settings on every request to `/mcp` — that is what makes the section's switch take effect the moment it is saved — and while a read is held by a lock longer than the database's own wait, a request that belongs to an established session is answered with a transient failure the protocol keeps the connection for, and the session is answered again once the database answers. A keepalive ping caught in the window is simply lost; the next one arrives as usual. A request without a session ID still gets the answer any unmatched path gets, so a probe still cannot tell whether `/mcp` exists.
- A session stream or a tool call is no longer cut by the listener's write timeout. The listener carried a thirty-second write timeout on every route, and the timeout is an absolute per-request bound — set once when the request is read and never reset per write. A session stream or a tool call held past it was severed at the transport layer, however well inside the endpoint's own ten-minute stream bound the work ran. The endpoint's subtree now runs its streams with the write deadline cleared, and the listener's setting comes back when the handler returns; every other route keeps the timeout, and an assistant's stream survives to its completion.

### One licence for the whole server

- The server no longer holds its real-time interface apart from the rest of itself. The whole server — the REST API and the live listener connection alike — is GNU GPL version 3, and a deployment you host yourself answers both for its own clients without an agreement with anyone. The separate policy document earlier versions pointed at is gone; chapter 27 of the [administrator guide](docs/admin-guide.html) states the licence.
- Every release archive carries the licence text of the ffmpeg it bundles: the ffmpeg entry of `LICENSES.txt` holds the full text of the GNU Lesser General Public License version 2.1, exactly as the pinned source release carries it, and `FFMPEG.txt` beside it is the record of how that pair was built and says where the licence text travels.
- Every release archive now carries the licences of the packages the server is built with: `LICENSES.txt` holds the full licence text of every Go module linked into the server — the union across the eight release targets — and of the npm packages that build the two web applications, one entry per package with the version the build resolves and the copyright its licence names. The file is generated from the dependency graph and the ffmpeg record by the build tool, checked into the repository, and a release run refuses a checked-in copy that has drifted from the graph. Chapter 4 of the [administrator guide](docs/admin-guide.html) names it among the files an archive unpacks beside the program.

### The published container image

- `chuot/rdio-scanner:latest`, and each version tag the project publishes beside it, now names one image index over `linux/amd64`, `linux/arm/v7`, and `linux/arm64`: a host that pulls either name receives the image built for its own architecture, so a machine that is not amd64 no longer has to know the architecture's name to start the server. The architecture-named tags are published as before and each one still names a single architecture's image, which is what you pull when you want a particular build. Chapter 4 of the [administrator guide](docs/admin-guide.html) says which architecture a machine that imports audio needs, and the [compile guide](COMPILING.md) says how the three images and the index that carries them are built.

- Numerous fixes and improvements across the server, the administration, and the listener's web application.

## Version 7.0 (never officially released)

**Make sure to backup your config and your database before updating to Version 7.0.**

- New database schema now compatible with SQLite, MariaDB, MySQL and PostgreSQL.
- New Delayed feature which allows to delay ingested audio broadcasting for a specified amount of minutes.
- New alert sounds that can be assigned to groups, tags, systems and talkgroups.
- New system and talkgroup types to help identify the radio system.
- Talkgroups can now be assigned to more than one group.
- LED colors can now be assigned to groups, tags, systems and talkgroups.
- Better call duplicates detection, thanks to the new database schema.
- Tags toggle removed in favor of multi groups assignment for talkgroups.
- AFS systems option remove and replace by system/talkgroup type provoice.
- Newer API while retaining backward compatility.
- Integrated web app migrated to Angular 15.
- Simplified talkgroup importation to a specific system.
- New /reset url path that allow reseting the user access code and talkgroups selection.
- New #UNITLBL metatag for dirwatch.

- TODO: Hold TG SYS persistent in local storage
- TODO: Ingest Site ID and API Site ID
- TODO: Ingest call DBFS and API call DBFS
- TODO: search by uid
- TODO: Display site # or label on main screen

## Version 6.6

- From now on precompiled versions of macOS will be named as such instead of darwin.
- Better example for rtlsdr-airband that leverage the new #TGHZ, #TGKHZ and #TGMHZ meta tags for dirwatch.
- Fixed dirwatch definition not always showing mask field when type is default.
- Fixed truncated source ids with SDRTrunk parser (issue #265).
- Fixed admin logs not updating if no results are found.
- New parameter http://host:port/?id=xyz added to URL that allows multiple client instances with different talkgroup selections to be retained accross sessions.

_v6.6.1_

- Fixed search issue (issue #267).

_v6.6.2_

- Fixed authentication endless loop if wrong access code is entered.

_v6.6.3_

- Fixed dirwatch validation for type trunk-recorder (issue #280).

## Version 6.5

- Fixed API looping on malformed or invalid multipart content (issue #181, #212).
- Source code updated to GO 1.18 with `interface{}` replaced by `any`.
- Removed ingest mutex for performance reasons.
- Replaced all `path.Base()` by `filepath.Base()` to fix an issue with audio filenames on Windows.
- New `Branding Label` and `Email Support` options to show on main screen (issue #220).
- New temporary avoid feature (discussion #218).
- Fixed remote address regexp (issue #225).
- Added the `ident` to `new listener` log message (discussion #226).
- New populated talkgroups won't be activated on the client if its group (or tag) is turned off (issue #227).
- Removed the duplicated webapp section from the PDF document.

_v6.5.1_

- Fixed broken functionality for `HOLD SYS` and `HOLD TG` (issue #228).

_v6.5.2_

- Fixed erratic listeners count.
- Show call date on main screen when call is older than one day (issue #229).
- Fixed dirwatch #DATE, #TIME and #ZTIME regexp to accomodate filenames like 20220711082833 (issue #235).

_v6.5.3_

- Return of the -admin_password option to reset the administrator password in case of forgetting.
- New `<iframe>` wrapper in `docs/examples/iframe` for those who want to give more information to their users.
- Fixed systems.write constraint failed (issue #241).
- Add filename to dirwatch error messages (issue #248).
- Dirwatch.type=default now defaults to the current date and time if none are provided by the metatags (discussion #250).

_v6.5.4_

- Fixed some warnings when linting server code.
- New dirwatch type `DSDPlus Fast Lane` (discussion #244).
- Added new error catches on dirwatch (issue 254).
- Fixed search by inaccurate time (issue #258).
- Reverted sync.Map to regular map with sync.Mutex.

_v6.5.5_

- Fixed concurrent map read and map write on dirwatch.

_v6.5.6_

- Fixed Clients lockup by removing mutex on some unecessary Clients methods.
- Better `DSDPlus Fast Lane` parser. Tested with `ConP(BS)`, `DMR(BS)`, `NEXEDGE48(CS)`, `NEXEDGE48(CB)`, `NEXEDGE48(TB)`, `NEXEDGE96(CB)`, `NEXEDGE96(CS)`, `NEXEDGE96(TB)`, `P25(BS)` and `P25`.
- Fixed unit aliases not displaying on the main screen under certain circumstances.
- New incremental debouncer for emitting listeners count.

## Version 6.4

- New `-cmd` command line options to allow advanced administrative tasks.
- New playback mode goes live options which is not enabled by default (issue #175).
- Fixed logs retrieval from administrative dashboard (issue #193).
- Improved field conversions when retrieving calls from a mysql/mariadb database (issue #194, #198).
- Highlight replayed call on the history list (issue #196).

_v6.4.1_

- New 12-Hour time format option (issue #205).
- New audio conversion options which replace the disable audio conversion option.
- Keep database connections open and don't close them when idle.
- Log the origin of listeners.
- Fixed timestamp format when checking for call duplicates.
- Fixed http timeouts on call ingestions or admin config save when dowstream takes too long (issue #197).

_v6.4.2_

- Revert the last changes to the SDR Trunk parser (issue #206).

_v6.4.3_

- Add a note on the dirwatch admin screen about sdr-trunk.
- Starts client read/write pumps before registering with the controller (issue #181, #212).

_v6.4.4_

- Don't emit calls to listeners in separate GO routine to stay in sync with call ingestion.

_v6.4.5_

- SQL idle connections now expiring after 1 minute.
- Reverted defer rows.Close() to simple rows.Close().

## Version 6.3

- Changed scroll speed when drag droping talkgroups or units in a system (discussion #170).
- System Ids listed in the `Config / Options / AFS Systems` will have their talkgroup Ids displayed in AFS format (issue #163).
- New dirwatch meta tags #GROUP #SYSLBL #TAG #TGAFS and #UNIT for better ProScan compatibility (issue #164).
- Playback mode will now catch up to live (issue #175).
- Dirwatch code rewrite (issue #177).

_v6.3.1_

- Playback mode catch up to live, then swith to livefeed mode.
- Removed the mutex lock on Clients.Count which led to a deadlock and froze call ingestion.

_v6.3.2_

- New #TGLBL metatag for dirwatch for ProScan (%C) or alike.
- Fixed `semacquire` lockup in Clients (issue #177, #181, #182).
- Replay button now replays from history if pressed multiple times quickly (issue #186).

_v6.3.3_

- Fixed concurrent map writes fatal error in dirwatch (issue #187).
- Brighter LED colors and new orange color.
- Fixed call id when retrieved from a MySQL database.
- Add loudnorm audio filter to the ffmpeg audio conversion.
- Show the real IP address in the logs taking into account if behind a proxy.
- Fixed panic when emitting a call to clients.

_v6.3.4_

- Fixed ffmpeg audio filter not available on older version (issue #189).
- Improved logging when run as a service, Windows users can now see these logs in the events viewer.
- Dirwatch now catches panic errors and logs them.

_v6.3.5_

- Replace standard map with sync.map in dirwatch.
- Fixed the ffmpeg version test.
- Fixed led color type, orage -> orange.
- Fixed incorrect options when reading from a mysql database (issue #190).

_v6.3.6_

- Fixed systems order properties not sent to clients.
- Fixed side panels not scrolling to top when opened.

## Version 6.2

- New max clients options which is 200 by default.
- New show listeners count options which is disabled by default (issue #125).
- Fixed panic: concurrent write to websocket connection on goroutine.
- Fixed units import from SDR Trunk (issue #150).

_v6.2.1_

- Fixed SIGSEGV error in Units.Merge (issue #151).

_v6.2.2_

- Fixed another SIGSEGV error in Units.Merge (issue #151).

_v6.2.3_

- New random UUID in the JSON-Web Token payload.
- Fixed dirwatch not properly shutting down when a new configuration is applied.
- Fixed dashboard logout not sending HTTP 200 OK status.
- Clear the active dirwatch list when stopped.
- Pauses calls ingestion before database pruning.
- Fixed regex for units in driwatch type SDRTrunk (discussion #155).
- Update SQLite driver.

_v6.2.4_

- Fixed call frequencies table not being transmitted to downstream.
- Avoid using setInterval and setTimeout in the webapp.
- Fixed talkgroup search filter upon new configuration (issue #158).

_v6.2.5_

- Fixed unnecessary auto populate of unit id/label (issue #160).

## Version 6.1

- Calls now support patched talkgroups.
- New search patched talkgroups option which is disabled by default.
- Talkgroups and units are now stored in their own database table.
- New units CSV importer.
- Fixed blacklisted talkgroups being created anyway when autopopulate is enabled.
- Fixed compatibility with mysql/mariadb (default sqlite is still recommended).

_v6.1.1_

- Fixed `unknown datetime format sql.NullString` error.

_v6.1.2_

- Fixed image links in webapp.md (issue #76).
- Fixed SIGSEGV when trying to autopopulate (issue #77).
- Fixed parsing SDRTrunk meta data.
- Dirwatch type trunk-recorder now deletes json files without audio (when deleteAfter is set).
- Add a new `docs/update-from-v5.md` document.

_v6.1.3_

- Fixed concurrent config write when autopopulate is enabled (issue #77).
- Fixed API in regards to audio filename and audio type (issue #78).
- Fixed migration error on mysql database (issue #86).
- Fixed some calls not playing on the native app (issue #87).
- Fixed admin password not read from mysql.

_v6.1.4_

- Talkgroup label now syncs with the talkgroup_tag from the API or dirwatch (issue #80).
- Fixed more migration errors on mysql database (issue #86).
- Fixed config export not working with non latin-1 characters (issue #89).
- Fixed talkgroup label from dirwatch type sdrtrunk (discussion #98).
- Fixed SIGSEGV (issue #100).
- New `patch` indicator for patched talkgroups.

_v6.1.5_

- Fixed trunk-recorder API (issue #104).
- Fixed for avoid/patch flags on main display not beaving as expected.
- Fixed downstream not sending sources data.
- Fixed dirwatch crashing when config is updated.

_v6.1.6_

- Fixed webapp not reporting the correct version.

_v6.1.7_

- More concurrency mutexes to resolve SQL_BUSY errors.
- Better internal management of dirwatches.
- Fixed SDRTrunk files not being ingested (discussion #108).
- Fixed Trunk Recorder talkgroup_tag assign to the wrong property (issue #115).
- Improved the way the talkgroup label and name are autopopulated. If Trunk Recorder sends a talkgroup_tag with an empty value or with a single `-`, it will not overwrite the talkgroup label.

_v6.1.8_

- New dirwatch masks #TGHZ, #TGKHZ and #TGMHZ which allow to set talkgroup id based on frequency.

_v6.1.9_

- Fixed talkgroup sorting issue when importing from a CSV file (issue #119).
- Fixed SIGSEGV (issue #120).

_v6.1.10_

- Backport dirwatch delay value from v5.1.

_v6.1.11_

- Fixed connection errors when behind a reverse-proxy.
- Fixed disappearing talkgroups (issue #127).

_v6.1.12_

- Fixed too many open files (issue #129).
- Cosmetic: AVOID and PATCH flags now only appear when needed.

_v6.1.13_

- Better handling of dead client connections.
- Fixed too many open files (issue #129).
- Remove net.http error messages from the output (issue #131).

_v6.1.14_

- Fixed FAQ section not being added to the PDF documents.
- Bump delay before killing unauthenticated clients from 10 seconds to 60 seconds.
- Remove the gitter.im support forum from the documentation and prefer github discussions.

_v6.1.15_

- Fixed access and downstreams order not retained.
- Remove the self-signed certificate generator (-ssl create) as it was causing more problems than solutions.
- Client handling and call ingestion now run on 2 different threads (issue #135).
- Fixed downstream talkgroup select keeps reverting to all talkgroups (issue #136).

_v6.1.16_

- Fixed concurrent map access for clients.
- Some tweaks to websocket management.

## Version 6.0

- Backend server rewritten in Go for better performance and ease of installation.
- New toggle by tags option to toggle talkgroups by their tag in addition to their group.
- Buttons on the select panel now sound differently depending on their state.
- You can now filter calls by date and time on the search panel.
- Installable as a service from the command line.
- Let's Encrypt automatic generation of certificates from the command line.
- A bunch of minor fixes and improvements.

### BREAKING CHANGES SINCE V5

[Rdio Scanner](https://github.com/chuot/rdio-scanner) is now distributed as a precompiled executable in a zip file, which also contains documentation on how it works.

The backend server has been completely rewritten in GO language. Therefore, all the subpackages used in v5 had to be replaced with new ones. These new subpackages do not necessarily have the same functionality as those of v5.

- No more polling mode for _dirwatch_, which in a way is a good thing as polling was disastrous for CPU consumption. The alternative is to install a local instance and use the downstream feature to feed your main instance.
- Due to the polling situation, the Docker version of Rdio Scanner doesn't have the dirwatch feature.
- Default database name changed from _database.sqlite_ to _rdio-scanner.db_. You will need to rename your database file with the new name if you want to convert it. Otherwise, a new database will be created.

_v6.0.1_

- Fixed button sound on select panel for TG (beep state inverted)
- Auto populate system units (issue #66)

_v6.0.2_

- Try to fix the SQL_BUSY error (issue #67).
- Fixed `-service stop` timing out before exiting.
- Drop the ApiKey uniqueness of the downstreams database table.
- Fixed auto-populating the database with empty units tag.

_v6.0.3_

- Fixed strconv.Atoi: invalid syntax for dirwatch type sdrtrunk.
- Fixed the new version available dialog opening more than once.

_v6.0.4_

- Fixed wrong time calculation in prune scheduler.
- More fix on the SQL_BUSY error (issue #67).
- Support files (certs, db, ini) are now created in the same folder as the executable, if the folder is writable, or under a `Rdio Scanner` folder in the user's home folder.
- Some code refactoring.

_v6.0.5_

- Force mime type to `application/javascript` for `.js` extensions. (see https://github.com/golang/go/issues/32350).
- New `-base_dir` option to specify the directory where all data will be written.
- New Docker container with disabled dirwatch.

_v6.0.6_

- Fixed an issue with not closing the database when restarting the host platform (issue #71).
- Fixed SDRTunk parser when artist tag contains CTCSS tones.
- Platforms linux/amd64, linux/arm and linux/arm64 are now available for the Docker container.

_v6.0.7_

- Fixed dropped connections when going through a proxy.

## Version 5.2

- Change to how the server reports version.
- Fixed cmd.js exiting on inexistant session token keystore.
- Fixed issue with iframe.
- Node modules updated for security fixes.

_v5.2.1_

- Fixed talkgroup header on the search panel (issue #47).
- Update dirwatch meta tags #DATE, #TIME and #ZTIME for SDRSharp compatibility (issue #48).
- Fixed dirwath date and time parsing bug.
- Configurable call duplicate detection time frame.

_v5.2.2_

- Little changes to the main screen history layout, more room for the second and third columns.
- Node modules updates.

_v5.2.3_

- Change history columns padding from 1px to 6px on the main screen.
- Fixed a bug in the admin api where the server crash when saving new config from the admin dashboard.

_v5.2.4_

- Updated to Angular 12.2.
- New update prompt for clients when server is updated.
- Fixed unaligned back arrow on the search panel.

_v5.2.5_

- STS command removed from the server.
- Minor fixes here and there.
- README.md updated.
- Documentation images resized.

_v5.2.6_

- Fixed crash when when options.pruneDays = 0.

_v5.2.7_

- Fixed handling of JSON datatypes on MySQL/MariaDB database backend.
- Fixed listeners count.

_V5.2.8_

- Fixed SQLite does not support TEXT with options.

_V5.2.9_

- Fixed bad code for server options parsing.
- Increase dirwatch polling interval from 1000ms to 2500ms.

## Version 5.1

This one is a big one... **Be sure to backup your config.json and your database.sqlite before updating.**

- With the exception of some parameters like the SSL certificates, all configurations have been moved to an administrative dashboard for easier configuration. No more config.json editing!
- Access codes can now be set with a limit of simultaneous connections. It is also possible to configure an expiration date for each access codes.
- Auto populate option can now be set per system in addition to globally.
- Duplicate call detection is now optional and can be disabled from the options section of the administrative dashboard.
- On a per system basis, it is now possible to blacklist certain talkgroup IDs against ingestion.
- Groups and tags are now defined in their own section, then linked to talkgroup definitions.
- Server logs are now stored in the database and accessed through the administrative dashboard, in addition to the standard output.
- Talkgroups CSV files can now be loaded in from the administrative dashboard.
- Server configuration can be exported/imported to/from a JSON file.
- The downstream id_as property is gone due to its complexity of implementation with the new systems/talkgroups selection dialog for access codes, downstreams and apikeys.
- The keyboard shortcuts are a thing of the past. They caused conflicts with other features.
- Minor changes to the webapp look, less rounded.
- Talkgroup buttons label now wraps on 2 lines.

_v5.1.1_

- Fixed database migration script to version 5.1 to filter out duplicate property values on unique fields.
- Fixed payload too large error message when saving configuration from the administrative dashboard.
- Bring back the load-rrdb, load-tr and random uuid command line tools.

_v5.1.2_

- Fixed config class not returning proper id properties when new records are added.
- Fixed database migration script to version 5.1 when on mysql.
- Fixed bad logic in apiKey validation.
- Remove the autoJsonMap from the sequelize dialectOptions.
- Client updated to angular 12.

## Version 5.0

- Add rdioScanner.options.autoPopulate which by default is true. The configuration file will now be automatically populated from new received calls with unknown system/talkgroup.
- Add rdioScanner.options.sortTalkgroupswhich by default is false. Sort talkgroups based on their ID.
- Remove default rdioScanner.systems for new installation, since now we have autoPopulate.
- Node modules update.

_v5.0.1_

- Remove the EBU R128 loudness normalization as it's not working as intended.
- Fixed the API key validation when using the complex syntax.

_v5.0.2_

- Fixed rdioScanner.options.disableAudioConversion which was ignored when true.

_v5.0.3_

- Fixed error with docker builds where sequelize can't find the sqlite database.

_v5.0.4_

- Improvement to load-rrdb and load-rr functions.
- Sort groups on the selection panel.
- Allow downstream to other instances running with self-signed certificates.
- Node modules update.

_v5.0.5_

- Node modules security update.
- Improve documentation in regards to minimal Node.js LTS version.
- Add python to build requirements (to be able to build SQLite node module).

## Version 4.9

- Add basic duplicate call detection and rejection.
- Add keyboard shortcuts for the main buttons.
- Add an avoid indicator when the talkgroup is avoided.
- Add an no link indicator when websocket connection is down.
- Node modules update.

_v4.9.1_

- Add EBU R128 loudness normalization.
- dirWatch.type="trunk-recorder" now deletes the JSON file in case the audio file is missing.
- Fixed downstream sending wrong talkgroup id.

_v4.9.2_

- Add Config.options.disableKeyboardShortcuts to make everyone a happy camper.

## Version 4.8

- Add downstream.system.id_as property to allow export system with a different id.
- Add system.order for system list ordering on the client side.
- Fixed client main screen unscrollable overflow while in landscape.
- Fixed issue 26 - date in documentation for mask isn't clear.
- The skip button now also allows you to skip the one second delay between calls.
- Node modules update.

_v4.8.1_

- Refactor panels' back button and make them fixed at the viewport top.
- Node modules update.

_v4.8.2_

- Fixed dirWatch.type='sdr-trunk' metatag artist as source is now optional.
- Fixed dirWatch.type='sdr-trunk' metatag title as talkgroup.id.
- Web app now running with Angular 11.
- Node modules update.

_v4.8.3_

- Add the ability to overwrite the default dirWatch extension for type sdr-trunk and trunk-recorder.
- Fixed dirWatch.disabled being ignored.
- Node modules update.

_v4.8.4_

- Fixed the timezone issue when on mariadb.
- Fixed downstream sending wrong talkgroup id.
- Node modules security update.

_v4.8.5_

- Fixed broken dirwatch.delay.
- Node modules update.

## Version 4.7

- New dirWatch.type='sdr-trunk'.
- New search panel layout with new group and tag filters.
- Add load-tr to load Trunk Recorder talkgroups csv.
- Remove Config.options.allowDownloads, but the feature remains.
- Remove Config.options.useGroup, but the feature remains.
- Bug fixes.

_v4.7.1_

- Fixed crash on client when access to talkgroups is restricted with a password.

_v4.7.2_

- Fixed Keypad beeps not working on iOS.
- Fixed pause not going off due to the above bug.

_v4.7.3_

- Fixed websocket not connection on ssl.

_v4.7.4_

- Fixed display width too wide when long talkgroup name.

_v4.7.5_

- Fixed playback mode getting mixed up if clicking too fast on play.
- Fixed side panels background color inheritance.
- Node modules update.

_v4.7.6_

- Fixed search results not going back to page 1 when search filters are modified.
- Skip next button no longer emit a denied beeps sequence when pushed while there's no audio playing.
- Node modules update.

## Version 4.6

- Fixed documentation in regards to load-rrd in install-github.md.
- Fixed database absolute path in config.json.
- Remove config.options.useLed.
- Rename Config.options.keyBeep to Config.options.keypadBeeps.
- Config.options.keypadBeeps now with presets instead of full pattern declaration.
- Bug fixes.

## Version 4.5

- Config.options.keyBeep which by default is true.
- Bug fixes.

## Version 4.4

- Config.systems.talkgroups.patches to group many talkgroups (patches) into one talkgroup.id.
- Config.options now groups allowDownloads, disableAudioConversion, pruneDays, useDimmer, useGroup and useLed options instead of having them spread all over the config file.
- Client will always display talkgroup id on the right side instead of 0 when call is analog.
- Fixed annoying bug when next call queued to play is still played even though offline continuous play mode is turned off.
- Talkgroup ID is displayed no matter what and unit ID is displayed only if known.

## Version 4.3

- Add metatags to converted audio files.
- Automatic database migration on startup.
- Client now on Angular 10 in strict mode.
- Dockerized.
- Fixed downstream not being triggered when a new call imported.
- Fixed dirWatch mask parser and new mask metatags.
- Fixed stop button on the search panel when in offline play mode.
- Fixed SSL certificate handling.
- Rewritten documentation.

## Version 4.2

- Fixed possible race conditions....
- Added websocket keepalive which helps mobile clients when switching from/to wifi/wan.
- Better playback offline mode animations and queue count.
- New dirWatch.mask option to simplify meta data import.

## Version 4.1

- New playback mode.

## Version 4.0

- GraphQL replaced by a pure websocket command and control system.
- `server/.env` replaced by a `server/config.json`.
- Systems are now configured through `server/config.json`, which also invalidate the script `upload-system`.
- Indexes which result in much faster access to archived audio files.
- Add SSL mode.
- Restrict systems/talkgroups access with passwords.
- Directory watch and automatic audio files ingestion.
- Automatic m4a/aac file conversion for better compatibility/performance.
- Selectively share systems/talkgroups to other instances via downstreams.
- Customizable LED colors by systems/talkgroups.
- Dimmable display based on active call.

### Upgrading from version 3

- Your `server/.env` file will be used to create the new `server/config.json` file. Then the `server/.env` will be deleted.
- The `rdioScannerSystems` table will be used to create the _rdioScanner.systems_ within `server/config.json`. Then the `rdioScannerSystems` table will be purged.
- The `rdioScannerCalls` table will be rebuilt, which can be pretty long on some systems.
- It is no longer possible to upload neither your TALKGROUP.CSV nor you ALIAS.CSV files to _Rdio Scanner_. Instead, you have to define them in the `server/config.json` file.

> YOU SHOULD BACKUP YOUR `SERVER/.ENV` FILE AND YOUR DATABASE PRIOR TO UPGRADING, JUST IN CASE. WE'VE TESTED THE UPGRADE PROCESS MANY TIMES, BUT WE CAN'T KNOW FOR SURE IF IT'S GOING TO WORK WELL ON YOUR SIDE.

## Version 3.1

- Client now on Angular 9.
- Display listeners count on the server's end.

## Version 3.0

- Unit aliases support, display names instead of unit ID.
- Download calls from the search panel.
- New configuration options: _allowDownload_ and _useGroup_.

> Note that you can only update from version 2.0 and above. You have to do a fresh install if your actual version is prior to version 2.0.

## Version 2.5

- New group toggle on the select panel.

## Version 2.1

- Various speed improvements for searching stored calls.

## Version 2.0

- Ditched meteor in favour of GraphQL.

## Version 1.0

- First public version.
