package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"
)

type commandObservation struct {
	CommandID string
	Type      string
	Seq       int64
}

type canaryObservation struct {
	GameType string
	Room     roomInfo
	PlayerID string
	LastSeq  int64
	Commands []commandObservation
}

type canaryVerifier interface {
	VerifyActive(context.Context, canaryObservation) []checkResult
	VerifyClosed(context.Context, canaryObservation) []checkResult
	Close()
}

type legalAction struct {
	Command         clientCommand
	ConflictCommand clientCommand
}

func runCanary(
	ctx context.Context,
	cfg config,
	api *apiClient,
	verifier canaryVerifier,
	gameType string,
) (result gameResult) {
	result = gameResult{
		GameType: gameType,
		Request:  "regression:" + cfg.RunID + ":" + gameType,
		Checks:   []checkResult{},
	}
	var room roomInfo
	var realtime *realtimeClient
	observation := canaryObservation{GameType: gameType}
	defer func() {
		if realtime != nil {
			_ = realtime.Close()
		}
		if room.RoomID == "" {
			return
		}
		closeRequest := result.Request + ":close"
		result.Checks = append(result.Checks, runCheck("close private room", func() error {
			closed, err := api.closeRoom(ctx, gameType, room.RoomID, closeRequest)
			if err != nil {
				return err
			}
			if closed.Status != "end" && closed.Status != "closed" {
				return fmt.Errorf("closed room status = %q", closed.Status)
			}
			return nil
		}))
		observation.Room = room
		result.Checks = append(result.Checks, verifier.VerifyClosed(ctx, observation)...)
	}()

	maxPlayers := 2
	if gameType == "carcassonne" {
		maxPlayers = 5
	}
	if gameType == "tickettoride" {
		maxPlayers = 5
	}
	if gameType == "loveletter" || gameType == "forsale" {
		maxPlayers = 6
	}
	if gameType == "sixnimmt" {
		maxPlayers = 10
	}
	if gameType == "hunao" || gameType == "yahtzee" || gameType == "cantstop" || gameType == "azul" || gameType == "catan" {
		maxPlayers = 4
	}
	if !appendGameCheck(&result, "create private room", func() error {
		var err error
		room, err = api.createRoom(ctx, gameType, result.Request, maxPlayers)
		if err != nil {
			return err
		}
		if room.GameType != gameType || room.Visibility != "private" {
			return fmt.Errorf("created room = %+v", room)
		}
		result.RoomID = room.RoomID
		result.MatchID = room.CurrentMatchID
		observation.Room = room
		return nil
	}) {
		return result
	}

	if !appendGameCheck(&result, "create request is idempotent", func() error {
		repeated, err := api.createRoom(ctx, gameType, result.Request, maxPlayers)
		if err != nil {
			return err
		}
		if repeated.RoomID != room.RoomID || repeated.CurrentMatchID != room.CurrentMatchID {
			return fmt.Errorf("idempotent create returned %s/%s, want %s/%s",
				repeated.RoomID, repeated.CurrentMatchID, room.RoomID, room.CurrentMatchID)
		}
		return nil
	}) {
		return result
	}

	if !appendGameCheck(&result, "create request detects intent conflict", func() error {
		_, err := api.createRoom(ctx, gameType, result.Request, maxPlayers-1)
		if !isAPIError(err, http.StatusConflict, "idempotency_conflict") {
			return fmt.Errorf("conflicting create error = %v", err)
		}
		return nil
	}) {
		return result
	}

	if !appendGameCheck(&result, "websocket initial sync", func() error {
		dialCtx, cancel := commandContext(ctx)
		defer cancel()
		var err error
		realtime, err = dialRealtime(dialCtx, cfg, room.RoomID, room.CurrentMatchID, 0)
		if err != nil {
			return err
		}
		sync, err := realtime.waitForSync(dialCtx, func(message realtimeEnvelope) bool {
			return message.Type == "MATCH_SYNC" && message.PlayerID != ""
		})
		if err != nil {
			return err
		}
		observation.PlayerID = sync.PlayerID
		observation.LastSeq = sync.Seq
		return nil
	}) {
		return result
	}

	var lastAckSeq int64
	sendAccepted := func(name string, command clientCommand) bool {
		return appendGameCheck(&result, name, func() error {
			commandCtx, cancel := commandContext(ctx)
			defer cancel()
			ack, err := realtime.sendAndWait(commandCtx, command)
			if err != nil {
				return err
			}
			if !ack.Accepted {
				return fmt.Errorf("%s rejected: %s %s", command.Type, ack.ErrorCode, ack.Message)
			}
			if ack.Seq <= lastAckSeq {
				return fmt.Errorf("%s seq = %d, previous = %d", command.Type, ack.Seq, lastAckSeq)
			}
			lastAckSeq = ack.Seq
			observation.Commands = append(observation.Commands, commandObservation{
				CommandID: command.CommandID,
				Type:      command.Type,
				Seq:       ack.Seq,
			})
			return nil
		})
	}

	aiCount := 1
	if gameType == "forsale" || gameType == "catan" {
		aiCount = 2
	}
	for index := 0; index < aiCount; index++ {
		addAI := commonCommand(
			room.CurrentMatchID,
			canaryCommandID(cfg.RunID, gameType, fmt.Sprintf("add-ai-%d", index+1)),
			"match_add_ai",
			map[string]any{"seatIndex": index + 1},
		)
		if !sendAccepted(fmt.Sprintf("add AI %d", index+1), addAI) {
			return result
		}
	}
	begin := commonCommand(room.CurrentMatchID, canaryCommandID(cfg.RunID, gameType, "begin"), "match_begin", nil)
	if !sendAccepted("begin match", begin) {
		return result
	}
	ready := commonCommand(room.CurrentMatchID, canaryCommandID(cfg.RunID, gameType, "ready"), "game_ready", nil)
	if !sendAccepted("game ready", ready) {
		return result
	}

	var action legalAction
	if !appendGameCheck(&result, "select first legal action", func() error {
		commandCtx, cancel := commandContext(ctx)
		defer cancel()
		_, err := realtime.waitForSync(commandCtx, func(message realtimeEnvelope) bool {
			selected, ok := selectFirstAction(
				cfg.RunID,
				gameType,
				room.CurrentMatchID,
				observation.PlayerID,
				message,
			)
			if ok {
				action = selected
			}
			return ok
		})
		return err
	}) {
		return result
	}

	var actionAck realtimeEnvelope
	if !appendGameCheck(&result, "submit first legal action", func() error {
		commandCtx, cancel := commandContext(ctx)
		defer cancel()
		var err error
		actionAck, err = realtime.sendAndWait(commandCtx, action.Command)
		if err != nil {
			return err
		}
		if !actionAck.Accepted || actionAck.Seq <= lastAckSeq {
			return fmt.Errorf("action result = %+v, previous seq = %d", actionAck, lastAckSeq)
		}
		lastAckSeq = actionAck.Seq
		observation.Commands = append(observation.Commands, commandObservation{
			CommandID: action.Command.CommandID,
			Type:      action.Command.Type,
			Seq:       actionAck.Seq,
		})
		return nil
	}) {
		return result
	}

	if !appendGameCheck(&result, "command retry is idempotent", func() error {
		commandCtx, cancel := commandContext(ctx)
		defer cancel()
		repeated, err := realtime.sendAndWait(commandCtx, action.Command)
		if err != nil {
			return err
		}
		if !repeated.Accepted || repeated.Seq != actionAck.Seq {
			return fmt.Errorf("duplicate result = %+v, want accepted seq %d", repeated, actionAck.Seq)
		}
		return nil
	}) {
		return result
	}

	if !appendGameCheck(&result, "command retry detects intent conflict", func() error {
		commandCtx, cancel := commandContext(ctx)
		defer cancel()
		conflict, err := realtime.sendAndWait(commandCtx, action.ConflictCommand)
		if err != nil {
			return err
		}
		if conflict.Accepted || conflict.ErrorCode != "command_id_reused" || conflict.Seq > actionAck.Seq {
			return fmt.Errorf("intent conflict result = %+v", conflict)
		}
		return nil
	}) {
		return result
	}

	var latest realtimeEnvelope
	if !appendGameCheck(&result, "observe committed action sync", func() error {
		commandCtx, cancel := commandContext(ctx)
		defer cancel()
		var err error
		latest, err = realtime.waitForSync(commandCtx, func(message realtimeEnvelope) bool {
			return message.Type == "ROOM_SYNC" && message.Seq >= actionAck.Seq
		})
		if err == nil {
			observation.LastSeq = latest.Seq
		}
		return err
	}) {
		return result
	}

	result.Checks = append(result.Checks, verifier.VerifyActive(ctx, observation)...)

	if !appendGameCheck(&result, "lastSeq reconnect", func() error {
		_ = realtime.Close()
		realtime = nil
		commandCtx, cancel := commandContext(ctx)
		defer cancel()
		var err error
		realtime, err = dialRealtime(
			commandCtx,
			cfg,
			room.RoomID,
			room.CurrentMatchID,
			observation.LastSeq,
		)
		if err != nil {
			return err
		}
		reconnected, err := realtime.waitForSync(commandCtx, func(message realtimeEnvelope) bool {
			return message.Seq > observation.LastSeq
		})
		if err != nil {
			return err
		}
		observation.LastSeq = reconnected.Seq
		return nil
	}) {
		return result
	}

	appendGameCheck(&result, "gateway rejects runtime command", func() error {
		commandCtx, cancel := commandContext(ctx)
		defer cancel()
		command := commonCommand(
			room.CurrentMatchID,
			canaryCommandID(cfg.RunID, gameType, "runtime"),
			"runtime_room_close",
			nil,
		)
		rejected, err := realtime.sendAndWait(commandCtx, command)
		if err != nil {
			return err
		}
		if rejected.Accepted || rejected.ErrorCode != "unauthorized_command" {
			return fmt.Errorf("runtime command result = %+v", rejected)
		}
		return nil
	})
	return result
}

func appendGameCheck(result *gameResult, name string, fn func() error) bool {
	check := runCheck(name, fn)
	result.Checks = append(result.Checks, check)
	return check.Status == checkPassed
}

func canaryCommandID(runID, gameType, suffix string) string {
	namespace := uuid.MustParse("8de99310-e202-43d1-b2c8-9d33d0606dc1")
	return uuid.NewSHA1(namespace, []byte(runID+":"+gameType+":"+suffix)).String()
}

func selectFirstAction(
	runID,
	gameType,
	matchID,
	playerID string,
	message realtimeEnvelope,
) (legalAction, bool) {
	viewGroup := gameType
	if gameType == "forsale" {
		viewGroup = "forSale"
	}
	if message.Type != "ROOM_SYNC" || len(message.View[viewGroup]) == 0 {
		return legalAction{}, false
	}
	var view map[string]any
	if err := json.Unmarshal(message.View[viewGroup], &view); err != nil {
		return legalAction{}, false
	}
	roomData, _ := view["roomData"].(map[string]any)
	if roomData == nil ||
		(gameType != "sixnimmt" &&
			stringValue(roomData, "currentPlayer") != playerID) {
		return legalAction{}, false
	}
	commandID := canaryCommandID(runID, gameType, "action")
	switch gameType {
	case "acquire":
		playerData, _ := view["playerData"].(map[string]any)
		tiles := stringSlice(playerData["tiles"])
		sort.Strings(tiles)
		if len(tiles) == 0 {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType, matchID, commandID, "game_place_tile", "placeTile",
				map[string]any{"tileKey": tiles[0]},
			),
			ConflictCommand: gameCommand(
				gameType, matchID, commandID, "game_place_tile", "placeTile",
				map[string]any{"tileKey": "__intent_conflict__"},
			),
		}, true
	case "davinci":
		boardCards, _ := roomData["boardCards"].(map[string]any)
		cardIDs := make([]string, 0, len(boardCards))
		for cardID := range boardCards {
			cardIDs = append(cardIDs, cardID)
		}
		sort.Strings(cardIDs)
		if len(cardIDs) == 0 {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType, matchID, commandID, "game_get_card", "getCard",
				map[string]any{"id": cardIDs[0]},
			),
			ConflictCommand: gameCommand(
				gameType, matchID, commandID, "game_get_card", "getCard",
				map[string]any{"id": "__intent_conflict__"},
			),
		}, true
	case "splendor":
		gems, _ := roomData["gems"].(map[string]any)
		colors := make([]string, 0, len(gems))
		for color, value := range gems {
			if color != "Gold" && numericValue(value) > 0 {
				colors = append(colors, color)
			}
		}
		sort.Strings(colors)
		if len(colors) < 3 {
			return legalAction{}, false
		}
		take := map[string]any{colors[0]: 1, colors[1]: 1, colors[2]: 1}
		return legalAction{
			Command: gameCommand(
				gameType, matchID, commandID, "game_get_gem", "getGem",
				map[string]any{"take": take},
			),
			ConflictCommand: gameCommand(
				gameType, matchID, commandID, "game_get_gem", "getGem",
				map[string]any{"take": map[string]any{colors[0]: 2}},
			),
		}, true
	case "yinsh":
		rings, _ := roomData["rings"].(map[string]any)
		markers, _ := roomData["markers"].(map[string]any)
		pointID := ""
		for _, candidate := range []string{
			"F6", "E4", "D3", "C5", "F9", "G3", "H9", "I8", "I6", "D7",
		} {
			if rings[candidate] == nil && markers[candidate] == nil {
				pointID = candidate
				break
			}
		}
		if pointID == "" {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType, matchID, commandID, "game_place_ring", "placeRing",
				map[string]any{"pointID": pointID},
			),
			ConflictCommand: gameCommand(
				gameType, matchID, commandID, "game_place_ring", "placeRing",
				map[string]any{"pointID": "__intent_conflict__"},
			),
		}, true
	case "othello":
		moves, _ := roomData["legalMoves"].([]any)
		if len(moves) == 0 {
			return legalAction{}, false
		}
		first, _ := moves[0].(map[string]any)
		index := numericValue(first["index"])
		if index < 0 || index >= 64 {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_place_disc",
				"placeDisc",
				map[string]any{"index": index},
			),
			ConflictCommand: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_place_disc",
				"placeDisc",
				map[string]any{"index": 99},
			),
		}, true
	case "fugitive":
		hand, _ := view["hand"].([]any)
		hideout := -1
		for _, raw := range hand {
			value, _ := raw.(map[string]any)
			number := numericValue(value["number"])
			if number > 0 && number <= 3 &&
				(hideout < 0 || number < hideout) {
				hideout = number
			}
		}
		if hideout < 1 {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_play_hideout",
				"playHideout",
				map[string]any{
					"hideout": hideout,
					"sprints": []any{},
				},
			),
			ConflictCommand: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_play_hideout",
				"playHideout",
				map[string]any{
					"hideout": 41,
					"sprints": []any{},
				},
			),
		}, true
	case "warchest":
		actions, _ := roomData["legalActions"].([]any)
		if len(actions) == 0 {
			return legalAction{}, false
		}
		first, _ := actions[0].(map[string]any)
		actionID := stringValue(first, "actionID")
		if actionID == "" {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_play_action",
				"playAction",
				map[string]any{"actionID": actionID},
			),
			ConflictCommand: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_play_action",
				"playAction",
				map[string]any{"actionID": "__intent_conflict__"},
			),
		}, true
	case "quoridor":
		moves, _ := roomData["legalMoves"].([]any)
		if len(moves) == 0 {
			return legalAction{}, false
		}
		first, _ := moves[0].(map[string]any)
		row := numericValue(first["row"])
		column := numericValue(first["column"])
		if row < 0 || row >= 9 || column < 0 || column >= 9 {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_move_pawn",
				"movePawn",
				map[string]any{
					"to": map[string]any{
						"row": row, "column": column,
					},
				},
			),
			ConflictCommand: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_move_pawn",
				"movePawn",
				map[string]any{
					"to": map[string]any{
						"row": -1, "column": -1,
					},
				},
			),
		}, true
	case "forsale":
		if stringValue(roomData, "gameStatus") != "auction" ||
			stringValue(roomData, "currentPlayer") != playerID {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType, matchID, commandID,
				"game_pass", "pass", map[string]any{},
			),
			ConflictCommand: gameCommand(
				gameType, matchID, commandID,
				"game_bid", "bid", map[string]any{"amount": 999},
			),
		}, true
	case "tickettoride":
		if stringValue(roomData, "currentPlayer") != playerID {
			return legalAction{}, false
		}
		payload := map[string]any{"turnNumber": roomData["turnNumber"], "phaseVersion": roomData["phaseVersion"]}
		phase := stringValue(roomData, "gameStatus")
		kind, variant := "game_draw_train", "drawTrain"
		if phase == "initial_tickets" || phase == "tickets" {
			self, _ := view["self"].(map[string]any)
			offer, _ := self["pendingTickets"].([]any)
			minimum := 1
			if phase == "initial_tickets" {
				minimum = 2
			}
			ids := []string{}
			for i := 0; i < minimum && i < len(offer); i++ {
				t, _ := offer[i].(map[string]any)
				ids = append(ids, stringValue(t, "id"))
			}
			payload["ticketIDs"] = ids
			kind, variant = "game_keep_tickets", "keepTickets"
		} else if phase == "turn" || phase == "draw" {
			payload["index"] = -1
		} else {
			return legalAction{}, false
		}
		conflict := map[string]any{"turnNumber": roomData["turnNumber"], "phaseVersion": -1, "index": -1}
		return legalAction{Command: gameCommand(gameType, matchID, commandID, kind, variant, payload), ConflictCommand: gameCommand(gameType, matchID, commandID, "game_draw_train", "drawTrain", conflict)}, true
	case "carcassonne":
		if stringValue(roomData, "currentPlayer") != playerID {
			return legalAction{}, false
		}
		phase := stringValue(roomData, "gameStatus")
		kind, variant := "game_next_turn", "nextTurn"
		payload := map[string]any{"turnNumber": roomData["turnNumber"]}
		if phase == "place_tile" {
			moves, _ := roomData["legalMoves"].([]any)
			if len(moves) == 0 {
				return legalAction{}, false
			}
			move, _ := moves[0].(map[string]any)
			payload["x"], payload["y"], payload["rot"] = move["x"], move["y"], move["rot"]
			kind, variant = "game_place_tile", "placeTile"
		} else if phase == "place_meeple" {
			kind, variant = "game_place_meeple", "placeMeeple"
			payload["feature"] = ""
		} else if phase != "turn_result" {
			return legalAction{}, false
		}
		return legalAction{Command: gameCommand(gameType, matchID, commandID, kind, variant, payload), ConflictCommand: gameCommand(gameType, matchID, commandID, "game_place_tile", "placeTile", map[string]any{"x": 0, "y": 0, "rot": 0, "turnNumber": -1})}, true
	case "catan":
		if stringValue(roomData, "currentPlayer") != playerID {
			return legalAction{}, false
		}
		payload := map[string]any{"turnNumber": roomData["turnNumber"], "phaseVersion": roomData["phaseVersion"]}
		phase := stringValue(roomData, "gameStatus")
		commandType, variant := "game_roll_dice", "rollDice"
		if phase == "setup_settlement" || phase == "setup_road" || phase == "action" || phase == "free_roads" {
			moves, _ := roomData["legalBuilds"].([]any)
			if len(moves) == 0 {
				return legalAction{}, false
			}
			move, _ := moves[0].(map[string]any)
			payload["building"], payload["target"] = move["kind"], move["target"]
			commandType, variant = "game_build", "build"
		} else if phase != "roll" {
			return legalAction{}, false
		}
		conflict := map[string]any{"turnNumber": roomData["turnNumber"], "phaseVersion": -1, "building": "road", "target": 999}
		return legalAction{Command: gameCommand(gameType, matchID, commandID, commandType, variant, payload), ConflictCommand: gameCommand(gameType, matchID, commandID, "game_build", "build", conflict)}, true
	case "sevenwonders":
		if stringValue(roomData, "currentPlayer") != playerID {
			return legalAction{}, false
		}
		payload := map[string]any{"turnNumber": roomData["turnNumber"]}
		kind, variant := "game_play_building", "playBuilding"
		switch stringValue(roomData, "gameStatus") {
		case "draft_wonders":
			pool, _ := roomData["draftPool"].([]any)
			if len(pool) == 0 {
				return legalAction{}, false
			}
			payload["wonderID"] = pool[0]
			kind, variant = "game_draft_wonder", "draftWonder"
		case "choose_progress":
			pool, _ := roomData["pendingOptions"].([]any)
			if len(pool) == 0 {
				return legalAction{}, false
			}
			payload["tokenID"] = pool[0]
			kind, variant = "game_choose_progress", "chooseProgress"
		case "resolve_wonder":
			pool, _ := roomData["pendingOptions"].([]any)
			if len(pool) == 0 {
				return legalAction{}, false
			}
			payload["cardID"] = pool[0]
			kind, variant = "game_resolve_wonder", "resolveWonder"
		case "choose_starter":
			payload["playerID"] = playerID
			kind, variant = "game_choose_starter", "chooseStarter"
		case "playing":
			moves, _ := roomData["legalMoves"].([]any)
			found := false
			for _, item := range moves {
				m, _ := item.(map[string]any)
				if m["affordable"] == true {
					payload["cardID"], payload["mode"] = m["cardID"], m["mode"]
					if w, ok := m["wonderID"]; ok {
						payload["wonderID"] = w
					}
					found = true
					break
				}
			}
			if !found {
				return legalAction{}, false
			}
		default:
			return legalAction{}, false
		}
		conflict := map[string]any{"turnNumber": -1, "cardID": "unknown", "mode": "build"}
		return legalAction{Command: gameCommand(gameType, matchID, commandID, kind, variant, payload), ConflictCommand: gameCommand(gameType, matchID, commandID, "game_play_building", "playBuilding", conflict)}, true
	case "hunao":
		if stringValue(roomData, "gameStatus") != "draft" || stringValue(roomData, "currentPlayer") != playerID {
			return legalAction{}, false
		}
		pool, _ := roomData["pool"].([]any)
		if len(pool) == 0 {
			return legalAction{}, false
		}
		payload := map[string]any{"turnNumber": roomData["turnNumber"], "phaseVersion": roomData["phaseVersion"], "athleteID": pool[0]}
		return legalAction{Command: gameCommand(gameType, matchID, commandID, "game_draft_athlete", "draftAthlete", payload), ConflictCommand: gameCommand(gameType, matchID, commandID, "game_draft_athlete", "draftAthlete", map[string]any{"turnNumber": -1, "phaseVersion": -1, "athleteID": pool[0]})}, true
	case "yahtzee":
		if stringValue(roomData, "gameStatus") != "play" || stringValue(roomData, "currentPlayer") != playerID {
			return legalAction{}, false
		}
		payload := map[string]any{"turnNumber": roomData["turnNumber"], "phaseVersion": roomData["phaseVersion"]}
		kind, variant := "game_roll_dice", "rollDice"
		if numericValue(roomData["rollCount"]) > 0 {
			options, _ := roomData["scoreOptions"].([]any)
			if len(options) == 0 {
				return legalAction{}, false
			}
			option, _ := options[0].(map[string]any)
			payload["category"] = option["category"]
			kind, variant = "game_score", "score"
		}
		return legalAction{Command: gameCommand(gameType, matchID, commandID, kind, variant, payload), ConflictCommand: gameCommand(gameType, matchID, commandID, "game_hold_die", "holdDie", map[string]any{"turnNumber": roomData["turnNumber"], "phaseVersion": roomData["phaseVersion"], "index": 99})}, true
	case "azul":
		if stringValue(roomData, "gameStatus") != "drafting" || stringValue(roomData, "currentPlayer") != playerID {
			return legalAction{}, false
		}
		moves, _ := roomData["legalMoves"].([]any)
		if len(moves) == 0 {
			return legalAction{}, false
		}
		move, _ := moves[0].(map[string]any)
		payload := map[string]any{"source": move["source"], "color": move["color"], "row": move["row"]}
		return legalAction{Command: gameCommand(gameType, matchID, commandID, "game_take_tiles", "takeTiles", payload), ConflictCommand: gameCommand(gameType, matchID, commandID, "game_take_tiles", "takeTiles", map[string]any{"source": 999, "color": 0, "row": 0})}, true
	case "cantstop":
		if stringValue(roomData, "gameStatus") != "roll" {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_roll_dice",
				"rollDice",
				map[string]any{},
			),
			ConflictCommand: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_advance",
				"advance",
				map[string]any{"actionID": "__intent_conflict__"},
			),
		}, true
	case "loveletter":
		if stringValue(roomData, "gameStatus") != "draw" {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_draw_card",
				"drawCard",
				map[string]any{},
			),
			ConflictCommand: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_play_card",
				"playCard",
				map[string]any{"cardID": "__intent_conflict__"},
			),
		}, true
	case "hex":
		moves, _ := roomData["legalMoves"].([]any)
		if len(moves) == 0 {
			return legalAction{}, false
		}
		first, _ := moves[0].(map[string]any)
		row := numericValue(first["row"])
		column := numericValue(first["column"])
		if row < 0 || row >= 11 || column < 0 || column >= 11 {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_place_stone",
				"placeStone",
				map[string]any{
					"cell": map[string]any{
						"row": row, "column": column,
					},
				},
			),
			ConflictCommand: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_place_stone",
				"placeStone",
				map[string]any{
					"cell": map[string]any{
						"row": -1, "column": -1,
					},
				},
			),
		}, true
	case "onitama":
		moves, _ := roomData["legalMoves"].([]any)
		if len(moves) == 0 {
			return legalAction{}, false
		}
		first, _ := moves[0].(map[string]any)
		cardID := stringValue(first, "cardID")
		pieceID := stringValue(first, "pieceID")
		to, toOK := first["to"].(map[string]any)
		if !toOK {
			return legalAction{}, false
		}
		row := numericValue(to["row"])
		column := numericValue(to["column"])
		if cardID == "" || pieceID == "" ||
			row < 0 || row >= 5 ||
			column < 0 || column >= 5 {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_move_piece",
				"movePiece",
				map[string]any{
					"cardID":  cardID,
					"pieceID": pieceID,
					"to": map[string]any{
						"row": row, "column": column,
					},
				},
			),
			ConflictCommand: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_move_piece",
				"movePiece",
				map[string]any{
					"cardID":  cardID,
					"pieceID": pieceID,
					"to": map[string]any{
						"row": -1, "column": -1,
					},
				},
			),
		}, true
	case "hive":
		actions, _ := roomData["legalActions"].([]any)
		if len(actions) == 0 {
			return legalAction{}, false
		}
		first, _ := actions[0].(map[string]any)
		kind := stringValue(first, "kind")
		pieceID := stringValue(first, "pieceID")
		to, _ := first["to"].(map[string]any)
		if pieceID == "" || to == nil {
			return legalAction{}, false
		}
		commandType := "game_place_piece"
		variant := "placePiece"
		if kind == "move" {
			commandType = "game_move_piece"
			variant = "movePiece"
		} else if kind != "place" {
			return legalAction{}, false
		}
		payload := map[string]any{
			"pieceID": pieceID,
			"to": map[string]any{
				"q": numericValue(to["q"]),
				"r": numericValue(to["r"]),
			},
		}
		return legalAction{
			Command: gameCommand(
				gameType,
				matchID,
				commandID,
				commandType,
				variant,
				payload,
			),
			ConflictCommand: gameCommand(
				gameType,
				matchID,
				commandID,
				commandType,
				variant,
				map[string]any{
					"pieceID": pieceID,
					"to": map[string]any{
						"q": 999, "r": 999,
					},
				},
			),
		}, true
	case "sixnimmt":
		privateData, _ := view["privateData"].(map[string]any)
		rawCards, _ := privateData["legalCards"].([]any)
		cards := make([]int, 0, len(rawCards))
		for _, raw := range rawCards {
			card := numericValue(raw)
			if card >= 1 && card <= 104 {
				cards = append(cards, card)
			}
		}
		sort.Ints(cards)
		if len(cards) == 0 {
			return legalAction{}, false
		}
		return legalAction{
			Command: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_lock_card",
				"lockCard",
				map[string]any{"card": cards[0]},
			),
			ConflictCommand: gameCommand(
				gameType,
				matchID,
				commandID,
				"game_lock_card",
				"lockCard",
				map[string]any{"card": -1},
			),
		}, true
	default:
		return legalAction{}, false
	}
}

func stringSlice(value any) []string {
	items, _ := value.([]any)
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
			result = append(result, text)
		}
	}
	return result
}

func numericValue(value any) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	case json.Number:
		number, _ := typed.Int64()
		return int(number)
	default:
		return 0
	}
}
