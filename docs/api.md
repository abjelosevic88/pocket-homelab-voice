# API

Everything the UI does goes through `/api/v1`, JSON in and out. Sign in with the session cookie, or send a personal token (Settings → API & shortcuts) as `Authorization: Bearer pvo_…`. Each person sees only their own memos: another person's id answers 404.

## Memos

| Call | What |
|---|---|
| `GET /memos?q&kind&tag&folder&inbox=1&starred=1&status&from&to&limit&offset&oldest=1` | `{items, total, counts: {all, inbox, starred, working, failed, minutes}}`, newest first. `q` searches title and words, accents and alphabet ignored; `from`/`to` are local days; `folder` is a folder id or `none` |
| `POST /memos` | multipart: `file` (any recording), optional `title`, `kind`, `tags`, `recorded_at` (RFC 3339), `duration_ms`, `language`, `from` (`upload`), `folder_id`, `meeting=1` (see Meetings) — queued to be written out. Or JSON `{text, title, kind, tags, recorded_at, folder_id}` for a typed memo. From a linked app also `source_ref` (sending the same one twice returns the first) |
| `GET /memos/{id}` | The memo: `status` (queued, working, done, failed) with `progress` `{stage, pct}` and `queue` while it waits, `transcript`, `segments` `[{s, e, t}]` (ms), `tidy`, `summary`, `kind`, `tags`, `folder_id` (0 = none), `actions`, `sent`, `audio_url` |
| `PUT /memos/{id}` | Any of `title`, `transcript`, `tidy`, `summary`, `kind`, `tags`, `starred`, `filed`, `recorded_at`, `folder_id` (0 = take it out of its folder) |
| `DELETE /memos/{id}` | The memo and its recording; what was sent to other apps stays there |
| `GET /memos/{id}/audio` | The recording (range requests work); `?download=1` to save it |
| `POST /memos/{id}/retry {language}` | Write it out again |
| `POST /memos/{id}/tidy` | Tidy it up with AI now |
| `POST /memos/{id}/part` | `{from,to}` in ms: sum up that part with AI (only its words go to the AI; nothing is saved) → `{title,summary,points}` |
| `POST /memos/{id}/actions/{i} {skipped}` | Skip a suggestion, or bring it back |
| `POST /memos/{id}/send` | `{to: note\|daily\|task\|event\|expense, action, title, text, folder, due, notes, list_id, start, end, location, calendar_id, amount, currency, date, account_id}` → `{sent, memo}`; `action` marks that suggestion as sent |

### Folders

The person's own containers for memos and meetings; a memo is in at most one.

| Call | What |
|---|---|
| `GET /folders` | `[{id, name, count, inbox, last_at}]` by name |
| `POST /folders {name}` | A new folder (201); a name already there (any case) answers that folder (200) |
| `GET /folders/{id}`, `PUT /folders/{id} {name}` | One folder; rename it (409 when the name is taken) |
| `DELETE /folders/{id}` | Removes the folder; its memos stay, in no folder |
| `POST /memos/folder {ids, folder_id}` | Moves up to 500 memos at once (`folder_id` 0 = out of their folder) → `{moved}` |

`actions` are what the AI found: `{type: task, title, due, notes}`, `{type: event, title, start, end, location}` (`start` is `YYYY-MM-DD` or `YYYY-MM-DDTHH:MM`), `{type: journal, text}`, `{type: expense, title, amount, currency, date}` (amount in major units); once sent they carry `sent_to`, `sent_ref`, `sent_url`.

## Meetings

`POST /memos` with `meeting=1` takes a **stereo** recording of a call: the left channel is the person's microphone ("You"), the right the computer's sound, the others on the call ("Others"). The memo gets `meeting: true` and kind `meeting`; each channel is written out on its own with its quiet stretches silenced, and the two are merged by time. Every segment then carries `speaker` (`"You"` or `"Others"`; segments of other memos have no `speaker`), and the transcript is lines `You: …` / `Others: …`. A channel that is silent the whole time is left out (a one-speaker meeting); a recording that is not stereo is written out as one voice. The AI's tidy-up of a meeting keeps the speaker labels, writes a summary with the decisions (`Decisions:` lines at the end of `summary`) and puts the action items in `actions`. The playable copy keeps both channels.

### Who spoke: voices with names

Where python3 with numpy and onnxruntime is installed (the Docker image on amd64 and arm64), the call side is then split into its voices: a pyannote segmentation model finds who speaks when, a WeSpeaker model makes a voice print of each, and the prints are grouped into the people on the call. The two models (~32 MB) are downloaded into `MODELS_DIR/speakers` the first time. Segments then carry `S1`, `S2`, … (in the order they first spoke) instead of `"Others"`, and the memo has:

- `speakers`: `[{key, name, person_id, state, score, suggest, suggest_id, hint, hint_why, rejected, ms, sample: [from, to]}]`, `You` first. `state` is `you`, `confirmed` (named by the person), `auto` (recognised by voice: `score` ≥ 0.72 against a person's voice), `suggested` ("Is this `suggest`?", score 0.50–0.72) or `unknown`. `hint` is a name the AI heard for that voice in the conversation ("Heidi, your turn" before it spoke), with `hint_why`; it never names anyone by itself. `sample` is a clear stretch to listen to.
- `speakers_status`: `""`, `working`, `done` or `failed` (with `speakers_error`).

The transcript and the tidy text use the names (`Alex: …`), else `Speaker 2: …`. Lines over silence that the speech model repeated ("Let's go." again and again where nobody spoke) are left out.

| Call | What |
|---|---|
| `POST /memos/{id}/speakers/find` | Split a meeting written out before into its voices (202; `speakers_status` is `working` until done, a few minutes for an hour). Names the person gave are kept |
| `PUT /memos/{id}/speakers/{key}` | `{name}` names a voice (a new person is made for a new name; `""` takes the name off), `{person_id}` picks someone, `{answer: "yes"\|"no"}` answers a suggestion or a recognition. Naming or saying yes keeps this meeting's voice print in the person's voice, so the next meeting recognises them; "no" is remembered for this voice. Naming two voices the same person makes them one speaker. The memo comes back |
| `POST /memos/{id}/segments/speaker` | `{indexes, speaker}`: these segments were said by `speaker` (`""` = a new voice) |
| `GET /people` | `{items: [{id, name, voices, meetings, heard_ms, last_at, learned}], available, detail}`: the people named in meetings; `learned` (0–1) is how well their voice is known; `available` says whether this server can tell voices apart (and `detail` why not) |
| `PUT /people/{id} {name}` | Rename someone, in every meeting |
| `DELETE /people/{id}` | Forget someone: their voice prints go and their meetings say `Speaker n` again |

Voice prints (256 numbers per voice) stay in the database on this server; they are not in exports.

## Dictation

The history of what Pocket Launcher's dictation on the Mac typed for you (hold a key, talk, the words go into whatever text box has focus). The client posts each finished dictation from a retrying outbox. Session cookie, a personal token and Pocket Core device tokens (`pcd_`) all work; each person sees only their own (another person's id answers 404).

| Call | What |
|---|---|
| `POST /dictations` | JSON `{ref, text, raw, app, app_id, duration_ms, engine, language, device, source, polished, dictated_at}` → `{dictation}`, **201** when new. `ref` (1–64 characters, the client's own id, e.g. a UUID) makes it idempotent per person: posting the same `ref` again answers **200** with the row as it was first stored. `text` (required, trimmed, at most 20000 characters) is what was typed; `raw` the words before AI polishing (`""` when not polished); `app` the app's name ("Slack"), `app_id` its bundle id; `duration_ms` (≥ 0) the speaking time; `engine` ("parakeet-v3", "whisper-large-v3-turbo", "voice"), `language`, `device` (the machine: "Aleksandar’s MacBook Pro", "iPhone", "Safari on iPhone"), `source` (where it was dictated: "Pocket Launcher", "Pocket AI app", "Pocket AI on the web"; default the linked app posting it, else "Pocket Launcher"), `polished`; `dictated_at` RFC 3339 with an offset (default now; more than 5 minutes in the future answers 400). The server counts the `words` |
| `GET /dictations?q&app&source&from&to&before&limit` | `{items, total, next}`, newest first. `q` finds the words in `text`, case and accents ignored ("cevapi" finds "Ćevapi"); `app` is one app exactly, `source` one source exactly; `from`/`to` are local days (`YYYY-MM-DD`, server time zone); `limit` 50 by default, at most 200; `before` is the cursor: send the `next` of the last page (`0` when there is no more). `total` counts everything that matches the filter |
| `DELETE /dictations/{id}` | 204 |
| `DELETE /dictations` | Clears all of the caller's history → `{deleted}` |
| `GET /dictations/stats` | `{words, sessions, duration_ms, saved_seconds, wpm, today: {words, sessions, saved_seconds}, week: {…}, streak, apps: [{app, sessions, words}], sources: [{app, sessions, words}] (`app` there is the source's name), days: [{date, words, sessions}]}` |

A dictation is `{id, ref, text, raw, app, app_id, duration_ms, words, engine, language, device, polished, dictated_at, created_at}`; times come back in UTC (`2026-11-05T14:28:12.000Z`).

In the stats, `saved_seconds` is the time saved over typing at 40 words a minute: the sum over dictations of `max(0, words / 40 × 60 − duration_ms / 1000)`, rounded to whole seconds. `wpm` is the speaking speed, `words / (duration_ms / 60000)` rounded (0 without any duration). `today` and `week` (the last seven days, today included) use the server's time zone; `streak` is the number of days in a row with at least one dictation up to today, or up to yesterday while today has none yet; `apps` are the top eight by sessions; `days` are the last 30 days, oldest first, with the empty ones as zeros. Every number is a whole number.

## Dictionary

Words Voice should expect and replacements, per person. An entry with an empty `replace_with` is a **word to expect** (a name, how a word is spelled); with `replace_with` it is a **replacement**: wherever the phrase is heard as whole words, in any capitals, it is written as `replace_with` (its own capitals kept).

| Call | What |
|---|---|
| `GET /dictionary` | `{items: [{id, phrase, replace_with, source, uses, created_at}]}` by phrase. `source` is `manual` or `learned`; `uses` counts how often the replacement was made |
| `POST /dictionary` | `{phrase, replace_with?, source?}` → **201** `{item}`. The same phrase again (any capitals) → **200** with the row that is there, its `replace_with` changed when one was sent. `phrase` 1–100 characters, `replace_with` at most 200, `source` `manual` (default) or `learned` |
| `PUT /dictionary/{id}` | `{phrase?, replace_with?}` → `{item}`; a phrase another entry has answers 409 |
| `DELETE /dictionary/{id}` | 204 |

Where it is used: its words (the replacement's spelling when there is one) go into the speech model's prompt after the "Names and words to expect" setting, for memos and `POST /transcribe` (Whisper uses it; Parakeet has no prompt); the replacements are made in what was written out (memo transcripts and their segments, the `POST /transcribe` answer) and in `POST /polish` and `POST /rewrite`; the AI is told the spellings when it tidies, polishes and rewrites.

## Dictation styles, polishing and rewriting

| Call | What |
|---|---|
| `GET /dictation/styles` | `{default: "natural", apps: [{app_id, app, style}]}` |
| `PUT /dictation/styles` | The same shape; replaces the whole list. Each app needs an `app_id` (bundle id) or an `app` name; the first entry for an app counts. Answers the stored styles |
| `POST /polish` | `{text, language?, style?, app?, app_id?}` → `{text, provider, style}`: dictated text tidied by the person's AI. Without `style`, the style set for the app (by `app_id`, then by `app` name) or the default. Filler words and false starts out, self-corrections resolved ("at 5 pm, actually 6 pm" → "at 6 pm"), the dictionary applied; the AI is told which app it goes into. AI not connected: **422** `{error}`; nothing is kept |
| `POST /rewrite` | `{text, instruction, language?, app?, style?}` → `{text}`: the selected `text` rewritten by the spoken `instruction` ("make it shorter", "translate to English", "reply saying yes but next week"); with empty `text`, new text written from the instruction. 30 s; AI not connected: **409** `{error}`; nothing is kept |

Styles: `natural` (punctuation, capitals, fillers out — what polishing always did), `casual` (relaxed, lower case fine, no sign-offs: chat), `formal` (complete sentences, proper punctuation: email and documents), `code` (identifiers, paths and commands kept exactly, backticks around code-like words, no full stop at the end), `none` (no AI: `POST /polish` answers the text with only the dictionary's replacements made, `provider` empty, even when no AI is connected).

## For dashboards, the journal and other apps

| Call | What |
|---|---|
| `GET /summary` | `{memos, inbox, starred, working, failed, minutes, today, latest_inbox, url, dictation_words_today, dictation_sessions_today}` |
| `GET /day/{YYYY-MM-DD}` | `{memos: [{id, title, kind, time, duration_ms, summary, text, status, sent, url}], count, duration_ms}` — what Pocket Day writes into the journal |
| `GET /search?q&limit` | `{items, total, dictations: {items, total}}`: the memos, and the dictations with these words |
| `GET /tags`, `GET /kinds` | Tags with counts; kinds and how many of each |
| `POST /transcribe` | multipart `file`, optional `language` and `model` → `{text, language, segments, engine}`. Written out with the person's engine, language and words; nothing is kept. With the person's `drop_fillers` setting (on unless turned off) hesitation sounds ("uh", "um", "hmm", "eee"…) are taken out of `text` and `segments` without AI; "mhm", "uh-huh" and real words stay. `model` is an id from `GET /speech` (`parakeet-tdt-0.6b-v3-q8_0`, `large-v3-turbo-q5_0`, …) for this one recording; without it, the dictation model (Parakeet unless an admin picked another). Unknown id: **400**; not downloaded here: **422** |
| `GET /speech` | How memos are written out: engine, ready, the memo and dictation models and every model with its engine and download state; the person's `drop_fillers` and `latin`, so apps that write dictation out on their own device (Pocket Launcher, the Pocket AI phone app) do the same |

## Pocket Search, Pocket Day and Pocket Hub

Voice answers these of the routes every Pocket app can offer (`docs/capabilities.md` in Pocket Core), so Pocket Search, Pocket Day and Pocket Hub find it on their own. Each has its own link scope that opens that one route and nothing else; a signed-in person or a personal token can call them too. The `GET` routes only read what is stored: nothing is written out, tidied, sent on or removed. `POST /pocket/waiting` is the one that changes something: one memo in your inbox, in one of the four ways below. Addresses (`url`) are paths in the app. There is no quick capture: a memo is a recording.

| Route | Scope | What |
|---|---|---|
| `GET /pocket/search?q&limit` | `pocket:search` | `{items}`: memos and meetings by title, summary, tidy text, words and tags (`id` `memo:<id>`, `url` `/memos/<id>`), and dictations by their text (`id` `dictation:<id>`, `url` the Dictation page searched for the same words). A match in the title comes first, then the other memos, then dictations, newest first within each. `kind` is memo, meeting or dictation; `snippet` is the part of the text that matched, the length and the day ("…call the dentist about the crown… · 2 min · 12 Nov"); a dictation also says the app it went into. Meetings name only the people their page names |
| `GET /pocket/day/{date}[?tz=]` | `pocket:day` | `{date, summary, items, metrics}`: the memos and meetings recorded that day (in `tz`, else the server's) and written out, as `GET /day/{date}` reads them. An item has `time`, `minutes`, `title`, `kind` (memo or meeting), `sub` (the folder, and who was on a call once named: "with Alex and Mia"), `note` (the summary) and `url`. `summary` is "2 memos, 1 meeting (45 min)"; dictations are numbers in `metrics` (Dictations, Words dictated), and the summary only on a day with nothing recorded ("3 dictations") |
| `GET /pocket/widget` | `pocket:widget` | `{line, items, url}`: the newest memos and meetings, the ones being written out first, then those with suggestions still to send on. `detail` is the length and when ("2 min · today 09:30 · 2 to send on"); `line` is "3 memos today, 1 being written out", empty when there is nothing to say |
| `GET /pocket/waiting?limit` | `pocket:waiting` | `{total, items, kinds, url}`: your inbox for Pocket Hub's "Needs you" list, exactly as `GET /memos?inbox=1` lists it and `GET /summary` counts it (`inbox`): every memo and meeting you have not marked done or sent on, newest first, the ones still being written out included. `total` is the whole inbox, `items` the first `limit` (20 unless asked, at most 50). An item has `id` (the memo's id), `kind` (memo or meeting), `title` (or the first words), `detail` (the length and when, as in the widget), `text` (the tidy version, else the words as said, up to 2,000 characters), `since` (when it was recorded), `url` (`/memos/<id>`) and `actions`, the ones that fit it. `url` of the answer is `/inbox` |
| `POST /pocket/waiting` | `pocket:decide` | `{request_id, id, kind, action, value}` → `{line, waiting, url}`. Does one thing to one memo in your inbox, the way the memo's own buttons do it: `done` (kept, out of the inbox), `note` (saved as a note in Pocket Notes, like Send → Save as a note with nothing changed in the form), `task` (a task in Pocket Tasks, `value` is what the task says, with a link back to the memo) or `star` (starred, stays in the inbox). `note` and `task` are listed for a memo only when you reach that app (Settings → Connected apps), `note` only when the memo has words and is not a note yet, `star` only without a star. After `note` or `task` the memo leaves the inbox unless you switched "Sending takes a memo out of the inbox" off; `waiting` says whether it is still there. A memo that is not yours, is deleted or is out of the inbox already answers **404** and nothing is touched; something you can fix (the app is not connected, it said no) answers **400** with the sentence. The same `request_id` again gets the same answer and nothing is done twice. When Pocket Notes or Pocket Tasks gave no clear answer, the same request is refused instead of sent again, because the note or task may be there. There is no delete here: Voice has no bin, a deleted memo is gone |

## Links (Pocket Core)

Voice offers `voice:read` (memos, a memo and its recording, summary, day, search, tags, folders, kinds, the dictation history: `GET /dictations`, `GET /dictations/stats`; the dictionary and styles: `GET /dictionary`, `GET /dictation/styles`), `voice:write` (`POST /memos`, and `PUT/DELETE` of the memos that app added) and `voice:transcribe` (`POST /transcribe`, `POST /polish`, `POST /rewrite`, `GET /speech`, and `POST /dictations` to add what was dictated to the history). Everything else answers 403 to a link token, including every change to the dictionary and the styles, and reading or deleting the dictation history.

Pocket Move can copy your memos out and bring them in: `move:export` reads `GET /export.json` (`kind: pocket`) and `GET /export.zip` (the recordings with their words), `move:import` posts a Pocket Voice export to `POST /import` (adds, never deletes; a second run adds nothing). `GET /pocket/portable` describes both.

It uses Pocket Notes (`notes:write`, `notes:read`), Pocket Tasks (`tasks:write`, `tasks:read`), Pocket Calendar (`calendar:write`, `calendar:read`), Pocket Money (`transactions:write`, `accounts:read`) and Pocket AI inference. Events, each with `user_email` and subject `memo:<id>`: `voice.memo_recorded`, `voice.memo_transcribed` (also `text`, `engine`, `language`) and `voice.memo_filed` (`app`, `kind`, `ref`, `item_title`, `item_url`).

## The rest

`GET/PUT /settings`, `GET /storage` (where the caller's recordings are kept, how many are where, the move under way, the places on offer), `PUT /storage {kind: box|folder|files|nextcloud|webdav, path, url, user, password}` (checks the place can be written, then moves every recording there), `GET /settings/system`, `POST /speech/models/{id}` and `DELETE /speech/models/{id}` (admin: download or remove a model), `GET /links/notes/folders`, `/links/tasks/lists`, `/links/calendar/calendars`, `/links/money/accounts`, `/links/money/categories`, `GET /ai/status`, `GET /ai/models`, `POST /integrations/test {which}`, `POST /notify/test`, `POST /notify/check` (send the morning message now), `GET/POST/DELETE /tokens`, `GET /backup` (admin), `GET /export.json` (memos, where they went, the dictation history, the dictionary and the styles), `GET /export.zip`, `POST /import` (a Pocket Voice export). Health: `GET /healthz`, `/readyz`, `/metrics`.
