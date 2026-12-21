<p align="center"><img src="assets/icon.png" width="160" alt="Prize wheel"></p>

<h1 align="center">Pole Chudes Bot</h1>

<p align="center">
  A joke Telegram bot for friends' group chats: once a day it spins a prize wheel and picks one member for a mock title.<br>
  The host is a parody of a Russian TV game-show presenter.
</p>

<p align="center">
  <a href="https://github.com/belaytzev/pole-chudes-bot/actions/workflows/ci.yml"><img src="https://github.com/belaytzev/pole-chudes-bot/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/belaytzev/pole-chudes-bot/actions/workflows/codeql.yml"><img src="https://github.com/belaytzev/pole-chudes-bot/actions/workflows/codeql.yml/badge.svg" alt="CodeQL"></a>
  <a href="https://github.com/belaytzev/pole-chudes-bot/releases"><img src="https://img.shields.io/github/v/release/belaytzev/pole-chudes-bot" alt="Release"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/belaytzev/pole-chudes-bot" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/belaytzev/pole-chudes-bot" alt="License: MIT"></a>
</p>

<p align="center">English · <a href="README.ru.md">Русский</a></p>

> The bot speaks Russian: its jokes, phrases and commands are written for a Russian-speaking chat. This README is in English so that anyone can run it, translate it or add phrases.

## What it does

Someone in the chat sends `/baraban`, and the bot answers with one message that changes in front of everyone:

> Good evening! This is the capital show "Pole Chudes"! Players at the drum: 5.
> Spin the drum! 🎡
> Sector "Shame" on the drum! First time I've seen that.
> Someone is passing me pickles from Saratov… Thanks, Mom! 🥒
> 🟦🟦🟦🟦🟦 of the day
> П🟦🟦🟦Р of the day. There is such a letter! 🎁 Bring in the prize! Today's title goes to Vasya!

The winner is random and the same for the whole day. A second `/baraban` reminds the chat who has already won. The bot keeps score, so at the end of the year everyone can see who got the title most often.

The result also names a prize of the day, marks milestone wins and "N days in a row" streaks, and gets an emoji reaction from the bot. Wins, streaks and beauty titles earn achievements, listed by `/moi`. The lines of the result are dealt like a deck, one per chat: a line does not come back until the rest of its list has been used.

On 31 December at 21:00 the bot posts the year's results and names the champion of the season.

The title itself is masked (`П***р дня`) on purpose, to keep the bot clear of Telegram's content filters. It is one constant, `Title`, in `phrases.go`.

### Features

- **Daily draw.** One winner per chat per day. The day changes at midnight in the configured time zone.
- **Opt-in players.** Telegram does not tell bots who is in a chat, so everyone joins with `/igrok`. A member who leaves the chat is removed automatically.
- **Leaderboards.** A yearly one and an all-time one, plus a personal score.
- **Milestones.** Special lines for the 1st, 10th, 50th and 100th win.
- **Birthdays.** The bot reads the date from the Telegram profile or takes it by hand. The birthday person sits out that day's draw and gets a greeting at 10:00.
- **Anniversary.** A greeting on the anniversary of the chat's first draw.
- **Quote book.** Reply `/citata` to a message to save it, send `/citata` alone to get a random saved quote.
- **Spin sticker.** A spinning-drum sticker plays before the draw and disappears afterwards. It is built into the binary.
- **Small and safe.** One static Go binary, SQLite storage, a 14 MB distroless image that runs as non-root with a read-only root filesystem. It uses about 20 MB of memory.

## Commands

| Command | What it does |
|---|---|
| `/igrok` | join the game |
| `/vyhod` | leave the game, past wins are kept |
| `/baraban` | spin the drum, once a day per chat |
| `/kapital` | leaderboard for this year |
| `/zalslavy` | all-time leaderboard |
| `/moi` | your own score |
| `/dr [dd.mm]` | set your birthday, e.g. `/dr 15.03`; without an argument the bot tries your Telegram profile |
| `/citata` | reply to a message to save it as a quote; alone, shows a random quote |
| `/start`, `/help` | the command list |

All game commands work only in group chats. At least two players are needed for a draw.

## Quick start

You need a machine with Docker that runs around the clock.

1. Create a bot with [@BotFather](https://t.me/BotFather): send `/newbot` and copy the token. Leave privacy mode on, the bot only reads commands.
2. Run it:

   ```sh
   docker run -d --name pole-chudes-bot --restart unless-stopped \
     -e BOT_TOKEN=your_token \
     -v pole-chudes-data:/data \
     ghcr.io/belaytzev/pole-chudes-bot:latest
   ```

   Or with Docker Compose: copy [`.env.example`](.env.example) to `.env`, fill in `BOT_TOKEN`, then `docker compose up -d`.
3. Add the bot to a group chat and ask everyone to send `/igrok`.

Run **only one copy per token**. Two pollers on one token get `409 Conflict` and Telegram hands the updates to just one of them.

Images are published to `ghcr.io/belaytzev/pole-chudes-bot` as `latest` (the `main` branch), `X.Y.Z` (a release tag) and `sha-<commit>`. Pin a version in production.

### Configuration

| Variable | Default | Description |
|---|---|---|
| `BOT_TOKEN` | — (required) | bot token from @BotFather |
| `TZ` | `Europe/Moscow` | time zone: day boundary and the 10:00 greeting time |
| `DB_PATH` | `bot.db` (`/data/bot.db` in the image) | SQLite file |
| `SPIN_STICKER` | built-in `drum_spin.webm` | `file_id` of a sticker sent before each draw and deleted after it |

### Data and backups

All state is one SQLite file in WAL mode: players, wins, birthdays, quotes and sent greetings. There is no other copy, so back the file up (stop the bot or use `sqlite3 bot.db ".backup copy.db"`). Upgrades only add tables, existing data is never rewritten.

Size is not a concern: a draw takes about 58 bytes, so 100 chats playing daily for 10 years come to roughly 21 MB.

### Kubernetes

Run a single replica with the `Recreate` strategy and a persistent volume mounted at `/data`. A volume of 100 Mi is plenty. The image runs as uid `65532` and expects a writable `/data` and an otherwise read-only filesystem.

## Birthdays from the profile

Telegram gives a bot a user's birthday only if that user has opened the date to everyone in the privacy settings. When the date is hidden or missing, `/dr 15.03` sets it by hand. A date typed by hand is never overwritten by the profile one. The bot greets people on 28 February when their birthday is 29 February in a non-leap year.

## Visual identity

[`assets/`](assets) holds a neutral set drawn entirely in code, with no people on it:

- `icon.png` — a profile picture, 640×640: a game-show prize drum on a studio-blue background;
- `stickers/` — five static stickers at 512 px: the drum, a pickle, a gift, a letter board and a trophy, with transparent backgrounds;
- `drum_spin.webm` — the drum spinning as a transparent video sticker (512×327, 1.6 s, 239 KB).

The drum is a flat disc of 36 black-and-white sectors with a few colored ones, a gold rim with bulbs and a pointer arrow on the hub. [`assets/draw.py`](assets/draw.py) renders everything:

```sh
uv run --with pillow python assets/draw.py /tmp/brand
ffmpeg -framerate 30 -i /tmp/brand/frames/%03d.png -c:v libvpx-vp9 -pix_fmt yuva420p -b:v 0 -crf 36 -auto-alt-ref 0 drum_spin.webm
```

Set the picture with BotFather's `/setuserpic`. The binary embeds `drum_spin.webm`. On the first draw after a start, the bot uploads it and then reuses the `file_id` that Telegram returns. Telegram's limits for a video sticker are 512 px on one side, up to 3 seconds and 256 KB.

To show another sticker, pass its `file_id` as `SPIN_STICKER`. You can fetch it from the Bot API (`getStickerSet`) after you add the sticker to a set with [@Stickers](https://t.me/Stickers).

## Development

Go 1.27+ and [golangci-lint](https://golangci-lint.run/) v2 are required.

```sh
BOT_TOKEN=... DB_PATH=/tmp/pole-test.db go run .   # run with a test bot
make check                                         # vet, tests with -race, lint, gofmt
```

| File | Role |
|---|---|
| `main.go`, `bot.go` | startup, shutdown, command routes |
| `players.go`, `draw.go`, `score.go` | joining and leaving, the draw animation, tops and personal score |
| `store.go`, `store_fun.go` | SQLite storage: players, draws, birthdays, quotes, greetings |
| `fun.go` | birthdays, greetings, quote book |
| `phrases.go`, `fun_phrases.go` | the host's lines, one list per stage of the draw |

CI runs `gofmt`, `go vet`, tests with the race detector, golangci-lint, `govulncheck` and CodeQL, then builds the Docker image. A pushed `v*` tag publishes the image and creates a GitHub release.

See [CONTRIBUTING.md](CONTRIBUTING.md). AI coding agents should read [AGENTS.md](AGENTS.md).

## Security

Found a vulnerability? Please report it privately, see [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE). This is an unofficial fan parody and is not affiliated with, or endorsed by, any TV show, broadcaster or person it imitates.
