# Azul

Azul uses the classic coloured wall for two to four players. Its production
entrypoint is `cmd/roomhost-azul`; the engine is `azul-v1`, and materialized
replay schema is version 1. The shared RoomHost owns persistence and networking.

The preparation phase uses the existing room commands. After all clients send
`game_ready`, the server deals 5/7/9 factories and starts with empty boards and
zero scores. The first seat rotates between matches. Later rounds start with
the player who took the first-player marker.

`game_take_tiles { source, color, row }` atomically takes every tile of one
colour from one source and places the batch in one pattern line. Source `-1`
means the centre, row `-1` means the floor, and colours `0..4` mean blue,
yellow, red, black and white. The server validates the complete command and
returns legal choices with counts, overflow, marker and scoring previews.
Selection and preview in the browser do not mutate the authoritative board.

When all sources are empty, the server scores each player's completed lines
from top to bottom, applies floor penalties and saves an itemized round ledger.
The next round begins after 12 seconds or a participant's `game_next_round`.
Human drafting turns have a 60-second deadline. Internal timeout commands
include the turn/round number, reject stale deadlines and cannot be submitted
by browsers. AI uses public boards and tile sources, with a three-second delay
and a legal fallback; bag order and random state never enter player/replay views.

The first completed wall row ends the game after all players' round scoring.
Final bonuses and row-count tie breakers are authoritative, including shared
victories. Scores and competition ranks use the existing history tables. The
leaderboard reuses the platform's average-rank metric. Replays read materialized
frames through Platform RPC and do not load game rules into centre services.

The UI uses `GameAppShell`, `GamePublicMobile`, `GameRoomMobile`,
`GameMobileTopbar`, `GameFinalResult`, and the game-core session/history hooks.
The independent Azul components provide the cobalt/gold theme, porcelain board,
five patterned tiles, expanded mobile colour picker and round ledger.

## Local checks

```bash
go test ./internal/plugins/azul ./internal/gateway ./internal/rpc ./internal/roomhostapp
go build ./cmd/roomhost-azul
```

The engine suite simulates complete games at all player counts, checks colour
inventory and codec recovery during play, rejects invalid commands atomically,
and locks the public replay schema with a golden fixture.

Frontend development previews use real routes and components:

```text
/__dev/game?game=azul&scene=lobby
/__dev/game?game=azul&scene=play
/__dev/game?game=azul&scene=result
```

`e2e/azul-responsive.spec.ts` covers public pages, preparation, final results and
the atomic draft at desktop and narrow mobile sizes. Preview fixtures are only
installed by the development bootstrap.

## Release

Publish the IDL and generated client versions before releasing centre services.
Build `roomhost-azul`, start its candidate A/B slot, and verify the ready engine
version before registering `azul-v1` with four maximum seats and replay schema 1.
Then release centre services and the frontend, and run the existing probe/canary
tool with `REGRESSION_GAMES=azul`. See `game-release-runbook.md` for registration,
promotion and rollback commands. No game-specific database table is required.
