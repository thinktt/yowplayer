package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/thinktt/yowking/internal/books"
	"github.com/thinktt/yowking/internal/booktester"
	"github.com/thinktt/yowking/internal/engine"
	"github.com/thinktt/yowking/internal/moves"
	"github.com/thinktt/yowking/pkg/models"
	"github.com/thinktt/yowking/pkg/personalities"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	command := os.Args[1]
	commandArgs := os.Args[2:]

	switch command {
	case "help", "-h", "--help":
		printUsage()
	case "move":
		if err := runMoveCommand(commandArgs); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "book":
		if err := runBookCommand(commandArgs); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", command)
		printUsage()
		os.Exit(2)
	}
}

func printUsage() {
	fmt.Println("rookctl - yowplayer debug CLI")
	fmt.Println("")
	fmt.Println("Usage:")
	fmt.Println("  rookctl move <json>")
	fmt.Println("  rookctl book <fens|mem>")
	fmt.Println("  rookctl book positions <json|->")
	fmt.Println("")
	fmt.Println("Commands:")
	fmt.Println("  move    Run move resolution directly (book + engine), no NATS")
	fmt.Println("  book    Run book tests or batch position checks")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println(`  rookctl move '{"cmpName":"Wizard","gameId":"g1","moves":["e2e4"]}'`)
	fmt.Println(`  rookctl move --skip-book '{"cmpName":"Wizard","gameId":"g1","moves":["e2e4"]}'`)
	fmt.Println(`  rookctl book fens`)
	fmt.Println(`  rookctl book mem`)
	fmt.Println(`  rookctl book positions '{"cmpNames":["Orin"],"positions":[{"id":"p1","moves":["e2e4"]}]}'`)
}

func runMoveCommand(commandArgs []string) error {
	defer engine.Close()

	moveRequestJSON, skipBookLookup, err := parseMoveCommandArgs(commandArgs)
	if err != nil {
		return err
	}

	moveReq, err := readMoveReq(moveRequestJSON)
	if err != nil {
		return err
	}
	moveReq = applyMoveRequestDefaults(moveReq, skipBookLookup)

	binaryDirectoryPath, err := binaryDir()
	if err != nil {
		return err
	}
	if err := prepareLocalRuntime(binaryDirectoryPath); err != nil {
		return err
	}

	moveResponse, err := moves.HandleMoveReq(moveReq)
	if err != nil {
		return err
	}
	return writeJSON(moveResponse)
}

func parseMoveCommandArgs(commandArgs []string) (string, bool, error) {
	// Define supported flags for the move command.
	moveFlags := flag.NewFlagSet("move", flag.ContinueOnError)
	moveFlags.SetOutput(os.Stderr)

	var skipBook bool
	moveFlags.BoolVar(&skipBook, "s", false, "skip book lookup")
	moveFlags.BoolVar(&skipBook, "skip-book", false, "skip book lookup")

	// Parse flags and remaining positional args.
	if err := moveFlags.Parse(commandArgs); err != nil {
		return "", false, err
	}

	// Require exactly one positional argument: the move request JSON.
	if moveFlags.NArg() != 1 {
		return "", false, errors.New("usage: rookctl move [-s|--skip-book] <json>")
	}

	// Return decomposed values to the caller.
	moveRequestJSON := moveFlags.Arg(0)

	return moveRequestJSON, skipBook, nil
}

func applyMoveRequestDefaults(moveReq models.MoveReq, skipBookLookup bool) models.MoveReq {
	if skipBookLookup {
		moveReq.ShouldSkipBook = true
	}
	gameIDMissing := moveReq.GameId == ""
	if gameIDMissing {
		moveReq.GameId = fmt.Sprintf("rookctl-%d", time.Now().UnixNano())
	}
	return moveReq
}

func prepareLocalRuntime(binaryDirectoryPath string) error {
	if err := os.Chdir(binaryDirectoryPath); err != nil {
		return fmt.Errorf("change dir to %q: %w", binaryDirectoryPath, err)
	}
	personalities.Reload()
	return nil
}

func runBookCommand(commandArgs []string) error {
	if len(commandArgs) == 2 && commandArgs[0] == "positions" {
		return runBookPositionsCommand(commandArgs[1])
	}

	bookSubcommand, err := parseBookCommandArgs(commandArgs)
	if err != nil {
		return err
	}

	binaryDirectoryPath, err := binaryDir()
	if err != nil {
		return err
	}
	if err := os.Chdir(binaryDirectoryPath); err != nil {
		return fmt.Errorf("change dir to %q: %w", binaryDirectoryPath, err)
	}
	booktesterArgs := []string{bookSubcommand}
	return booktester.Run(booktesterArgs, binaryDirectoryPath)
}

type bookPositionsRequest struct {
	CmpNames  []string       `json:"cmpNames"`
	Positions []bookPosition `json:"positions"`
}

type bookPosition struct {
	ID    string   `json:"id"`
	Moves []string `json:"moves"`
}

type bookPositionResult struct {
	ID            string                           `json:"id"`
	FEN           string                           `json:"fen"`
	OutOfBook     bool                             `json:"outOfBook"`
	Personalities map[string]bookPersonalityResult `json:"personalities"`
}

type bookPersonalityResult struct {
	Book    string   `json:"book"`
	Moves   []string `json:"moves"`
	HasMove bool     `json:"hasMove"`
}

func runBookPositionsCommand(rawJSON string) error {
	if rawJSON == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("read book positions request: %w", err)
		}
		rawJSON = string(data)
	}

	request := bookPositionsRequest{}
	if err := json.Unmarshal([]byte(rawJSON), &request); err != nil {
		return fmt.Errorf("parse book positions request: %w", err)
	}
	if len(request.CmpNames) == 0 || len(request.Positions) == 0 {
		return errors.New("book positions requires cmpNames and positions")
	}

	binaryDirectoryPath, err := binaryDir()
	if err != nil {
		return err
	}
	err = prepareLocalRuntime(binaryDirectoryPath)
	if err != nil {
		return err
	}

	results := make([]bookPositionResult, 0, len(request.Positions))
	for _, position := range request.Positions {
		if position.ID == "" {
			return errors.New("book position id is required")
		}
		fen, err := books.FENFromMoves(position.Moves)
		if err != nil {
			return fmt.Errorf("position %s: %w", position.ID, err)
		}

		result := bookPositionResult{
			ID:            position.ID,
			FEN:           fen,
			OutOfBook:     true,
			Personalities: make(map[string]bookPersonalityResult, len(request.CmpNames)),
		}
		for _, cmpName := range request.CmpNames {
			cmp, ok := personalities.CmpMap[cmpName]
			if !ok {
				return fmt.Errorf("%s is not a valid personality", cmpName)
			}
			bookMoves, err := books.GetAllBookMoves(fen, cmp.Book)
			if err != nil {
				return fmt.Errorf("position %s personality %s: %w", position.ID, cmpName, err)
			}
			moves := make([]string, 0, len(bookMoves))
			for _, move := range bookMoves {
				moves = append(moves, move.Move)
			}
			hasMove := len(moves) > 0
			result.Personalities[cmpName] = bookPersonalityResult{
				Book:    cmp.Book,
				Moves:   moves,
				HasMove: hasMove,
			}
			if hasMove {
				result.OutOfBook = false
			}
		}
		results = append(results, result)
	}

	return writeJSON(struct {
		Positions []bookPositionResult `json:"positions"`
	}{Positions: results})
}

func parseBookCommandArgs(commandArgs []string) (string, error) {
	if len(commandArgs) != 1 {
		return "", errors.New("usage: rookctl book <fens|mem> or rookctl book positions <json>")
	}
	bookSubcommand := commandArgs[0]
	isFens := bookSubcommand == "fens"
	isMem := bookSubcommand == "mem"
	if !isFens && !isMem {
		return "", errors.New("usage: rookctl book <fens|mem> or rookctl book positions <json>")
	}
	return bookSubcommand, nil
}

func readMoveReq(rawJSON string) (models.MoveReq, error) {
	var moveRequest models.MoveReq
	if err := json.Unmarshal([]byte(rawJSON), &moveRequest); err != nil {
		return models.MoveReq{}, fmt.Errorf("parse move request json: %w", err)
	}
	if moveRequest.CmpName == "" {
		return models.MoveReq{}, errors.New("cmpName is required")
	}
	return moveRequest, nil
}

func writeJSON(value any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

func binaryDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return filepath.Dir(exe), nil
}
