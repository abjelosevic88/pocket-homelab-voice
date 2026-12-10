<p align="center"><img src="web/public/favicon.svg" width="72" alt=""></p>
<h1 align="center">Pocket Voice</h1>
<p align="center">Voice memos on your own server: record on your phone, and the words are written out right there by whisper.cpp — no audio leaves the box. Pocket AI tidies them up, gives each a title and a summary, and finds the tasks, appointments, journal lines and money in what you said; one tap sends them to your notes, today's note, your tasks, your calendar or Pocket Money. Bring in the memos you already have (Apple Voice Memos, WhatsApp voice notes, any audio file), and let other apps write out their dictation here too.<br>One Go binary, one SQLite file, one volume. Part of the Pocket apps; works on its own too.</p>
<p align="center">
  <a href="https://github.com/abjelosevic88/pocket-homelab-voice/actions"><img src="https://github.com/abjelosevic88/pocket-homelab-voice/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/abjelosevic88/pocket-homelab-voice/pkgs/container/pocket-homelab-voice"><img src="https://img.shields.io/badge/ghcr.io-amd64%20%7C%20arm64%20%7C%20armv7-blue" alt="image"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-green" alt="MIT"></a>
</p>

---

<p align="center"><img src="docs/screenshots/desktop-memo.png" width="900" alt="A memo: the recording, what the AI found in it, the tidy words and where to send it"></p>

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/desktop-inbox.png" alt="The inbox: memos not dealt with yet, by day"></td>
    <td width="50%"><img src="docs/screenshots/desktop-all.png" alt="All memos by day"></td>
  </tr>
  <tr>
    <td align="center"><sub>The inbox: what you recorded and have not dealt with, with how many suggestions each memo has and where it already went.</sub></td>
    <td align="center"><sub>Every memo by day, with search that ignores accents and alphabets; by kind and by tag in the sidebar.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/phone-memo.png" alt="A memo on a phone"></td>
    <td width="50%"><img src="docs/screenshots/phone-memo-dark.png" alt="A Bosnian memo, its words as said, dark mode"></td>
  </tr>
  <tr>
    <td align="center"><sub>Made for the phone: the microphone button records, the tasks it heard are one tap away.</sub></td>
    <td align="center"><sub>The words follow along as it plays; tap a sentence to hear it. Light and dark follow the system.</sub></td>
  </tr>
</table>

<p align="center"><img src="docs/screenshots/desktop-meeting.png" width="900" alt="A meeting: a lane and a chip per voice under the waveform, and Who's who with a voice named by you, one recognised, one asked about and one with a name heard in the call"></p>
<p align="center"><sub>A meeting: each voice on the call gets its lane and its share of the talk. Name a voice once and the next meeting knows it; when Voice is not sure it asks, and it suggests names it heard in the conversation.</sub></p>

## What it does

- **Record** in the browser on your phone or computer: a calm level line, pause and resume, the screen stays on. Stop, and it is saved and written out. A recording that cannot be sent is never thrown away: try again, or save the file.
- **Written out on your server** by whisper.cpp (in the Docker image for Intel/AMD and ARM64): NVIDIA's Parakeet (about ten times faster, 25 European languages) or OpenAI's Whisper from Fast to Best (about 99 languages), one model for memos and one for dictation from other apps, downloaded when first chosen. Your language or automatic, names and words to expect, and Serbian in Latin letters. Or, per person, OpenAI's transcription API or any OpenAI-compatible speech server.
- **Listen and read along**: a waveform you can tap anywhere, ten seconds back and forward, 1–2× speed, and the words highlighted as they are spoken; tap a sentence to hear it. Correct the words by hand.
- **Tidied up by AI** (Pocket AI through Core, or your own OpenAI key; only the words go, never the recording): punctuation and paragraphs without the "um"s, a title, a short summary, what the memo is about (note, to-do, idea, journal, meeting, shopping, reminder) and a few tags.
- **What it found, one tap away**: tasks with the day you said ("call the dentist tomorrow"), appointments with the time and place, a line for today's journal, money you spent. Nothing goes anywhere until you press its button; skip what you don't want.
- **Send it where it belongs**: a note in Pocket Notes (in your folder, the summary on top and a link back to the recording), a line in today's note, tasks in Pocket Tasks, an event in Pocket Calendar, an expense in Pocket Money. Each memo shows what went where.
- **An inbox**: what you have not dealt with yet. Sending a memo somewhere (or ticking it) takes it out. All memos by day (with what you dictated on the Mac in between), starred, by kind and by tag, a right-click menu on every row (done, star, send, kind, copy, delete), and search that ignores accents and alphabets ("cevapi" finds "Ćevapi" and "ЋЕВАПИ").
- **Bring them in**: Apple Voice Memos, your phone's recorder, WhatsApp voice notes, any m4a, mp3, wav, ogg, opus, webm or flac — each with the day it was recorded. Or type a memo.
- **Dictation history**: what Pocket Launcher's dictation on the Mac typed for you (hold a key, talk, the words go into whatever app you are in) shows up among your memos and on the Dictation page, by day, with the app it went into, how long you spoke and what it was before AI polishing. On top: words, sessions and the time saved over typing, today's numbers, your streak, your speaking speed and a month of words per day. Filter by app, search, copy, delete, clear.
- **Your dictionary**: names and words to expect, and replacements ("pocket ai" → "Pocket AI"), used when memos are written out, in dictation and when it is polished. **Styles per app** for dictation (natural, casual for chat, formal for email, code for editors and terminals, or no AI), self-corrections resolved ("at 5, actually 6" → "at 6"), and **rewriting by voice**: select text on the Mac, say "make it shorter" or "reply yes but next week".
- **Meetings**: Pocket Launcher records a call in stereo (you on the left, the call on the right); Voice writes out each side, shows who said what, and the AI writes the summary, the decisions and the action items. When your microphone hears the call (no headphones), that echo is left out, so "You" is only what you said. The waveform takes the colour of who was talking, with a lane each for you and the others and how much each talked; light up one speaker to step through their turns.
- **Who's who**: the call side of a meeting is split into its voices on your own server (pyannote + WeSpeaker models, no audio leaves the box). Name a voice once and Voice learns it: the next meeting names them by itself when it is sure, asks "Is this Alex?" when it is not, and suggests names it heard in the conversation ("Heidi, your turn"). Tap a name in the words to say who really said it; **People** lists the voices you named, to rename or forget.
- **Pick a part**: drag across the waveform to pick a stretch of any recording: play just that, see who talked how much and what was said there, have the AI sum it up, copy it or a link to it (`?part=750-1125`).
- **Keep recordings** forever or let them go after a month to a year (the words stay; starred memos keep theirs).
- **Keep them where you like**: on the server, in a folder the admin offers (a NAS share), in your Pocket Files, Nextcloud or any WebDAV server. Each one lands there as `2026/11/2026-11-06 12.00 Daily Team Meeting (10).m4a` once written out, plays from there (seeking included), and choosing another place moves them all.
- **Pushes** through Apprise, ntfy or a webhook: a long memo written out, one that could not be, and a morning list of memos to file.
- **Everyone their own**: each person has their own memos, recordings, settings and connections; admins see no one else's.
- **Export** as JSON (memos and dictation history, and back in, idempotent) or every recording with its words as a ZIP; a whole-database backup for admins.

## Run it

```sh
docker run -d --name pocket-voice -p 8080:8080 -v ./data:/data \
  -e BASE_URL=https://voice.example.com -e SECURE_COOKIES=true \
  ghcr.io/abjelosevic88/pocket-homelab-voice:latest
```

or `docker compose up -d` with [docker-compose.yml](docker-compose.yml). Browsers only allow the microphone over HTTPS, so put it behind your reverse proxy. Open it, create the first account and record. The first memo downloads the speech model (about 550 MB for Best) into `/data/models`; on a small server Best takes about as long as the recording, Fast a tenth of that. All options: [docs/configuration.md](docs/configuration.md). API: [docs/api.md](docs/api.md).

From an iPhone, a Shortcut with "Record Audio" → "Get Contents of URL" (POST `/api/v1/memos`, form field `file`, your token) sends a memo from the lock screen or the Action button.

## With Pocket Core

Set `CORE_URL` and `CORE_REGISTRATION_KEY` and Voice joins the box: people sign in with Pocket Core, Pocket AI tidies memos up, and through app links each person's memos reach their own Pocket apps with nothing to paste:

| App | What Voice does there | Scopes |
|---|---|---|
| Pocket Notes | a memo as a note in the folder you choose; a line in today's daily note | `notes:write`, `notes:read` |
| Pocket Tasks | the tasks found in a memo, with their day, on the list you choose | `tasks:write`, `tasks:read` |
| Pocket Calendar | an appointment you mentioned, with where | `calendar:write`, `calendar:read` |
| Pocket Money | money you said you spent, as an expense when you press Book | `transactions:write`, `accounts:read` |
| Pocket AI | tidying up and finding what is in a memo; the Ask button on every page | inference |

Other apps can read your memos and dictation history (`voice:read`: Pocket Day writes the day's memos into your journal, Pocket AI finds "what did I say about the garden?"), add one for you (`voice:write`), or have their own dictation written out here (`voice:transcribe`: words back, the recording not kept, optionally tidied by your AI — Pocket Day, Pocket AI and Pocket Launcher's Wispr-style dictation on the Mac use it, so dictation never goes to a cloud service; Pocket AI also adds what you dictate in its composer to your dictation history, marked as from the phone app or the web page). Events on the bus: `voice.memo_recorded`, `voice.memo_transcribed` (with the words), `voice.memo_filed`. Without Core every connection can be made directly with a URL and a token; the Core-only choices stay visible, greyed out.

Pocket Search, Pocket Day and Pocket Hub find Voice on their own, with nothing to set up in either: your memos, meetings and dictations turn up in Search (`!voice dentist`, also `!memo` and `!memos`), Hub shows a "Voice memos" widget with the newest memos and the ones still being written out first, and Pocket Day can read the day's memos and meetings with how much you dictated (Pocket Day keeps its own, fuller reading through `voice:read` for now). These routes only read what is stored. Your inbox is also part of Hub's "Needs you" list, where you go through what waits in all your apps one item at a time: each memo turns up with its words, and one tap marks it done, saves it as a note in Pocket Notes, makes a task of it in Pocket Tasks (you say what the task is) or stars it, just as the buttons on the memo do. Only memos in your own inbox can be settled this way, a tap that is sent twice is done once, and nothing can be deleted from there. The routes are in [docs/api.md](docs/api.md#pocket-search-pocket-day-and-pocket-hub).

## Develop

```sh
make dev     # API on :8080 with demo data + Vite on :5173
make test    # go vet, go test, tsc
make         # web + binary
```

To write out locally outside Docker, install whisper.cpp (`whisper-cli`) and ffmpeg. MIT licensed. Speech recognition by [whisper.cpp](https://github.com/ggml-org/whisper.cpp) (MIT) with OpenAI's Whisper models (MIT).
