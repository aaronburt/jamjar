package llm

import (
	"encoding/json"
	"errors"
	"iter"
	"strings"
)

func Text(pieces iter.Seq2[Piece, error]) (string, error) {
	var text strings.Builder
	ended := false
	for piece, err := range pieces {
		if err != nil {
			return "", err
		}
		text.WriteString(piece.Text)
		if piece.End != nil {
			ended = !piece.End.CutOff
		}
	}
	if !ended {
		return "", errors.New("its answer was cut off")
	}
	return text.String(), nil
}

func ReadJSON(answer string, into any) error {
	answer = strings.TrimSpace(answer)
	answer = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(answer, "```json"), "```"), "```")
	return json.Unmarshal([]byte(answer), into)
}

func OneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
